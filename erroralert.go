package main

import "github.com/egoist/mygo/ui"

// errorAlert has screen readers read t out, a text that shows words, the
// problem met, at once as it appears or changes. A computer's reads any alert;
// MyGo's phones pass on what is announced but not alerts (egoist/mygo#4573),
// so there it's announced too (#1664). Once a MyGo release reads alerts on
// phones, the role alone does.
func (s *shell) errorAlert(t ui.Element, words func() string) ui.Element {
	withRole(t, ui.RoleAlert)
	if !onPhone {
		return t
	}
	c, now := ui.Current(), "" // the words told last
	// An alert made again with the words it had, as what is around it
	// changed, is no news: the one it follows is let go of after it's made.
	drop := func(text string) {
		if text != "" {
			c.Post(func() { s.alerting[text]-- })
		}
	}
	ui.Watch(words, func(text, _ string) {
		drop(now)
		if now = text; text == "" {
			return
		}
		if s.alerting == nil {
			s.alerting = map[string]int{}
		}
		if s.alerting[text]++; s.alerting[text] == 1 {
			c.Announce(text)
		}
	})
	ui.OnCleanup(func() { drop(now) })
	return t
}
