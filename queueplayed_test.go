package main

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// playedShell is a computer's window with Up next open on a queue of 30
// tracks, Song 12 playing: Song 00 to Song 11 played before it.
func playedShell(t *testing.T) (*shell, *ui.Tester) {
	t.Helper()
	s := newTestShell(t)
	s.panel.Set("queue")
	var tracks []media.Track
	for i := range 30 {
		tracks = append(tracks, testTrack(fmt.Sprintf("yt:q%d", i), fmt.Sprintf("Song %02d", i), "Artist", "Album", media.SourceYouTube))
	}
	s.p.PlayTracks(tracks, 12)
	s.settle(t, func(st player.State) bool { return st.Index == 12 && len(st.Queue) == 30 })
	tt := tester(t, s)
	until(t, s, tt, "Up next", func() bool { return tt.HasText("Song 13") })
	return s, tt
}

// topOfUpNext is where Up next's list starts: below the panel's head.
func topOfUpNext(t *testing.T, s *shell, tt *ui.Tester) float32 {
	t.Helper()
	head, ok := tt.Find(s.lk.words(locales.PanelUpNext()))
	if !ok {
		t.Fatalf("no Up next: %q", tt.Texts())
	}
	return head.Y + head.H
}

// shownAt is the top of the first text title, and whether it shows in the
// list that starts at top: not scrolled out of view above it.
func shownAt(tt *ui.Tester, title string, top float32) (float32, bool) {
	r, ok := tt.Find(title)
	return r.Y, ok && r.H > 0 && r.Y+r.H/2 > top
}

// TestUpNextListsPlayed lists the entries played before the one playing,
// above Now playing under a heading of their own (#1256): Up next opens
// on Now playing, the played ones a scroll up away. A played entry plays
// again with a double click, and Now playing comes back to the top.
func TestUpNextListsPlayed(t *testing.T) {
	s, tt := playedShell(t)
	// Song 12 is the player bar's too: the entry after it tells where
	// Now playing is.
	top := topOfUpNext(t, s, tt)
	if y, ok := shownAt(tt, "Song 13", top); !ok || y > top+150 {
		t.Fatalf("Up next opens with Song 13, next, at %v, under its top at %v", y, top)
	}
	if _, ok := shownAt(tt, "Song 11", top); ok {
		t.Errorf("Up next opens with Song 11, played, in view")
	}

	at, _ := tt.Find("Song 13")
	for range 10 {
		tt.Scroll(pt(at.X, at.Y), 0, -400)
		tt.Frame()
	}
	settle(tt)
	if !tt.HasText(s.lk.words(locales.PanelPlayed())) {
		t.Errorf("no heading over the played entries: %q", tt.Texts())
	}
	for _, title := range []string{"Song 00", "Song 01", "Song 02"} {
		if _, ok := shownAt(tt, title, top); !ok {
			t.Fatalf("scrolled to its top, Up next doesn't show %s: %q", title, tt.Texts())
		}
	}

	r, _ := tt.Find("Song 01")
	tt.RightClickAt(pt(r.X+r.W/2, r.Y+r.H/2))
	redraw(s)
	menu := tt.Menu()
	if !slices.Contains(menu, locales.PanelPlayNext()) {
		t.Errorf("a played entry's menu has no Play next: %q", menu)
	}
	for _, no := range []string{locales.PanelRemoveFromQueue(), locales.TrackSelectItem()} {
		if slices.Contains(menu, no) {
			t.Errorf("a played entry's menu has %q: %q", no, menu)
		}
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	r, _ = tt.Find("Song 03")
	tt.ClickAt(pt(r.X+r.W/2, r.Y+r.H/2))
	tt.Advance(50 * time.Millisecond)
	tt.ClickCount(pt(r.X+r.W/2, r.Y+r.H/2), 2)
	s.settle(t, func(st player.State) bool {
		cur, ok := st.Current()
		return ok && cur.Track.Title == "Song 03" && len(st.Queue) == 30
	})
	until(t, s, tt, "Song 03 at the top", func() bool {
		y, ok := shownAt(tt, "Song 04", top)
		return ok && y <= top+150
	})
	if _, ok := shownAt(tt, "Song 02", top); ok {
		t.Errorf("as Song 03 plays again, Song 02, played, stays in view")
	}
}

// TestUpNextShowsNoPlayedHeadingAtStart lists no played entries, and no
// heading for them, while the first entry plays.
func TestUpNextShowsNoPlayedHeadingAtStart(t *testing.T) {
	s, tt := swipeShell(t)
	s.p.PlayAt(0)
	s.settle(t, func(st player.State) bool { return st.Index == 0 })
	tt.Frame()
	if tt.HasText(s.lk.words(locales.PanelPlayed())) {
		t.Errorf("Up next shows a played heading with nothing played: %q", tt.Texts())
	}
}
