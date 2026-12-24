package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestRowMadeAgainStaysOnItsPage makes a row again in the earlier of two
// visits to one page: it is of that visit's page, not of the one made last
// at the path.
func TestRowMadeAgainStaysOnItsPage(t *testing.T) {
	s := newTestShell(t)
	again := ui.NewSignal(0)
	visits := []*visit{{path: "/x"}, {path: "/x"}}
	s.here.visits, s.here.at = visits, 1
	var of [2][]*pageHere
	tt := partTester(t, s, func() {
		for i, v := range visits {
			s.inPage(s.newPage("/x"), func() {
				s.cur.visit = v
				s.pageScroll(func() {
					pg := s.cur
					ui.DynamicOn(again.Get, func(int) {
						s.inPage(s.partOf(pg), func() {
							_, p := s.pinRow("row")
							of[i] = append(of[i], p.pg)
						})
					})
				})
			})
		}
	}, 400, 400)
	settle(tt)
	again.Set(1)
	settle(tt)
	for i, v := range visits {
		if len(of[i]) != 2 || of[i][0] != v.page || of[i][1] != v.page {
			t.Errorf("visit %d: its row is of its page: %v, and made again: %v", i, of[i][0] == v.page, len(of[i]) == 2 && of[i][1] == v.page)
		}
	}
}

// TestBackToTheFirstSection goes back to the section a page of sections was
// made with, from one that shows the page from its top: the page is where
// it was.
func TestBackToTheFirstSection(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 500)
	s.navigate("/settings/playback")
	settle(tt)
	s.hereOf("").scroll.ScrollTo(0, 400)
	settle(tt)
	for i := range 2 {
		s.navigate("/settings/about")
		settle(tt)
		if y := s.hereOf("").scroll.Y(); stillAt(y, 400) {
			t.Fatalf("another section shows the page at %v too", y)
		}
		s.router.Back()
		settle(tt)
		if y := s.hereOf("").scroll.Y(); s.router.Path() != "/settings/playback" || !stillAt(y, 400) {
			t.Errorf("back %d at %s, the page is at %v, want 400", i+1, s.router.Path(), y)
		}
	}
}
