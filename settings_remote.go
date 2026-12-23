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
		on := rc.On()
		if s.remote.turning != nil {
			on = *s.remote.turning
		}
		s.row(locales.RemoteSwitch(), locales.RemoteAbout(rc.Name()), func() {
			// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
			sw := s.switchOf(&on).Label(locales.RemoteSwitch()).Disabled(s.remote.turning != nil)
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if sw.Changed() {
				s.setRemote(on)
			}
		}, "remote control another computer laptop desktop network pair")
		if fw := s.a.Firewall(); on && fw != nil {
			s.readFirewall(fw)
			if s.firewallKeepsOut() {
				s.hint(locales.RemoteFirewallHint())
			}
		}
		// Where a phone that doesn't find it types it (#900).
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if addrs := rc.Addresses(); on && len(addrs) > 0 {
			s.row(locales.RemoteAddresses(), locales.RemoteAddressesAbout(), func() {
				ui.Column().Style(style.Align(style.End), style.Gap(2)).Children(func() {
					for _, a := range addrs {
						// TODO(mygo 1.0): .FontSize(s.lk.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
	go func() {
		err := s.a.Remote().SetOn(on)
		s.update(func() {
			s.remote.turning = nil
			// Listening, MixMusic may have been let in or kept out, by
			// Windows Firewall's question: it's read again.
			s.firewall.reread()
			if err != nil {
				s.notes = append(s.notes, remoteNotice(err))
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
				s.notes = append(s.notes, remoteNotice(err))
				return
			}
			s.notes = append(s.notes, notice(locales.RemoteRemoved(p.Name)))
		})
	}()
}
