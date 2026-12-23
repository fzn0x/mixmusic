package main

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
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
	sp := &s.here
	shown := sp.built && sp.path == s.pagePath && s.capScroll == nil
	// Where the sections start down the page, and their sides, as laid out
	// last: the view's, which follows.
	mark := ui.Box().Key("sections-start").Style(style.AlignSelf(style.Stretch))
	start, _, measured := s.downPage(mark)
	if shown && measured {
		b, in := mark.LayoutBounds(), sp.content.LayoutBounds()
		sp.inset = sectionInset{left: b.X - in.X, top: start, right: in.X + in.W - b.X - b.W}
	}
	was := s.router.Transition
	s.router.Transition = ui.PageFade
	defer func() { s.router.Transition = was }()
	r.View(func(in *ui.Route) {
		if shown {
			s.placeSection(in, start, measured)
		}
		section(strings.TrimPrefix(in.Path(), "/"))
	})
}

// sectionInset is how far a section sits in from the sides of the page's
// content, and down from its top.
type sectionInset struct{ left, top, right float32 }

// sectionPlace is where the page scrolled while a section showed, which
// the section's page keeps while the history holds it.
type sectionPlace struct {
	y     float32
	shown bool
}

// sectionPlaceKey keys a section's place among the states of its page.
type sectionPlaceKey struct{}

// placeSection scrolls the page for the section of route in as it shows:
// to where the page was, for a section shown again, and for one shown
// anew, to the page's top if the page showed further down than start,
// where the sections start.
func (s *shell) placeSection(in *ui.Route, start float32, measured bool) {
	// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
	place := ui.Local(in.Page(), sectionPlaceKey{}, func() sectionPlace { return sectionPlace{} })
	if place == nil {
		return
	}
	sp := &s.here
	if sp.section != place {
		sp.section = place
		sc := s.pageScrolled()
		switch {
		case place.shown:
			sc.Y = place.y
		case measured && s.pageY() > start:
			sc.Y = 0
		}
	}
	place.y, place.shown = s.pageY(), true
}
