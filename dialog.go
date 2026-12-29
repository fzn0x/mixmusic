package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

// dialogMargin is the least room a dialog leaves to each edge of the
// window.
const dialogMargin = 24

// dialogOptions tell what a dialog is. key keeps its elements apart from
// another dialog's; title heads it, and names it to assistive technology;
// width is its panel's, or 0 for as wide as what it holds. An alert, as a
// question asked before an action, is one to assistive technology too,
// which reads message after the title; a click outside it does nothing.
// busy, if set, tells while the dialog does what it was asked: a click
// outside it does nothing then either.
type dialogOptions struct {
	key, title string
	width      float32
	alert      bool
	message    string
	busy       func() bool
}

// dialogShown, set by tests, hears of a dialog of s that opens, by its key.
var dialogShown func(s *shell, key string)

// dialogFrame shows a dialog's panel over the dimmed window while open is
// true, fn building what it holds as it opens. The panel is never wider or
// taller than the window less dialogMargin at each edge, and cuts what it
// holds there. Escape closes it, setting open to false, and so does a
// click outside it, but for an alert's and a busy dialog's.
func (s *shell) dialogFrame(open *ui.Signal[bool], o dialogOptions, fn func(panel ui.Element)) {
	c := ui.Current()
	k := &s.lk
	size, safe := c.Size(), c.SafeArea()
	// What the system draws over the window, as a phone's bars and the keyboard
	// its text fields raise, is not the dialog's room: it lays out in the rest,
	// so its actions stay in reach.
	room := func() ui.Size {
		w, in := size.Get(), safe.Get()
		return ui.Size{Width: max(w.Width-in.Left-in.Right, 0), Height: max(w.Height-in.Top-in.Bottom, 0)}
	}
	ui.DialogBase(open, func(back, panel ui.Element) {
		wordRole(panel, ui.RoleDialog)
		s.underMenu(back)
		remoteArrows()
		back.Style(style.Background(style.RGBA(0, 0, 0, 0.4)), style.Padding(func() style.Edges {
			in := safe.Get()
			return style.Pad(in.Top, in.Right, in.Bottom, in.Left)
		}))
		if o.alert || o.busy != nil {
			// DialogBase closes it for a press outside before the app can
			// tell that from Escape: what lies under the panel takes the
			// press instead, and leaves the focus where it is.
			panel.Style(style.ZIndex(1))
			back.Children(func() {
				ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(0), style.Left(0)).KeepFocus().OnPointer(func(ev ui.PointerEvent) {
					if ev.Kind == ui.PointerPress && !o.alert && !ui.Untrack(o.busy) {
						open.Set(false)
					}
				})
			})
		}
		if o.width > 0 {
			panel.Style(style.Width(o.width))
		}
		radius := float32(10)
		if k.tonal {
			radius = k.radius
		}
		s.frosted(panel).Style(
			style.MaxWidth(func() float32 { return max(room().Width-2*dialogMargin, 0) }),
			style.MaxHeight(func() float32 { return max(room().Height-2*dialogMargin, 0) }),
			style.Radius(radius), style.BorderWidth(k.line), style.BorderColor(k.border),
			style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 30, Spread: 0, Color: style.RGBA(0, 0, 0, 0.3)}), style.Overflow(style.Clip)).Label(o.title)
		if o.alert {
			withRole(panel, ui.RoleAlertDialog).Description(o.message)
		}
		fn(panel)
		if dialogShown != nil {
			dialogShown(s, o.key)
		}
	})
}

// fieldWidth is the width of a field or of another control in a dialog's
// body: w, or as wide as the body where it has less room, as on a phone,
// where the panel cut a field at its edge (#1587).
func fieldWidth(w float32) style.Attr {
	return style.Of(style.Width(w), style.MaxWidth(style.Percent(100)))
}

// closeDialog closes a dialog from its own buttons.
func (s *shell) closeDialog(open *ui.Signal[bool]) { open.Set(false) }

