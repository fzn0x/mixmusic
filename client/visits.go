package main

// Where the pages of the history are scrolled. The router keeps the pages
// it made as they are, but the window is made again for a theme or a text
// size, and on a phone for the full-screen lyrics (mainPane), and its pages
// with it: the one shown at once, and those behind it as the user goes back
// to them. Each goes on from where its own visit left it. The router tells
// no visit from another of the same page, so the shell follows its history.

import (
	"math"
	"net/url"

	"github.com/egoist/mygo/ui"
)

// mostVisits is how many entries the router's history keeps.
const mostVisits = 100

// visit is an entry of the router's history: its path, its page while it is
// made, and where that was scrolled once it isn't. Entries side by side that
// differ by their query alone show one page, and are one visit. Those to the
// sections of one page share it, each with its place in it.
type visit struct {
	path    string
	page    *pageHere
	y       float32
	section *sectionPlace
	// found is what its page shows of a search, while it is made (searchfound.go).
	found *searchFound
}

// leave keeps where v's page is scrolled as it goes: for a section it
// doesn't show, where that was.
func (v *visit) leave() {
	v.y = v.page.at
	if v.section != nil && v.page.showing != v {
		v.y = v.section.y
	}
	v.page = nil
}

// visited follows the router's history as it is about to change, as the
// router's BeforeNavigate: a page visited anew is a visit of its own, which
// shows from its top.
func (s *shell) visited(ev ui.NavigationEvent) bool {
	sp, path := &s.here, ev.To
	if u, err := url.Parse(ev.To); err == nil {
		path = u.Path
	}
	s.leaveMarket(path)
	next := &visit{path: path}
	if was := sp.visits[sp.at]; was.path == path {
		next = was
	} else {
		s.gripLeft()
	}
	switch ev.Kind {
	case ui.NavigatePush:
		sp.visits = append(sp.visits[:sp.at+1], next)
		sp.visits = sp.visits[max(0, len(sp.visits)-mostVisits):]
		sp.at = len(sp.visits) - 1
		return true
	case ui.NavigateBack, ui.NavigateForward:
		step := -1
		if ev.Kind == ui.NavigateForward {
			step = 1
		}
		for i := sp.at + step; i >= 0 && i < len(sp.visits); i += step {
			if sp.visits[i].path == path {
				sp.at = i
				return true
			}
		}
	}
	sp.visits[sp.at] = next
	return true
}

// visitOf is the visit of the page of path, or its section, being made: the
// one shown, or the nearest before it, as a swipe back makes the page it
// goes to before the router is there, which isn't active yet. It is nil for
// what the history doesn't hold.
func (sp *shownPage) visitOf(path string, active bool) *visit {
	at := sp.at
	if !active {
		at--
	}
	for i := at; i >= 0; i-- {
		if sp.visits[i].path == path {
			return sp.visits[i]
		}
	}
	return nil
}

// take has pg be v's page until it goes, and returns where v was scrolled:
// where its page is, for one still made as the window is made again.
func (sp *shownPage) take(v *visit, pg *pageHere) (y float32) {
	if v != nil {
		if v.page != nil {
			v.leave()
		}
		v.page, y = pg, v.y
	}
	ui.OnCleanup(func() {
		for _, v := range sp.visits {
			if v.page == pg {
				v.leave()
			}
		}
	})
	return y
}

// stillAt tells whether a page scrolled to y is where it was put, as
// positions round to the screen's pixels.
func stillAt(y, put float32) bool { return math.Abs(float64(y-put)) <= 0.5 }
