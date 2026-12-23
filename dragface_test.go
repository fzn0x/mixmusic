package main

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// TestPhoneMixSwipeScrolls scrolls a mix ordered by hand by a finger
// swiping up from a track's title, without moving the track (#1257); a
// finger held still on it lifts it to reorder, and a tap plays it.
func TestPhoneMixSwipeScrolls(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s := newTestShell(t)
	var tracks []media.Track
	for i := range 30 {
		tracks = append(tracks, testTrack(fmt.Sprintf("yt:m%d", i), fmt.Sprintf("Song %02d", i), "Artist", "Album", media.SourceYouTube))
	}
	mix, err := s.svc.Collection.CreatePlaylist("Night drive", "", tracks)
	if err != nil {
		t.Fatal(err)
	}
	tt := testerOf(t, s, 390, 844)
	tt.SetInsets(47, 0, 34, 0)
	show(s, tt, playlistPath(mix.ID))
	until(t, s, tt, "the mix's tracks", func() bool { return tt.HasText("Song 03") })
	settle(tt)
	order := func() []string {
		p, err := s.svc.Catalog.PlaylistStart(t.Context(), mix.ID)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, tr := range p.Tracks {
			out = append(out, tr.Title)
		}
		return out
	}

	// shown are the tracks whose titles show, top down.
	shown := func() []string {
		var out []string
		for i := range 30 {
			if r, ok := tt.Find(fmt.Sprintf("Song %02d", i)); ok && r.H > 0 && r.Y+r.H < float32(tt.Image().Bounds().Dy())-s.phone.foot {
				out = append(out, fmt.Sprintf("Song %02d", i))
			}
		}
		return out
	}

	// A swipe from a track's title scrolls, and moves no track.
	before, seen := order(), shown()
	if len(seen) < 2 {
		t.Fatalf("the mix shows %q", seen)
	}
	at, _ := tt.Find(seen[len(seen)-1])
	x, y := at.X+at.W/2, at.Y+at.H/2
	fingerSwipe(tt, x, y, x, y-300)
	drain(s)
	tt.Frame()
	if got := order(); !slices.Equal(got, before) {
		t.Fatalf("a swipe moved a track: %q", got)
	}
	if now, ok := tt.Find(seen[len(seen)-1]); ok && now.H > 0 && now.Y > at.Y-150 {
		t.Errorf("a swipe of 300 DIPs scrolled %s from %v to %v", seen[len(seen)-1], at.Y, now.Y)
	}

	// Held still, a track lifts, and goes where the finger takes it.
	tt.Advance(3 * time.Second)
	seen = shown()
	if len(seen) < 4 {
		t.Fatalf("the mix shows %q", seen)
	}
	// Low in the view: the page's bar covers its top.
	lift, onto := seen[len(seen)-2], seen[len(seen)-4]
	from, _ := tt.Find(lift)
	over, _ := tt.Find(onto)
	x, y = from.X+from.W/2, from.Y+from.H/2
	tt.FingerDown(pt(x, y))
	for range 8 {
		tt.Advance(100 * time.Millisecond)
	}
	for i := float32(1); i <= 10; i++ {
		tt.FingerMove(pt(x, y+(over.Y-from.Y)*i/10))
		tt.Advance(16 * time.Millisecond)
	}
	tt.FingerUp(pt(x, y+(over.Y-from.Y)))
	settle(tt)
	until(t, s, tt, "the track held and dragged moved", func() bool {
		got := order()
		return slices.Index(got, lift) == slices.Index(got, onto)-1
	})

	// A tap plays a track.
	tt.Advance(3 * time.Second)
	seen = shown()
	tapOn(t, s, tt, seen[len(seen)-1])
	if got, ok := playsSoon(s, seen[len(seen)-1]); !ok {
		t.Errorf("a tap on %s played %q", seen[len(seen)-1], got)
	}
}

// TestPhoneLyricsSourceTap turns a source of lyrics off by a tap on its
// words on a phone, as its switch does: the row drags, and its words take
// the tap (#1257).
func TestPhoneLyricsSourceTap(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s, tt := lyricsSourcesShell(t)
	tapOn(t, s, tt, "Unison")
	if got := keptSources(s); !slices.Contains(got, "unison off") {
		t.Errorf("a tap on Unison keeps %q", got)
	}
}
