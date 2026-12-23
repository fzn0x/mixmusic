package main

import (
	"encoding/json"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// The main window comes back to the page it showed, scrolled as far, after
// the system ended MixMusic in the background (#886): a phone ends apps
// there without a word, and its user comes back to them as they left
// them. MyGo asks what to keep as the app goes to the background
// (App.OnSaveState), and gives it back at the next start
// (App.RestoredState), unless the user meant to leave. Desktops never ask.

// place is where the main window was: the router's location, with its
// query, and how far the page scrolled.
type place struct {
	Location string  `json:"location"`
	Y        float32 `json:"y,omitempty"`
}

// placeWait is how long a page that comes back has to load as far as it
// scrolled: until then it shows from its top, and after, it goes as far
// as it can.
const placeWait = 10 * time.Second

// saveState and restoredState are MyGo's, which tests replace.
var (
	saveState     = func(fn func() []byte) { mygo.App.OnSaveState(fn) }
	restoredState = func() []byte { return mygo.App.RestoredState() }
)

// keepPlace has the main window keep its place as MixMusic goes to the
// background, and come back to the place kept, if the system ended it
// there.
func (s *shell) keepPlace() {
	saveState(s.place)
	if data := restoredState(); data != nil {
		s.comeBack(data)
	}
}

// place is where the main window is, as JSON. MyGo asks on the main
// thread, which builds the window.
func (s *shell) place() []byte {
	data, err := json.Marshal(place{Location: s.router.Location(), Y: s.pageY()})
	if err != nil {
		return nil
	}
	return data
}

// backTo is the scroll of the page that comes back, until it applies.
type backTo struct {
	place
	until time.Time
}

// comeBack shows the page of data, a place kept, and has it scroll as far
// once it loaded as far (scrollBack).
func (s *shell) comeBack(data []byte) {
	var p place
	if json.Unmarshal(data, &p) != nil || p.Location == "" {
		return
	}
	if p.Location != s.router.Location() {
		s.router.Replace(p.Location)
	}
	if p.Y > 0 {
		s.back = &backTo{place: p, until: time.Now().Add(placeWait)}
	}
}

// scrollBack scrolls the page shown, which sc keeps, as far as it was
// before the system ended MixMusic, once the page is that tall: not once
// another page shows, nor once the user scrolled it. After placeWait, it
// goes as far as it can.
func (s *shell) scrollBack(sc *ui.ScrollState) {
	b := s.back
	if b == nil {
		return
	}
	type at struct{ y, maxY float32 }
	ui.Watch(func() at { return at{sc.Y(), sc.MaxY()} }, func(v, _ at) {
		switch {
		case s.back != b:
		case s.router.Location() != b.Location || v.y > 0:
			s.back = nil
		case v.maxY >= b.Y:
			sc.ScrollTo(sc.X(), b.Y)
			s.back = nil
		}
	})
	c := ui.Current()
	ui.OnCleanup(c.After(max(time.Until(b.until), 0), func() {
		if s.back == b {
			sc.ScrollTo(sc.X(), sc.MaxY())
			s.back = nil
		}
	}))
}
