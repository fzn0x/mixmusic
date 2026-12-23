package main

import (
	"log"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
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
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.Overlay.ControlServer).Label(locales.ControlLabel()).Changed() {
			s.save()
		}
	}, controlWords)
	if !s.set.Overlay.ControlServer {
		return
	}
	s.rowWith(locales.ControlTokenTitle(), func() {
		ui.Text(locales.ControlTokenDescription())
	}, func() {
		// TODO(mygo 1.0): this handler changes s.notes, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.button("control-token-new", locales.ControlTokenNew(), false).OnClick(func() {
			if err := s.svc.System.NewControlToken(); err != nil {
				log.Printf("mixmusic: control: a new token: %v", err)
				s.notes = append(s.notes, noticeOf(err))
			}
		})
	}, controlWords)
	st := s.svc.System.ControlStatus()
	if !st.On {
		return
	}
	base := "http://" + st.Addr
	s.rowWith(locales.ControlAddressTitle(), func() {
		// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(base + "/control/state").Style(style.TextColor(k.text))
		ui.Text(locales.ControlAddressNote())
	}, func() {
		for _, kind := range app.ControlExampleKinds() {
			a := struct{ key, kind, label string }{"control-curl", kind, locales.ControlCopyCurl()}
			if kind == "powershell" {
				a.key, a.label = "control-powershell", locales.ControlCopyPowerShell()
			}
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if !s.button(a.key, a.label, false).Clicked() {
				continue
			}
			ex, err := s.svc.System.ControlExample(a.kind)
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
				continue
			}
			copyText(ex)
		}
	}, controlWords)
}
