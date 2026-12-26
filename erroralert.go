package main

import "github.com/egoist/mygo/ui"

// alertText is a text that tells of a problem just met, as why a page can't
// show, which screen readers read out as it appears (errorAlert). What stands
// for days, as a folder that can't be read, is plain text, read in its turn, as
// is what tells of an address half typed.
func (s *shell) alertText(text string) ui.Element {
	return s.errorAlert(ui.Text(text), func() string { return text })
}

// errorAlert has screen readers read t out, which shows words, the problem
// met, at once as it appears or changes. A computer's reads any alert; MyGo's
// phones pass on what is announced but not alerts (egoist/mygo#4573), so there
// it's announced too (#1664), while the page it's in shows. Once a MyGo release
// reads alerts on phones, the role alone does.
func (s *shell) errorAlert(t ui.Element, words func() string) ui.Element {
	withRole(t, ui.RoleAlert)
	if !onPhone {
		return t
	}
	c, now := ui.Current(), "" // the words told last
	pg, where := s.cur, ""
	if pg != nil {
		// Two pages that failed alike are two problems.
		where = pg.path + "\x00"
	}
	// An alert made again with the words it had, as what is around it
	// changed, is no news: the one it follows is let go of after it's made.
	drop := func(text string) {
		if text != "" {
			c.Post(func() { s.alerting[where+text]-- })
		}
	}
	ui.Watch(func() string {
		// A page the router keeps tells its problem as it shows.
		if pg != nil && !s.showsPage(pg) {
			return ""
		}
		return words()
	}, func(text, _ string) {
		drop(now)
		if now = text; text == "" {
			return
		}
		if s.alerting == nil {
			s.alerting = map[string]int{}
		}
		if s.alerting[where+text]++; s.alerting[where+text] == 1 {
			c.Announce(text)
		}
	})
	ui.OnCleanup(func() { drop(now) })
	return t
}
