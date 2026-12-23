package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

// dialogMargin is the least room a dialog leaves to each edge of the
// window.
const dialogMargin = 24

// dialogOptions tell what a dialog is. key keeps its elements, and where
// its body is scrolled, apart from another dialog's; title heads it, and
// names it to assistive technology; width is its panel's, or 0 for as
// wide as what it holds. An alert, as a question asked before an action,
// is one to assistive technology too, which reads message after the
// title; a click outside it does nothing.
type dialogOptions struct {
	key, title string
	width      float32
	alert      bool
	message    string
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// dialogScroll is where the body of a dialog is scrolled; how tall its
// title and its actions were, as a frame before laid them out; and shown,
// whether the frame showed the dialog.
type dialogScroll struct {
	state       ui.ScrollState
	title, foot float32
	shown       bool
}

// dialogFrame shows a dialog's panel over the dimmed window while *open is
// true, fn building what it holds. The panel is never wider or taller than
// the window less dialogMargin at each edge, and cuts what it holds there.
// Escape closes it, setting *open to false, and so does a click outside
// it, but for an alert's.
func (s *shell) dialogFrame(open *bool, o dialogOptions, fn func(panel ui.Element)) {
	c := ui.Current()
	k := &s.lk
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	w, h := c.Size()
	// What the system draws over the window, as a phone's bars and the keyboard
	// its text fields raise, is not the dialog's room: it lays out in the rest,
	// so its actions stay in reach.
	// TODO(mygo 1.0): c.SafeArea() returns a ui.Reader[ui.Insets] in 1.0: read it with Get in a binding to follow it
	top, right, bottom, left := c.SafeArea()
	w, h = max(w-left-right, 0), max(h-top-bottom, 0)
	ui.DialogBase(open, func(back, panel ui.Element) {
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		back.Background(style.RGBA(0, 0, 0, 0.4)).Padding(top, right, bottom, left)
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if o.alert && back.Clicked() {
			// DialogBase closed it for the click outside, which an alert
			// doesn't heed.
			*open = true
		}
		if o.width > 0 {
			// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
			panel.Width(o.width)
		}
		radius := float32(10)
		if k.tonal {
			radius = k.radius
		}
		// TODO(mygo 1.0): .MaxWidth(max(w-2*dialogMargin, 0)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .MaxHeight(max(h-2*dialogMargin, 0)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(k.border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		s.frosted(panel).Style(style.MaxWidth(max(w-2*dialogMargin, 0)), style.MaxHeight(max(h-2*dialogMargin, 0)), style.Radius(radius), style.BorderWidth(1), style.BorderColor(k.border), style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 30, Spread: 0, Color: style.RGBA(0, 0, 0, 0.3)}), style.Overflow(style.Clip)).Label(o.title)
		if o.alert {
			panel.Role(ui.RoleAlertDialog).Description(o.message)
		}
		fn(panel)
	})
}

// dialog shows a dialog over the window while *open is true: its title at
// the top, its actions, if any, at its foot, and its body between them.
// In a window too short for all of it, the actions stay in view and the
// body scrolls, under the title, which stays in view too unless it would
// leave the body less than a third of the room: a long title in a short
// window scrolls with the body. A hairline then parts the body from the
// title or the actions where it hides some of itself, and the body takes
// the focus with Tab, for the arrows, Page Up, Page Down, Home and End to
// scroll it. What should have the focus as the dialog opens asks for it,
// with AutoFocus: else the body could take it.
func (s *shell) dialog(open *bool, o dialogOptions, body, actions func()) {
	c := ui.Current()
	if !*open {
		return
	}
	k := &s.lk
	ds := s.dialogScrolls[o.key]
	if ds == nil {
		// The body's height shows once the frame is laid out: the next
		// one tells whether it scrolls.
		ds = &dialogScroll{}
		s.dialogScrolls[o.key] = ds
		// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
		c.Invalidate()
	}
	ds.shown = true
	sc := &ds.state
	over := sc.MaxY > 0.5
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	_, h := c.Size()
	// The head is the title and 48 DIPs around it.
	pinned := ds.title+48+ds.foot <= max(h-2*dialogMargin, 0)*2/3
	// A hairline keeps its width, and shows only while the body hides
	// some of itself on its side: the body's height stays as it scrolls.
	hairline := func(shows bool) style.Color {
		if shows {
			return k.border
		}
		return style.Transparent
	}
	// measure keeps how tall e showed in the frame before, if it did, in
	// *at, and asks for another frame when that changed where the title
	// goes.
	measure := func(e ui.Element, at *float32) {
		if v := e.Bounds().H; v > 0 && v != *at {
			*at = v
			c.Invalidate()
		}
	}
	// The title is as tall in the head as in the body, which are as wide.
	title := func() {
		size := k.titleSize()
		if k.headings != headingsLight {
			// Material's headline small: a dialog's title.
			size = k.size(1.5)
		}
		// TODO(mygo 1.0): .FontSize(size) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.titleWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		measure(ui.Text(k.sentence(o.title)).Key(o.key+"-title").Style(style.FontSize(size), style.FontWeight(style.Weight(k.titleWeight())), style.Font(k.display)), &ds.title)
	}
	s.dialogFrame(open, o, func(panel ui.Element) {
		top := float32(32)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if pinned {
			// TODO(mygo 1.0): .BorderColor(hairline(over && sc.Y > 0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			ui.Column().Style(style.NoShrink(true), style.BorderColor(hairline(over && sc.Y > 0.5)), style.BorderWidth(0, 0, 1, 0)).Padding(32, 32, 15).Children(title)
			top = 0
		}
		// The body keeps room for the focus ring, drawn outside it, which
		// the panel would cut.
		b := ui.ScrollView().Key(o.key + "-body").Style(style.Margin(0, 4, 0, 4)).TrackScroll(sc)
		if over {
			b.Focusable().Label(locales.DialogMoreOf(o.title))
		}
		bottom := float32(32)
		if actions != nil {
			bottom = 0
		}
		b.Children(func() {
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			ui.Column().Padding(top, 28, bottom).Style(style.Gap(16)).Children(func() {
				if !pinned {
					title()
				}
				body()
			})
		})
		if actions == nil {
			if ds.foot != 0 {
				ds.foot = 0
				c.Invalidate()
			}
			return
		}
		// TODO(mygo 1.0): .BorderColor(hairline(over && sc.Y < sc.MaxY-0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		foot := ui.Row().Key(o.key+"-foot").Style(style.NoShrink(true), style.Gap(8), style.Justify(style.End), style.Wrap(true), style.BorderColor(hairline(over && sc.Y < sc.MaxY-0.5)), style.BorderWidth(1, 0, 0, 0)).Padding(15, 32, 32).
			Children(actions)
		measure(foot, &ds.foot)
	})
}

// confirm asks before an action while *open is true, in a dialog that is
// an alert: title, message, cancel, and ok, which has the focus as the
// dialog opens, for Enter to press it. It reports whether the user chose
// ok, in the frame they did. Choosing either, or Escape, closes the
// dialog, setting *open to false; a click outside it does nothing.
func (s *shell) confirm(key string, open *bool, title, message, ok string) (chosen bool) {
	return s.confirmWith(key, open, title, message, ok, locales.ShortcutsCancel())
}

// confirmWith is confirm with its own words on the button that turns the
// question down.
func (s *shell) confirmWith(key string, open *bool, title, message, ok, cancel string) (chosen bool) {
	s.dialog(open, dialogOptions{key: key, title: title, width: 480, alert: true, message: message}, func() {
		// TODO(mygo 1.0): .FontSize(s.lk.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(message).Style(style.FontSize(s.lk.bodySize()))
	}, func() {
		// TODO(mygo 1.0): this handler changes *open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.dialogButton(key+"-cancel", cancel, false).OnClick(func() {
			*open = false
		})
		// TODO(mygo 1.0): this handler changes chosen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.dialogButton(key+"-ok", ok, true).AutoFocus().OnClick(func() {
			*open, chosen = false, true
		})
	})
	return chosen
}

// sweepDialogs forgets where the bodies of the dialogs the frame didn't
// show were scrolled: a dialog opens again at the top of its body.
func (s *shell) sweepDialogs() {
	for key, ds := range s.dialogScrolls {
		if !ds.shown {
			delete(s.dialogScrolls, key)
		}
		ds.shown = false
	}
}
