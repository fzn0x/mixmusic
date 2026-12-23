package main

import (
	"log"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(desktopRows, 21, (*shell).controlRows) }

// controlWords find the programs' rows in the search of the settings.
const controlWords = "control api remote stream deck script curl powershell token http command"

// controlRows let the programs on this computer control MixMusic, in
// Settings › Desktop › Programs on this computer (#591): the switch, the
// token they carry, and an example of each of the two ways to send it.
func (s *shell) controlRows() {
	k := &s.lk
	s.row(locales.ControlTitle(), locales.ControlAbout(), func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.Overlay.ControlServer }, locales.ControlLabel()).Key("control-server")
	}, controlWords)
	if !s.set.Overlay.ControlServer {
		return
	}
	s.rowWith(locales.ControlTokenTitle(), func() {
		ui.Text(locales.ControlTokenDescription())
	}, func() {
		s.button("control-token-new", locales.ControlTokenNew(), false).OnClick(func() {
			if err := s.svc.System.NewControlToken(); err != nil {
				log.Printf("mixmusic: control: a new token: %v", err)
				s.tell(noticeOf(err))
			}
		})
	}, controlWords)
	st := s.svc.System.ControlStatus()
	if !st.On {
		return
	}
	base := "http://" + st.Addr
	s.rowWith(locales.ControlAddressTitle(), func() {
		ui.Text(base + "/control/state").Style(style.TextColor(k.text))
		ui.Text(locales.ControlAddressNote())
	}, func() {
		for _, kind := range app.ControlExampleKinds() {
			a := struct{ key, kind, label string }{"control-curl", kind, locales.ControlCopyCurl()}
			if kind == "powershell" {
				a.key, a.label = "control-powershell", locales.ControlCopyPowerShell()
			}
			s.button(a.key, a.label, false).OnClick(func() {
				ex, err := s.svc.System.ControlExample(a.kind)
				if err != nil {
					s.tell(noticeOf(err))
					return
				}
				copyText(ex)
			})
		}
	}, controlWords)
}
