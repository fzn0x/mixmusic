package main

// The phone's page of the computers it controls (#900), which the More tab
// opens: those with remote control on that it finds on the network, each
// opening its page, which pairs with it, and a box that adds one by the
// address its Settings › Remote control shows, where the network drops
// the multicast that finds them, as an emulator's NAT does.

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

// remoteComputersPath is the page of the computers.
const remoteComputersPath = "/remote"

// remoteAdd is the box of an address: what it holds, whether a computer is
// being looked for there, and why the last look found none.
type remoteAdd struct {
	addr    string
	busy    bool
	problem string
}

// remoteComputersPage lists the computers found, and adds one by its
// address. It looks for them again as it shows, unless it did a moment ago,
// and every while it shows: a computer turned on meanwhile, or one a look
// missed, shows without the page being opened again.
func (s *shell) remoteComputersPage() {
	c := ui.Current()
	k := &s.lk
	rc := s.a.Remote()
	rc.Find()
	// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
	c.After(rc.FindAgainIn())
	v := &s.remote.add
	s.pageScroll(func() {
		s.pageHeader(locales.RemoteTitle(), nil, nil)
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Text(locales.RemotePhoneIntro()).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted), style.MaxWidth(640)).Margin(0, 0, 16)
		computers := rc.Computers()
		if len(computers) == 0 {
			s.emptyLine(locales.RemotePhoneNone())
		}
		ui.Column().Style(style.Gap(4)).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, cm := range computers {
				// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
				// TODO(mygo 1.0): .Height(k.row) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				row := s.buttonBase().Style(style.Height(k.row), style.Padding(0, 12, 0, 12), style.Gap(16), style.Justify(style.Start), style.Radius(k.radiusSm), style.Cursor(style.CursorPointer)).Label(cm.Name)
				// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
				if row.Pressed() {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					row.Background(k.press)
				}
				row.OnClick(func() {
					s.navigate(remotePath(cm.ID))
				})
				row.Children(func() {
					// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(icon("devices")).Style(style.FontSize(20), style.TextColor(k.text), style.NoShrink(true))
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
						// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(cm.Name).Style(style.FontSize(k.bodySize()), style.SingleLine(true), style.MinWidth(0))
						if cm.Paired {
							// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(locales.RemoteControlled()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
						}
					})
					// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(lineIcon("chevronRight")).Style(style.FontSize(16), style.TextColor(k.muted), style.NoShrink(true))
				})
			}
		})
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Column().Style(style.Gap(8), style.MaxWidth(520)).Margin(32, 0, 0).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.RemotePhoneAddress()).Style(style.FontSize(k.bodySize()))
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.RemotePhoneAddressHint()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				typed := strings.TrimSpace(v.addr) != ""
				// A phone's keyboard of addresses, as typed: no capitals, no
				// corrections, and Go to add it.
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep v.addr in a *ui.Signal and pass it
				in := ui.TextInput(&v.addr).Placeholder("192.168.1.20:52341").
					Keyboard(ui.KeyboardURL).Capitalize(ui.CapitalizeNone).Autocorrect(false).
					ReturnKey(ui.ReturnGo).Key("remote-address").Style(style.Grow(1), style.MinWidth(0)).
					Label(locales.RemotePhoneAddress())

				add := s.button("remote-add", locales.RemotePhoneAdd(), true).Disabled(v.busy || !typed)
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
				if (add.Clicked() || in.Submitted()) && typed && !v.busy {
					s.addComputer(v.addr)
				}
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if v.problem != "" {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(v.problem).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger))
			}
		})
	})
}

// addComputer looks for the computer at addr beside the main thread, and
// opens its page once found, or says why it found none.
func (s *shell) addComputer(addr string) {
	v := &s.remote.add
	v.busy, v.problem = true, ""
	go func() {
		id, err := s.a.Remote().AddAddress(addr)
		s.update(func() {
			v.busy = false
			if err != nil {
				v.problem = errorText(err)
				return
			}
			v.addr = ""
			s.navigate(remotePath(id))
		})
	}()
}
