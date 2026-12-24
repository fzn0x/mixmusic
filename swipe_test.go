package main

import (
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// TestPhoneTrackSwipes swipes a track's row on a phone (#912): to the
// left, it reveals Play next and Add to queue, which queue it; to the
// right, Like, which likes it, then Unlike once liked.
func TestPhoneTrackSwipes(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s := newTestShell(t)
	tr := testTracks[2]
	album := media.Album{ID: "al-x", Title: "Paper Lanterns", Source: media.SourceYouTube, Tracks: []media.Track{tr}}
	s.loads["album:al-x"] = &loaded[media.Album]{done: true, value: album}
	s.p.PlayTracks([]media.Track{testTracks[0]}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := testerOf(t, s, 390, 844)
	show(s, tt, "/album/al-x")
	row, ok := tt.Find(tr.Title)
	if !ok {
		t.Fatalf("no row of %s: %q", tr.Title, tt.Texts())
	}
	y := row.Y + row.H/2
	// The actions lie behind the row, which a swipe moves aside: where
	// the title shows tells, cut away by the row's edge when it goes far.
	title := func() (x, w float32) { r, _ := tt.Find(tr.Title); return r.X, r.W }
	fingerSwipe(tt, 300, y, 60, y)
	if x, w := title(); w > 0 && x > row.X-100 {
		t.Fatalf("a swipe to the left left the title at %v, %v wide", x, w)
	}
	tapOn(t, s, tt, locales.PanelAddToQueue())
	s.settle(t, func(st player.State) bool {
		return slices.ContainsFunc(st.Queue, func(it player.Item) bool { return it.Track.ID == tr.ID })
	})
	settle(tt)
	if x, w := title(); x != row.X || w == 0 {
		t.Errorf("the row stays open after its action: the title at %v, %v wide", x, w)
	}

	fingerSwipe(tt, 60, y, 300, y)
	if x, _ := title(); x < row.X+60 {
		t.Fatalf("a swipe to the right left the title at %v", x)
	}
	tapOn(t, s, tt, locales.PlayerLike())
	until(t, s, tt, "the track to be liked", func() bool { return s.a.IsLiked(tr.ID) })
	// The window hears of the like after it is kept, and makes the row again
	// each time, which closes one that a swipe holds open.
	until(t, s, tt, "a liked track's swipe to reveal Unlike", func() bool {
		fingerSwipe(tt, 60, y, 300, y)
		_, ok := tt.Find(locales.SwipeUnlike())
		return ok
	})
}

// TestComputerRowsDontSwipe keeps a computer's rows as they were.
func TestComputerRowsDontSwipe(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = false
	s := newTestShell(t)
	tr := testTracks[2]
	album := media.Album{ID: "al-x", Title: "Paper Lanterns", Source: media.SourceYouTube, Tracks: []media.Track{tr}}
	s.loads["album:al-x"] = &loaded[media.Album]{done: true, value: album}
	tt := testerOf(t, s, 1280, 900)
	show(s, tt, "/album/al-x")
	// No actions behind its rows, which a phone's swipe would reveal.
	if _, ok := tt.Find(locales.PanelPlayNext()); ok {
		t.Error("a computer's row has swipe actions")
	}
	row, _ := tt.Find(tr.Title)
	fingerSwipe(tt, row.X+row.W-20, row.Y+row.H/2, row.X+20, row.Y+row.H/2)
	if r, _ := tt.Find(tr.Title); r.X != row.X || tt.HasText(locales.SwipeUnlike()) {
		t.Errorf("a computer's row swipes: from %v to %v", row.X, r.X)
	}
}
