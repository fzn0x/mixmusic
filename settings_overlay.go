package main

// Settings › On the desktop › Now playing for overlays (#344): a server
// on this computer that tells what plays to the overlay of a stream, with
// the addresses to copy. It is off at first; internal/overlay serves it.

import (
	"errors"
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(desktopRows, 20, (*shell).overlayRows) }

// overlayWords find the overlay rows in the search of the settings.
const overlayWords = "overlay obs stream streaming streamer browser source now playing api server http port twitch"

// overlayRows turn the server of overlays on and off, and, while it's on,
// choose its port and show the addresses to copy.
func (s *shell) overlayRows() {
	s.row(locales.OverlayTitle(), locales.OverlayAbout(), func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.OverlayServer).Label(locales.OverlayLabel()).Changed() {
			s.save()
		}
	}, overlayWords)
	if !s.set.OverlayServer && !s.set.Overlay.ControlServer {
		return
	}
	k := &s.lk
	s.rowWith(locales.OverlayPortTitle(), func() {
		ui.Text(locales.OverlayPortDescription())
	}, func() {
		if s.set.OverlayPort != settings.DefaultOverlayPort && s.link("overlay-port-reset", locales.OverlayPortReset()) {
			s.set.OverlayPort = settings.DefaultOverlayPort
			delete(s.drafts, "overlay-port")
			s.save()
		}
		in, _ := s.settingInput("overlay-port", strconv.Itoa(s.set.OverlayPort), func(v string) {
			n, err := strconv.Atoi(v)
			if err != nil || n < 1024 || n > 65535 {
				s.notes = append(s.notes, noticeOf(errors.New(locales.OverlayPortRange())))
				delete(s.drafts, "overlay-port")
				return
			}
			s.set.OverlayPort = n
			s.save()
		})
		in.Width(90).MaxLength(5).Label(locales.OverlayPortTitle())
	}, overlayWords)
	st := s.svc.System.OverlayStatus()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if st.Err != "" {
		s.rowWith(locales.OverlayAddressTitle(), func() {
			// TODO(mygo 1.0): .TextColor(k.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.OverlayAddressProblem(st.Err)).Style(style.TextColor(k.danger))
		}, func() {}, overlayWords)
		return
	}
	if !st.On || !s.set.OverlayServer {
		return
	}
	base := "http://" + st.Addr
	for _, a := range []struct{ key, title, path, what string }{
		{"overlay-page", locales.OverlayBrowserSourceTitle(), "/overlay", locales.OverlayBrowserSourceNote()},
		{"overlay-data", locales.OverlayDataTitle(), "/now-playing", locales.OverlayDataNote()},
	} {
		s.rowWith(a.title, func() {
			// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(base + a.path).Style(style.TextColor(k.text))
			ui.Text(a.what)
		}, func() {
			s.button(a.key, locales.OverlayCopy(), false).OnClick(func() {
				copyText(base + a.path)
			})
		}, overlayWords)
	}
}
