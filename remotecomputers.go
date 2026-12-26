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
	v := &s.remote.add
	addr := s.remoteAddrText()
	s.pageScroll(func() {
		s.island(func() {
			s.remoteVer().Get()
			rc.Find()
			ui.OnCleanup(c.After(rc.FindAgainIn(), s.touch))
			s.pageHeader(locales.RemoteTitle(), nil, nil)
			ui.Text(locales.RemotePhoneIntro()).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted), style.MaxWidth(640), style.Margin(0, 0, 16))
			computers := rc.Computers()
			if len(computers) == 0 {
				s.emptyLine(locales.RemotePhoneNone())
			}
			ui.Column().Style(style.Gap(4)).Children(func() {
				for _, cm := range computers {
					row := s.buttonBase().Key("computer-"+cm.ID).Style(style.Height(k.row), style.Padding(0, 12, 0, 12), style.Gap(16), style.Justify(style.Start), style.Radius(k.radiusSm), style.Cursor(style.CursorPointer),
						style.Pressed(style.Background(k.press))).Label(cm.Name)
					row.OnClick(func() {
						s.navigate(remotePath(cm.ID))
					})
					row.Children(func() {
						ui.Icon(icon("devices")).Style(style.FontSize(20), style.TextColor(k.text), style.NoShrink(true))
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
							ui.Text(cm.Name).Style(style.FontSize(k.bodySize()), style.SingleLine(true), style.MinWidth(0))
							if cm.Paired {
								ui.Text(locales.RemoteControlled()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
							}
						})
						ui.Icon(lineIcon("chevronRight")).Style(style.FontSize(16), style.TextColor(k.muted), style.NoShrink(true))
					})
				}
			})
			ui.Column().Style(style.Gap(8), style.MaxWidth(520), style.Margin(32, 0, 0)).Children(func() {
				ui.Text(locales.RemotePhoneAddress()).Style(style.FontSize(k.bodySize()))
				ui.Text(locales.RemotePhoneAddressHint()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					typed := func() bool { return strings.TrimSpace(addr.Get()) != "" }
					add := func() {
						if strings.TrimSpace(addr.Peek()) != "" && !v.busy {
							s.addComputer(addr.Peek())
						}
					}
					// A phone's keyboard of addresses, as typed: no capitals, no
					// corrections, and Go to add it.
					in := ui.TextInput(addr).Placeholder("192.168.1.20:52341").
						Keyboard(ui.KeyboardURL).Capitalize(ui.CapitalizeNone).Autocorrect(false).
						ReturnKey(ui.ReturnGo)
					in.OnSubmit(add)
					s.keepsClear(in.Element)
					in.Key("remote-address").Style(style.Grow(1), style.MinWidth(0)).Label(locales.RemotePhoneAddress())
					s.button("remote-add", locales.RemotePhoneAdd(), true).Disabled(func() bool { return v.busy || !typed() }).OnClick(add)
				})
				if v.problem != "" {
					s.alertText(v.problem).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger))
				}
			})
		})
	})
}

// addComputer looks for the computer at addr beside the main thread, and
// opens its page once found, or says why it found none.
func (s *shell) addComputer(addr string) {
	v := &s.remote.add
	v.busy, v.problem = true, ""
	s.touch()
	go func() {
		id, err := s.a.Remote().AddAddress(addr)
		s.update(func() {
			v.busy = false
			s.touch()
			if err != nil {
				v.problem = errorText(err)
				return
			}
			s.remoteAddrText().Set("")
			s.navigate(remotePath(id))
		})
	}()
}
