package main

import (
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
func (s *shell) welcomePage(c *ui.Context) {
	k := &s.lk
	s.pageScroll(c, func() {
		s.pageHeader(c, locales.WelcomeTitle(), nil, nil)
		ui.Column(c).Gap(20).MaxWidth(560).Children(func() {
			ui.Text(c, deviceWords(locales.WelcomeLead, locales.WelcomeLeadDevice)).FontSize(k.bodySize())
			for _, m := range s.musicServices() {
				ui.Column(c).Gap(4).Children(func() {
					if s.pointerKeys(ui.Checkbox(c.Key("welcome-"+m.key), m.on, m.name)).Changed() {
						s.servicesChanged()
					}
					ui.Text(c, m.description).FontSize(k.smallSize()).TextColor(k.muted).Margin(0, 0, 0, 28)
				})
			}
			ui.Text(c, locales.WelcomeChange()).FontSize(k.smallSize()).TextColor(k.muted)
			ui.Row(c).Children(func() {
				if s.button(c, "welcome-continue", locales.WelcomeContinue(), true).Clicked() {
					s.router.Replace("/")
				}
			})
		})
	})
}
