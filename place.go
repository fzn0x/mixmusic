package main

import (
	"encoding/json"
	"sync/atomic"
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
// asked is set while a frame is asked for.
type backTo struct {
	place
	until time.Time
	asked atomic.Bool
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

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// scrollBack scrolls the page shown, which sc keeps, as far as it was
// before the system ended MixMusic, once the page is that tall: not once
// another page shows, nor once the user scrolled it. After placeWait, it
// goes as far as it can. Until then, a frame comes now and then, as the
// page loads, for the one after its content grew.
func (s *shell) scrollBack(sc *ui.ScrollState) {
	c := ui.Current()
	b := s.back
	switch {
	case b == nil:
		return
	case s.router.Location() != b.Location || sc.Y > 0:
		s.back = nil
	case sc.MaxY >= b.Y:
		sc.Y, s.back = b.Y, nil
	case time.Now().After(b.until):
		sc.Y, s.back = sc.MaxY, nil
	default:
		if b.asked.CompareAndSwap(false, true) {
			time.AfterFunc(100*time.Millisecond, func() {
				b.asked.Store(false)
				// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
				c.Invalidate()
			})
		}
	}
}
