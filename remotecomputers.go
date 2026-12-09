package main

// The phone's page of the computers it controls (#900), which the More tab
// opens: those with remote control on that it finds on the network, each
// opening its page, which pairs with it, and a box that adds one by the
// address its Settings › Remote control shows, where the network drops
// the multicast that finds them, as an emulator's NAT does.

import (
	"strings"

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
func (s *shell) remoteComputersPage(c *ui.Context) {
	k := &s.lk
	rc := s.a.Remote()
	rc.Find()
	c.After(rc.FindAgainIn())
	v := &s.remote.add
	s.pageScroll(c, func() {
		s.pageHeader(c, locales.RemoteTitle(), nil, nil)
		ui.Text(c, locales.RemotePhoneIntro()).FontSize(k.bodySize()).TextColor(k.muted).Margin(0, 0, 16).MaxWidth(640)
		computers := rc.Computers()
		if len(computers) == 0 {
			s.emptyLine(c, locales.RemotePhoneNone())
		}
		ui.Column(c).Gap(4).Children(func() {
			for _, cm := range computers {
				row := s.buttonBase(c.Key("computer-" + cm.ID)).Height(k.row).PaddingX(12).Gap(16).Justify(ui.Start).
					Radius(k.radiusSm).Label(cm.Name).Cursor(ui.CursorPointer)
				if row.Pressed() {
					row.Background(k.press)
				}
				if row.Clicked() {
					s.navigate(remotePath(cm.ID))
				}
				row.Children(func() {
					ui.Icon(c, icon("devices")).FontSize(20).TextColor(k.text).Shrink(0)
					ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
						ui.Text(c, cm.Name).FontSize(k.bodySize()).SingleLine().MinWidth(0)
						if cm.Paired {
							ui.Text(c, locales.RemoteControlled()).FontSize(k.smallSize()).TextColor(k.muted).SingleLine()
						}
					})
					ui.Icon(c, lineIcon(c, "chevronRight")).FontSize(16).TextColor(k.muted).Shrink(0)
				})
			}
		})
		ui.Column(c).Gap(8).Margin(32, 0, 0).MaxWidth(520).Children(func() {
			ui.Text(c, locales.RemotePhoneAddress()).FontSize(k.bodySize())
			ui.Text(c, locales.RemotePhoneAddressHint()).FontSize(k.smallSize()).TextColor(k.muted)
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				typed := strings.TrimSpace(v.addr) != ""
				// A phone's keyboard of addresses, as typed: no capitals, no
				// corrections, and Go to add it.
				in := ui.TextInput(c.Key("remote-address"), &v.addr).Grow(1).MinWidth(0).Placeholder("192.168.1.20:52341").
					Label(locales.RemotePhoneAddress()).Keyboard(ui.KeyboardURL).Capitalize(ui.CapitalizeNone).Autocorrect(false).
					ReturnKey(ui.ReturnGo)
				add := s.button(c, "remote-add", locales.RemotePhoneAdd(), true).Disabled(v.busy || !typed)
				if (add.Clicked() || in.Submitted()) && typed && !v.busy {
					s.addComputer(v.addr)
				}
			})
			if v.problem != "" {
				ui.Text(c, v.problem).FontSize(k.smallSize()).TextColor(k.danger)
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
