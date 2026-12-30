package main

import (
	"net/url"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

// The pages whose pivots switch their sections, Settings, the Library,
// Explore and the Marketplace, are layouts around their sections (#1063).
// Each section was a page of its own, and the router faded the whole page
// in as a pivot changed it, or slid it in from the page's own path, as
// from "/settings" to "/settings/playback": the page's title and its
// pivots went with it. Now the page, matched with a rest that names the
// section, as "/settings/{tab...}", builds its header around a view of the
// router's pages of its sections (Route.View): the header stays, where it
// was, and keeps its state, as the focus of the pivot pressed, and only
// the section fades in.

// oneSection tells whether the rest a page of sections matched, tab, names
// a section, or none, for the page's own path: "/settings/playback/x" is
// no page.
func oneSection(tab string) bool { return !strings.Contains(tab, "/") }

// sectionPivot is the pivot of a page of sections at path, whose tabs are
// the ones ids tells: at first the one tab names, or the first where it
// names none of them, as the page's own path. One chosen goes to its path.
// follow moves the pivot to the tab of the section the router shows, as a
// link or Back changes it.
func (s *shell) sectionPivot(path, tab string, ids func() []string) (pick *ui.Signal[int], follow func(tab string)) {
	at := func(tab string) int { return max(slices.Index(ids(), tab), 0) }
	current := tab
	pick = ui.NewSignal(at(tab))
	ui.Watch(pick.Get, func(i, was int) {
		if tabs := ids(); i != was && i >= 0 && i < len(tabs) && i != at(current) {
			s.router.Replace(path + "/" + tabs[i])
		}
	})
	return pick, func(tab string) {
		ui.Current().Post(func() {
			current = tab
			pick.Set(at(tab))
		})
	}
}

// sectionView builds the section shown of a page of sections, r, under
// what the page built of itself: section builds the section named tab, ""
// for the page's own path.
//
// The page scrolls as one, its header with the section, as other pages do
// (pageScroll). A section shown anew keeps the page where it was while it
// showed where the sections start, as it does for a pivot to be pressed,
// so that the header stays still; from further down, as from a link at
// the foot of another section, it shows the page from its top, as a page
// new to the window does. A section shown again, as Back returns to it,
// shows where it was.
//
// The router slides a page in that goes deeper, as from "/settings" to
// "/settings/playback", and fades one in across, as from there to
// "/settings/accounts". No section is deeper than another: the view fades
// them all in, as the router's Transition, which it reads as it builds,
// says while it does.
func (s *shell) sectionView(r *ui.Route, section func(tab string)) {
	pg := s.hereBuilt()
	// Where the sections start down the page, and their sides, as laid out
	// last: the view's, which follows.
	mark := ui.Box().Key("sections-start").Style(style.AlignSelf(style.Stretch))
	var start float32
	var measured bool
	ui.Watch(mark.Size().Get, func(ui.Size, ui.Size) {
		top, _, ok := downPageOf(pg, mark)
		if !ok {
			return
		}
		start, measured = top, true
		b, in := mark.LayoutBounds(), pg.content.LayoutBounds()
		pg.inset.Set(sectionInset{left: b.X - in.X, top: top, right: in.X + in.W - b.X - b.W})
	})
	// The first section is made with the page, which shows where it
	// starts: it places the page only as it shows again (placeSection).
	first := true
	ui.Current().Post(func() { first = false })
	page := s.cur
	r.View(func(in *ui.Route) {
		in.Transition(ui.PageFade)
		// It takes the focus as it shows: screen readers read the page's name.
		in.Title(s.barName(in, page.title.Get))
		// The page is at the section's path while the section shows, which a
		// swipe back makes before the router is there.
		path := ui.Untrack(in.Location)
		if u, err := url.Parse(path); err == nil {
			path = u.Path
		}
		v := s.here.visitOf(path, ui.Untrack(in.Active))
		if v == nil {
			v = &visit{path: path}
		}
		if pg != s.here.none {
			v.page = pg
		}
		s.placeSection(in, pg, v, first, func() (float32, bool) { return start, measured })
		s.alsoAt(pg, path)
		sec := s.sectionOf(page, path)
		sec.active = in.Active
		s.inPage(sec, func() {
			if tab := strings.TrimPrefix(in.Path(), "/"); oneSection(tab) {
				section(tab)
			} else {
				s.nothingHere(locales.ShellLostWhy())
			}
		})
	})
}

// sectionInset is how far a section sits in from the sides of the page's
// content, and down from its top.
type sectionInset struct{ left, top, right float32 }

// sectionPlace is where the page scrolled while a section showed, which
// the section keeps while the history holds it.
type sectionPlace struct {
	y     float32
	shown bool
}

// placeSection scrolls the page pg for the section of route in as it
// shows: to where the page was, for a section shown again, and for one
// shown anew, to the page's top if the page showed further down than where
// the sections start, which where tells. The first section, made with the
// page, shows where the page starts, and is placed as it shows again; in
// capture mode, none is. The visit v keeps where the section was as the
// page is made again (visits.go).
func (s *shell) placeSection(in *ui.Route, pg *pageHere, v *visit, first bool, where func() (float32, bool)) {
	if v.section == nil {
		v.section = &sectionPlace{}
	}
	sc, at := s.scrollOf(pg), v.section
	active := false
	ui.Watch(in.Active, func(on, _ bool) {
		if active = on; on {
			pg.showing = v
		}
		if !on || s.capScroll != nil {
			return
		}
		if first {
			first = false
			return
		}
		switch start, measured := where(); {
		case at.shown:
			sc.ScrollTo(0, at.y)
		case measured && max(sc.Y(), 0) > start:
			sc.ScrollTo(0, 0)
		}
	})
	ui.Watch(sc.Y, func(y, _ float32) {
		if active {
			at.y, at.shown = max(y, 0), true
		}
	})
}
