package main

// Settings › Desktop › Remote control (#353): whether the other computers
// with MixMusic on the network may find this one, pair with it and
// control it, the addresses a phone types to pair with it (#900), and the
// computers paired, each with Remove; then control from a phone's browser
// (#560, remotephone.go).

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings("desktop", 15, (*shell).remoteSettings) }

// remoteSettings turn remote control on and off, and list the computers
// paired, with Remove.
func (s *shell) remoteSettings() {
	rc := s.a.Remote()
	s.group(locales.RemoteTitle(), func() {
		turning := s.remote.turning != nil
		first := rc.On()
		if turning {
			first = *s.remote.turning
		}
		on := ui.NewSignal(first)
		s.row(locales.RemoteSwitch(), locales.RemoteAbout(rc.Name()), func() {
			s.switchOf(on, locales.RemoteSwitch()).Key("remote-control").Disabled(turning).OnChange(func() {
				s.setRemote(on.Peek())
			})
		}, "remote control another computer laptop desktop network pair")
		if fw := s.a.Firewall(); first && fw != nil {
			s.readFirewall(fw)
			if s.firewallKeepsOut() {
				s.hint(locales.RemoteFirewallHint())
			}
		}
		// Where a phone that doesn't find it types it (#900).
		if addrs := rc.Addresses(); first && len(addrs) > 0 {
			s.row(locales.RemoteAddresses(), locales.RemoteAddressesAbout(), func() {
				ui.Column().Style(style.Align(style.End), style.Gap(2)).Children(func() {
					for _, a := range addrs {
						ui.Text(a).Style(style.FontSize(s.lk.smallSize()), style.FontFeatures("tnum")).Selectable()
					}
				})
			}, "address ip port phone")
		}
		paired := rc.Paired()
		if len(paired) == 0 {
			s.hint(locales.RemoteNoPaired())
		}
		for _, p := range paired {
			s.row(p.Name, pairedAbout(p), func() {
				s.button("remote-remove-"+p.ID, locales.RemoteRemove(), false).Label(locales.RemoteRemoveLabel(p.Name)).OnClick(func() {
					s.forgetPaired(p)
				})
			}, "paired computer remove forget")
		}
		// A phone's browser (#560).
		s.phoneSettings()
	})
}

// pairedAbout tells what a computer paired does to this one, and this one
// to it.
func pairedAbout(p app.PairedComputer) string {
	var about string
	switch {
	case p.ControlsThis && p.Controlled:
		about = locales.RemoteBothWays()
	case p.ControlsThis:
		about = locales.RemoteCanControl()
	case p.Controlled:
		about = locales.RemoteControlled()
	}
	if !p.Paired.IsZero() {
		about = locales.RemotePaired(about, p.Paired.Local())
	}
	return about
}

// setRemote turns remote control on or off beside the main thread: the key
// may be made, and the system asked to keep it, the first time.
func (s *shell) setRemote(on bool) {
	s.remote.turning = &on
	s.touch()
	go func() {
		err := s.a.Remote().SetOn(on)
		s.update(func() {
			s.remote.turning = nil
			s.touch()

			// Listening, MixMusic may have been let in or kept out, by
			// Windows Firewall's question: it's read again.
			s.firewall.reread()
			if err != nil {
				s.tell(remoteNotice(err))
			}
		})
	}()
}

// forgetPaired removes a computer paired: it may no longer control this
// one, and this one no longer controls it.
func (s *shell) forgetPaired(p app.PairedComputer) {
	go func() {
		err := s.a.Remote().Forget(p.ID)
		s.update(func() {
			if err != nil {
				s.tell(remoteNotice(err))
				return
			}
			s.tell(notice(locales.RemoteRemoved(p.Name)))
		})
	}()
}
