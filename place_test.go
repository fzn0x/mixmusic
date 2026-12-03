package main

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestPlaceComesBack keeps the page the main window shows, and how far it
// scrolled, as MixMusic goes to the background, and the window of the next
// start, after the system ended MixMusic there, shows that page (#886).
// The page scrolls as far once it loaded as far: a playlist that loads a
// few tracks first waits for the rest.
func TestPlaceComesBack(t *testing.T) {
	s := newTestShell(t)
	p := longPlaylist(s, "yt:PLlong", "Late night drive", 80)
	tt := tester(t, s)
	show(s, tt, playlistPath(p.ID))
	scrollBy(tt, 1500)
	y := s.pageY()
	if y < 500 {
		t.Fatalf("the playlist scrolled to %v", y)
	}
	var kept func() []byte
	wasSave, wasRestored := saveState, restoredState
	t.Cleanup(func() { saveState, restoredState = wasSave, wasRestored })
	saveState = func(fn func() []byte) { kept = fn }
	restoredState = func() []byte { return nil }
	s.keepPlace()
	data := kept()
	var got place
	if err := json.Unmarshal(data, &got); err != nil || got.Location != playlistPath(p.ID) || got.Y != y {
		t.Fatalf("kept %s (%v), want the playlist at %v", data, err, y)
	}

	next := newTestShell(t)
	longPlaylist(next, p.ID, p.Title, 3)
	restoredState = func() []byte { return data }
	next.keepPlace()
	ntt := tester(t, next)
	ntt.Advance(time.Second)
	if loc := next.router.Location(); loc != playlistPath(p.ID) {
		t.Fatalf("the next start shows %q, want the playlist", loc)
	}
	if next.back == nil {
		t.Fatal("the scroll was given up before the playlist loaded")
	}
	longPlaylist(next, p.ID, p.Title, 80)
	for range 3 {
		ntt.Frame()
	}
	if got := next.pageY(); got != y {
		t.Errorf("loaded, the playlist scrolled to %v, want %v", got, y)
	}
	if next.back != nil {
		t.Error("the scroll still waits once it applied")
	}
}

// TestPlaceLeftAlone gives up the scroll of the page that came back once
// the user scrolled it first, or opened another page, and goes as far as
// it can after placeWait.
func TestPlaceLeftAlone(t *testing.T) {
	data, _ := json.Marshal(place{Location: playlistPath("yt:PLlong"), Y: 3000})
	start := func(n int) (*shell, *ui.Tester) {
		s := newTestShell(t)
		longPlaylist(s, "yt:PLlong", "Late night drive", n)
		s.comeBack(data)
		tt := tester(t, s)
		tt.Advance(time.Second)
		return s, tt
	}

	s, tt := start(20)
	scrollBy(tt, 100)
	scrolled := s.pageY()
	longPlaylist(s, "yt:PLlong", "Late night drive", 80)
	for range 3 {
		tt.Frame()
	}
	if s.back != nil || s.pageY() != scrolled {
		t.Errorf("scrolled by the user to %v, the page went to %v", scrolled, s.pageY())
	}

	s, tt = start(20)
	show(s, tt, "/")
	if s.back != nil {
		t.Error("another page shown, the scroll still waits")
	}

	s, tt = start(20)
	if s.back == nil {
		t.Fatal("20 tracks scrolled as far as 3000")
	}
	// Over before the frames: Windows' clock moves in steps, and in
	// the same step time.Now() is not after the wait's end.
	s.back.until = time.Now().Add(-time.Millisecond)
	tt.Frame()
	tt.Frame()
	if s.back != nil || s.pageY() == 0 {
		t.Errorf("after placeWait, the page went to %v", s.pageY())
	}
}