// dialog shows a dialog over the window while open is true: its title at
// the top, its actions, if any, at its foot, and its body between them,
// made as it opens. In a window too short for all of it, the actions stay
// in view and the body scrolls, under the title, which stays in view too
// unless it would leave the body less than a third of the room: a long
// title in a short window scrolls with the body. A hairline then parts the
// body from the title or the actions where it hides some of itself, and the
// body takes the focus with Tab, for the arrows, Page Up, Page Down, Home
// and End to scroll it; Tab passes over a body that shows whole, where it
// would stop at nothing. What should have the focus as the dialog opens asks
// for it, with AutoFocus: else the dialog itself has it, or its body where it
// scrolls. It opens at the top of its body.
func (s *shell) dialog(open *ui.Signal[bool], o dialogOptions, body, actions func()) {
	c := ui.Current()
	k := &s.lk
	size := c.Size()
	// A hairline keeps its width, and shows only while the body hides some
	// of itself on its side: the body's height stays as it scrolls.
	hairline := func(shows func() bool) func() style.Color {
		return func() style.Color {
			if shows() {
				return k.border
			}
			return style.Transparent
		}
	}
	s.dialogFrame(open, o, func(panel ui.Element) {
		// A dialog gives the focus to the first element that takes it, before
		// what asks for it has it: here the panel, which screen readers read
		// by the title and Tab passes over. A key or a letter does nothing
		// there, where a button would be pressed, a text field typed in and
		// its keyboard raised on a phone, as the dialog opens or is made
		// again under the user's hands.
		panel.TabStop(false).FocusRing(false)
		sc := ui.NewScrollState()
		over := func() bool { return sc.MaxY() > 0.5 }
		// How tall the title and the actions are, as they laid out last.
		titleH, footH := ui.NewSignal(float32(0)), ui.NewSignal(float32(0))
		measure := func(e ui.Element, at *ui.Signal[float32]) {
			sz := e.Size()
			ui.Watch(func() float32 { return sz.Get().Height }, func(h, _ float32) {
				if h > 0 {
					at.Set(h)
				}
			})
		}
		// The head is the title and 48 DIPs around it.
		pinned := ui.NewMemo(func() bool {
			return titleH.Get()+48+footH.Get() <= max(size.Get().Height-2*dialogMargin, 0)*2/3
		})
		// The title is as tall in the head as in the body, which are as wide.
		title := func() {
			sz := k.titleSize()
			if k.headings != headingsLight {
				// Material's headline small: a dialog's title.
				sz = k.size(1.5)
			}
			t := ui.Text(k.sentence(o.title)).Key(o.key+"-title").Style(style.FontSize(sz), style.FontWeight(style.Weight(k.titleWeight())), style.Font(k.display))
			heading(t, headTitle)
			measure(t, titleH)
		}
		bottom := float32(32)
		if actions != nil {
			bottom = 0
		}
		ui.DynamicOn(pinned.Get, func(pinned bool) {
			top := float32(32)
			if pinned {
				ui.Column().Style(style.NoShrink(true), style.BorderColor(hairline(func() bool { return over() && sc.Y() > 0.5 })), style.BorderWidth(0, 0, s.lk.line, 0), style.Padding(32, 32, 15)).Children(title)
				top = 0
			}
			// The body keeps room for the focus ring, drawn outside it, which
			// the panel would cut.
			// Not focusable before it scrolls, and named once it is: from then
			// on it stays so.
			focusable := false
			scrolls := ui.ScrollView()
			remoteScrolls(scrolls, sc)
			s.readsOver(scrolls)
			scrolls.Key(o.key + "-body").Style(style.Margin(0, 4, 0, 4)).TrackScroll(sc).
				Label(func() string {
					if over() || focusable {
						return locales.DialogMoreOf(o.title)
					}
					return ""
				})
			ui.Effect(func() {
				if on := over(); on || focusable {
					focusable = true
					scrolls.TabStop(on)
					// The keys scroll what holds the focus: the body, where
					// nothing else asked for it.
					if on && ui.Untrack(panel.Focused) {
						scrolls.AutoFocus(ui.FocusOptions{PreventScroll: true})
					}
				}
			})
			scrolls.Children(func() {
				ui.Column().Style(style.Padding(top, 28, bottom), style.Gap(16)).Children(func() {
					if !pinned {
						title()
					}
					body()
				})
			})
			if actions == nil {
				return
			}
			foot := ui.Row().Key(o.key+"-foot").Style(style.NoShrink(true), style.Gap(8), style.Justify(style.End), style.Wrap(true),
				style.BorderColor(hairline(func() bool { return over() && sc.Y() < sc.MaxY()-0.5 })), style.BorderWidth(s.lk.line, 0, 0, 0), style.Padding(15, 32, 32)).
				Children(actions)
			measure(foot, footH)
		})
	})
}

// dialogOf shows the dialog build makes of the value item holds, while it
// holds one but its zero value: as the subject a dialog edits. Closed, by
// its buttons, Escape or a click outside, it sets item to its zero value;
// another value while it shows makes it again for that value.
func dialogOf[T comparable](item *ui.Signal[T], build func(v T, open *ui.Signal[bool])) {
	var zero T
	ui.DynamicOn(item.Get, func(v T) {
		if v == zero {
			return
		}
		open := ui.NewSignal(true)
		ui.Watch(open.Get, func(on, was bool) {
			if !on && was && item.Peek() == v {
				item.Set(zero)
			}
		})
		build(v, open)
	})
}

// confirm asks before an action while open is true, in a dialog that is an
// alert: title, message, cancel, and ok, which has the focus as the dialog
// opens, for Enter to press it, and runs chosen. Choosing either, or
// Escape, closes the dialog, setting open to false; a click outside it does
// nothing.
func (s *shell) confirm(key string, open *ui.Signal[bool], title, message, ok string, chosen func()) {
	s.confirmWith(key, open, title, message, ok, locales.ShortcutsCancel(), chosen)
}

// confirmWith is confirm with its own words on the button that turns the
// question down.
func (s *shell) confirmWith(key string, open *ui.Signal[bool], title, message, ok, cancel string, chosen func()) {
	s.dialog(open, dialogOptions{key: key, title: title, width: 480, alert: true, message: message}, func() {
		ui.Text(message).Style(style.FontSize(s.lk.bodySize()))
	}, func() {
		s.dialogButton(key+"-cancel", cancel, false).OnClick(func() { s.closeDialog(open) })
		s.dialogButton(key+"-ok", ok, true).AutoFocus().OnClick(func() {
			s.closeDialog(open)
			chosen()
		})
	})
}
