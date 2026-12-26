package main

// The messages at the window's foot, as what an action came to (#1616): in
// MyGo's look, with their button at hand, for Go to the last message to give it
// the focus. One with a button waits longer while a screen reader runs: it is
// read out first, and the way to it is longer.

import (
	"cmp"
	"maps"
	"slices"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

// messageTime is how long a message with a button shows, and readTime how long
// with a screen reader. Its time stops while the focus is on the button.
const (
	messageTime = 8 * time.Second
	readTime    = 20 * time.Second
)

// message is t, which shows for as long as one with a button does, if it has one:
// longer where t says so, and until it's closed where t says that.
func (s *shell) message(t ui.Toast) ui.Toast {
	if t.Action == "" || t.Timeout < 0 {
		return t
	}
	if t.Timeout == 0 {
		t.Timeout = messageTime
	}
	if s.readerOn().Peek() {
		t.Timeout = max(t.Timeout, readTime)
	}
	return t
}

// showMessage shows t at the window's foot. One with a button that shows already, told
// anew, goes under the others, where the newest is; how far something is stays
// where it is. The focus on the button goes to the new one, as on Stop while an
// export goes on.
func (s *shell) showMessage(t ui.Toast) {
	c := ui.Current()
	if b, ok := s.messageButtons[t.ID]; ok && t.Action != "" && ui.Untrack(b.Focused) {
		s.messageFocus = t.ID
	}
	if t = s.message(t); t.ID != "" && t.Action != "" && t.Timeout >= 0 {
		c.CloseToast(t.ID)
	}
	c.AddToast(t)
}

// messages places the window's messages, and makes them: near the window's
// foot, clear of the system's navigation bar and the keyboard, and on a phone or
// a tablet at its top while a menu shows, which they would cover.
func (s *shell) messages() {
	safe, pm := ui.Current().SafeArea(), s.phoneMenu()
	ui.ToastViewportBase(func(v ui.Element) {
		v.Style(style.Gap(8), style.Align(style.Center), style.AlignSelf(style.Center), style.Dynamic(func() style.Attr {
			if pm.open.Get() {
				return style.Margin(safe.Get().Top+16, 16, 0, 16)
			}
			return style.Margin(style.AutoMargin, 16, safe.Get().Bottom+16, 16)
		}))
	}, func(t ui.ToastParts) {
		t.Root.Style(style.Direction(style.Horizontal), style.Align(style.Center), style.Gap(12), style.Padding(8, 14), style.Radius(8), style.MaxWidth(480),
			style.Background(style.Palette.Inverse), style.TextColor(style.Palette.InverseText),
			style.Shadow(style.BoxShadow{Y: 4, Blur: 16, Color: style.RGBA(0, 0, 0, 0.2)}))
		if t.Type == "error" {
			t.Root.Style(style.Background(style.Palette.Danger), style.TextColor(style.Palette.AccentText))
		}
		ui.Column().Style(style.Grow(1), style.Gap(2)).Children(func() {
			ui.Text(t.Title).Style(style.FontWeight(style.Medium))
			if t.Description != "" {
				ui.Text(t.Description).Style(style.Opacity(s.lk.quiet(0.75)))
			}
		})
		if t.Action == "" {
			return
		}
		b := s.pointerKeys(t.ActionButton()).Style(style.Padding(6, 14), style.Radius(s.lk.radiusSm), style.NoShrink(true), style.BorderWidth(s.lk.line),
			style.Background(style.RGBA(255, 255, 255, 0.15)), style.BorderColor(style.RGBA(255, 255, 255, 0.3)), style.TextColor(style.Palette.InverseText),
			s.hover(style.Background(style.RGBA(255, 255, 255, 0.25))), style.Pressed(style.Background(style.RGBA(255, 255, 255, 0.3))))
		b.Children(func() { ui.Text(t.Action).Style(style.SingleLine(true)) })
		s.messageButton(t.ID, b)
	})
}

// messageButton has b, the button of the message id being made, take the focus
// if the message's last one had it (showMessage), and keeps it for
// toLastMessage.
func (s *shell) messageButton(id string, b ui.Element) {
	if s.messageFocus == id {
		s.messageFocus = ""
		b.AutoFocus(ui.FocusOptions{FocusVisible: true})
	}
	if s.messageButtons == nil {
		s.messageButtons = map[string]ui.Element{}
	}
	s.messageButtons[id] = b
	ui.OnCleanup(func() {
		if s.messageButtons[id] == b {
			delete(s.messageButtons, id)
		}
	})
}

// toLastMessage gives the focus to the button of the newest message that has
// one: the lowest, as one that waited for room comes back above the others. The
// palette it may be run from, closing, leaves it there.
func (s *shell) toLastMessage() {
	if len(s.messageButtons) == 0 {
		s.tell(notice(locales.MessagesNone()))
		return
	}
	slices.MaxFunc(slices.Collect(maps.Values(s.messageButtons)), func(a, b ui.Element) int { return cmp.Compare(a.Bounds().Y, b.Bounds().Y) }).
		Focus(ui.FocusOptions{FocusVisible: true})
}

// readerOn is whether a screen reader reads the window, or another program that
// goes by what it tells of itself, as Switch Access, and some password managers:
// once one does, until the app ends. What it brings is unseen for that.
func (s *shell) readerOn() *ui.Signal[bool] {
	if s.reader == nil {
		s.reader = ui.NewSignal(false)
	}
	return s.reader
}

// noteReader sets readerOn once one reads e, a control the window always has.
// MyGo doesn't tell whether one runs, but asks an element for its parts only
// while one does.
func (s *shell) noteReader(e ui.Element) {
	on, c := s.readerOn(), ui.Current()
	if on.Peek() {
		return
	}
	e.AccessChildren(func(func(ui.AccessChild)) {
		if !on.Peek() {
			c.Post(func() { on.Set(true) })
		}
	})
}
