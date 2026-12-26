package main

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// longQueueSheet is a phone's window with 30 tracks queued, the first
// playing, and its now playing sheet open on Up next.
func longQueueSheet(t *testing.T) (*shell, *ui.Tester) {
	t.Helper()
	return longQueueSheetOver(t, "/", 0)
}

// longQueueSheetOver is longQueueSheet over the page of path, scrolled down by
// down.
func longQueueSheetOver(t *testing.T, path string, down float32) (*shell, *ui.Tester) {
	t.Helper()
	was := onPhone
	onPhone = true
	t.Cleanup(func() { onPhone = was })
	var tracks []media.Track
	for i := range 30 {
		tracks = append(tracks, testTrack(fmt.Sprintf("yt:q%d", i), fmt.Sprintf("Song %02d", i), "Artist", "Album", media.SourceYouTube))
	}
	s := newTestShellWith(t, nil, func(a *app.App) player.Services { return testPlayer{a: a} }, player.Saved{Tracks: tracks})
	tt := testerOf(t, s, 390, 844)
	tt.SetInsets(47, 0, 34, 0)
	show(s, tt, path)
	if down > 0 {
		scrollBy(tt, down)
	}
	tapBarSong(t, s, tt)
	settle(tt)
	tapOn(t, s, tt, s.lk.words(locales.PanelUpNext()))
	settle(tt)
	if s.phone.pages.Peek() != sheetQueue || !tt.HasText("Song 03") {
		t.Fatalf("Up next shows page %d: %q", s.phone.pages.Peek(), tt.Texts())
	}
	return s, tt
}

// TestPhoneUpNextSwipeScrolls scrolls Up next by a finger swiping up from
// an entry's title, as Android's lists do, without moving the entry
// (#1253); a finger held still on it lifts it to reorder, and a tap plays
// it.
func TestPhoneUpNextSwipeScrolls(t *testing.T) {
	s, tt := longQueueSheet(t)

	// Held still, an entry lifts, and goes where the finger takes it.
	from, _ := tt.Find("Song 08")
	over, _ := tt.Find("Song 06")
	x, y := from.X+from.W/2, from.Y+from.H/2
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
	moved := func() bool {
		got := queueTitlesOf(s)
		return slices.Index(got, "Song 08") == slices.Index(got, "Song 06")-1
	}
	for deadline := time.Now().Add(5 * time.Second); !moved(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("an entry held, then dragged over Song 06, left the queue as %q", queueTitlesOf(s))
		}
	}
	drain(s)
	tt.Frame()

	// A swipe from an entry's title scrolls, and moves no entry.
	before := queueTitlesOf(s)
	at, ok := tt.Find("Song 05")
	if !ok {
		t.Fatal("no Song 05")
	}
	x, y = at.X+at.W/2, at.Y+at.H/2
	fingerSwipe(tt, x, y, x, y-300)
	drain(s)
	tt.Frame()
	if got := queueTitlesOf(s); !slices.Equal(got, before) {
		t.Fatalf("a swipe moved an entry: %q", got)
	}
	if now, ok := tt.Find("Song 05"); ok && now.Y > at.Y-150 {
		t.Errorf("a swipe of 300 DIPs scrolled Song 05 from %v to %v", at.Y, now.Y)
	}

	// A tap plays an entry, once the list came to rest.
	tt.Advance(3 * time.Second)
	tapOn(t, s, tt, "Song 20")
	s.settle(t, func(st player.State) bool {
		cur, ok := st.Current()
		return ok && cur.Track.Title == "Song 20"
	})
}
