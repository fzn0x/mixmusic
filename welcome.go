package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

// The first start of a new install asks which music services MixMusic
// shows (#951), as a browser's first start asks for its search engine: a
// tickbox for each, which Settings › Accounts › Music services changes
// later. Settings of an earlier version never ask (settings.Settings's
// UnmarshalJSON), and the page counts as answered once it showed.

// welcomePath is the page of the first start.
const welcomePath = "/welcome"

// offerServices shows the page of the first start, once, as a new install
// starts.
func (s *shell) offerServices() {
	if s.set.ServicesOffered {
		return
	}
	s.set.ServicesOffered = true
	s.save()
	s.router.Replace(welcomePath)
}

// welcomePage is the page of the first start: a tickbox for each service,
// which takes effect at once, and Continue, which goes to Home.
func (s *shell) welcomePage() {
	k := &s.lk
	s.pageScroll(func() {
		s.pageHeader(locales.WelcomeTitle(), nil, nil)
		ui.Column().Style(style.Gap(20), style.MaxWidth(560)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(deviceWords(locales.WelcomeLead, locales.WelcomeLeadDevice)).Style(style.FontSize(k.bodySize()))
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, m := range s.musicServices() {
				ui.Column().Style(style.Gap(4)).Children(func() {
					// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
					if s.pointerKeys(ui.Checkbox(m.on, m.name).Key("welcome-" + m.key)).Changed() {
						s.servicesChanged()
					}
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(m.description).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Margin(0, 0, 0, 28))
				})
			}
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.WelcomeChange()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			ui.Row().Children(func() {
				s.button("welcome-continue", locales.WelcomeContinue(), true).OnClick(func() {
					s.router.Replace("/")
				})
			})
		})
	})
}
