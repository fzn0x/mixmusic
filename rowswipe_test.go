package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// shiftDrag presses at x, y with Shift held, moves by dx, dy in ten steps,
// and lets go if release is set. Shift is let go of then.
func shiftDrag(tt *ui.Tester, x, y, dx, dy float32, release bool) {
	tt.HoldModifiers(ui.Shift)
	tt.Frame()
	tt.Press(x, y)
	tt.Frame()
	for i := float32(1); i <= 10; i++ {
		tt.Move(x+dx*i/10, y+dy*i/10)
		tt.Advance(16 * time.Millisecond)
	}
	if release {
		tt.Release(x+dx, y+dy)
		tt.HoldModifiers(0)
		tt.Frame()
	}
}

// rowOf finds the text title, which the tests press, and where.
func rowOf(t *testing.T, tt *ui.Tester, title string) (x, y float32) {
	t.Helper()
	r, ok := tt.Find(title)
	if !ok {
		t.Fatalf("no %q: %q", title, tt.Texts())
	}
	return r.X + r.W/2, r.Y + r.H/2
}

// swipeAlbum shows an album of the test tracks at its page, with the
// first playing, and returns its tester.
func swipeAlbum(t *testing.T) (*shell, *ui.Tester) {
	t.Helper()
	s := newTestShell(t)
	album := media.Album{ID: "al-x", Title: "Paper Lanterns", Source: media.SourceYouTube, Tracks: testTracks}
	s.loads["album:al-x"] = &loaded[media.Album]{done: true, value: album}
	s.p.PlayTracks(testTracks[:1], 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := tester(t, s)
	show(s, tt, "/album/al-x")
	return s, tt
}

// queued tells whether the queue holds the track t after the first.
func queued(s *shell, t media.Track) bool {
	return slices.ContainsFunc(s.p.State().Queue[1:], func(it player.Item) bool { return it.Track.ID == t.ID })
}

// TestShiftSwipeTrack slides a track's row with Shift held: to the right
// it plays the track next, to the left it adds it to the queue, and the
// strip it uncovers names the action.
func TestShiftSwipeTrack(t *testing.T) {
	s, tt := swipeAlbum(t)
	next, add := testTracks[3], testTracks[4]
	x, y := rowOf(t, tt, next.Title)
	shiftDrag(tt, x, y, 100, 0, false)
	if !tt.HasText(strings.ToLower(locales.PanelPlayNext())) {
		t.Errorf("the strip of a swipe to the right shows %q", tt.Texts())
	}
	tt.Release(x+100, y)
	tt.HoldModifiers(0)
	s.settle(t, func(st player.State) bool { return len(st.Queue) == 2 })
	if got := s.p.State().Queue[1].Track.ID; got != next.ID {
		t.Errorf("the track queued next is %s, not %s", got, next.ID)
	}
	settle(tt)
	if !tt.HasText(locales.PanelPlaysNext(next.Title)) {
		t.Errorf("no notice of %s playing next: %q", next.Title, tt.Texts())
	}
	if nx, _ := rowOf(t, tt, next.Title); nx != x {
		t.Errorf("the row stayed slid: its title is at %v, was at %v", nx, x)
	}

	x, y = rowOf(t, tt, add.Title)
	shiftDrag(tt, x, y, -100, 0, false)
	if !tt.HasText(strings.ToLower(locales.PanelAddToQueue())) {
		t.Errorf("the strip of a swipe to the left shows %q", tt.Texts())
	}
	tt.Release(x-100, y)
	tt.HoldModifiers(0)
	s.settle(t, func(st player.State) bool { return len(st.Queue) == 3 })
	if got := s.p.State().Queue[2].Track.ID; got != add.ID {
		t.Errorf("the track added is %s, not %s", got, add.ID)
	}
}

// TestShiftSwipeArms arms the action at swipeArm, which the row's strip
// deepens for, and disarms it under swipeDisarm: letting go decides, and a
// row let go short of the line does nothing.
func TestShiftSwipeArms(t *testing.T) {
	s, tt := swipeAlbum(t)
	tr := testTracks[3]
	x, y := rowOf(t, tt, tr.Title)
	// Short of the line.
	shiftDrag(tt, x, y, swipeArm-10, 0, true)
	settle(tt)
	s.drain()
	if queued(s, tr) {
		t.Fatal("a row let go short of the line queued its track")
	}
	if nx, _ := rowOf(t, tt, tr.Title); nx != x {
		t.Errorf("the row didn't spring home: its title is at %v, was at %v", nx, x)
	}
	// Past the line, then back under swipeDisarm.
	shiftDrag(tt, x, y, swipeArm+20, 0, false)
	if !s.swipe.armed {
		t.Fatal("the action wasn't armed past the line")
	}
	tt.Move(x+swipeDisarm+4, y)
	tt.Frame()
	if !s.swipe.armed {
		t.Error("the action disarmed above swipeDisarm: letting go would still decide")
	}
	tt.Move(x+swipeDisarm-4, y)
	tt.Frame()
	if s.swipe.armed {
		t.Error("the action stayed armed under swipeDisarm")
	}
	tt.Release(x+swipeDisarm-4, y)
	tt.HoldModifiers(0)
	settle(tt)
	s.drain()
	if queued(s, tr) {
		t.Error("a row dragged back under swipeDisarm queued its track")
	}
	// It slides no more than swipeFar.
	shiftDrag(tt, x, y, 300, 0, false)
	if s.swipe.by != swipeFar {
		t.Errorf("the row slid %v, not swipeFar", s.swipe.by)
	}
	tt.CancelPress()
	tt.HoldModifiers(0)
	settle(tt)
	s.drain()
	if queued(s, tr) {
		t.Error("a press the system took queued the track")
	}
}

// TestShiftSwipeReducedMotion springs home at once under reduced motion.
func TestShiftSwipeReducedMotion(t *testing.T) {
	s, tt := swipeAlbum(t)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tr := testTracks[3]
	x, y := rowOf(t, tt, tr.Title)
	shiftDrag(tt, x, y, 40, 0, true)
	s.drain()
	tt.Frame()
	if nx, _ := rowOf(t, tt, tr.Title); nx != x {
		t.Errorf("under reduced motion the row didn't go home at once: %v, was %v", nx, x)
	}
}

// TestShiftSwipeVertical leaves a press that begins mostly up or down to
// what it was, however far sideways it drifts after, and a swipe without
// Shift does nothing.
func TestShiftSwipeVertical(t *testing.T) {
	s, tt := swipeAlbum(t)
	tr := testTracks[3]
	x, y := rowOf(t, tt, tr.Title)
	tt.HoldModifiers(ui.Shift)
	tt.Frame()
	tt.Press(x, y)
	tt.Frame()
	for i := float32(1); i <= 8; i++ {
		tt.Move(x, y+i)
		tt.Advance(16 * time.Millisecond)
	}
	for i := float32(1); i <= 10; i++ {
		tt.Move(x+i*12, y+8)
		tt.Advance(16 * time.Millisecond)
	}
	if s.swipe.live || s.swipe.by != 0 {
		t.Errorf("a press that began down slid the row by %v", s.swipe.by)
	}
	tt.Release(x+120, y+8)
	tt.HoldModifiers(0)
	settle(tt)
	s.drain()
	if queued(s, tr) {
		t.Error("a press that began down queued the track")
	}

	// Without Shift a sideways drag of a row of a list does nothing.
	tt.Press(x, y)
	for i := float32(1); i <= 10; i++ {
		tt.Move(x+i*12, y)
		tt.Advance(16 * time.Millisecond)
	}
	tt.Release(x+120, y)
	settle(tt)
	s.drain()
	if queued(s, tr) || s.swipe.by != 0 {
		t.Error("a drag without Shift slid the row")
	}
}

// TestShiftClickSelects keeps Shift-click for selecting a range of tracks:
// a press that doesn't move is no swipe.
func TestShiftClickSelects(t *testing.T) {
	s, tt := swipeAlbum(t)
	clickRow(t, s, tt, ui.Cmd, testTracks[2].Title)
	clickRow(t, s, tt, ui.Shift, testTracks[4].Title)
	if got := picked(s); !slices.Equal(got, titles(2, 3, 4)) {
		t.Errorf("Shift-click selected %q", got)
	}
}

// swipeShell shows Up next of the test tracks, the third playing.
func swipeShell(t *testing.T) (*shell, *ui.Tester) {
	t.Helper()
	return savingShell(t)
}

// TestSwipeUpNextRemoves takes an entry out of Up next with a swipe either
// way, which its toast says, and undo puts it back after the entry it
// followed; the entry that plays never slides.
func TestSwipeUpNextRemoves(t *testing.T) {
	s, tt := swipeShell(t)
	for i, dx := range []float32{100, -100} {
		tr := testTracks[3+i]
		x, y := rowOf(t, tt, tr.Title)
		shiftDrag(tt, x, y, dx, 0, false)
		if !tt.HasText(strings.ToLower(locales.SwipeRemove())) {
			t.Errorf("the strip of a swipe to %v shows %q", dx, tt.Texts())
		}
		tt.Release(x+dx, y)
		tt.HoldModifiers(0)
		s.settle(t, func(st player.State) bool { return len(st.Queue) == len(testTracks)-1-i })
		until(t, s, tt, "the toast", func() bool { return tt.HasText(locales.PanelRemovedFromQueue(tr.Title)) })
		if slices.Contains(queueTitlesOf(s), tr.Title) {
			t.Fatalf("%s is still in the queue", tr.Title)
		}
		if i == 0 {
			// Its toast goes, and the next shows alone.
			tt.Advance(time.Minute)
			tt.Frame()
		}
	}
	// The toast of the last one, undone.
	click(t, s, tt, locales.PlayerUndo())
	s.settle(t, func(st player.State) bool { return len(st.Queue) == len(testTracks)-1 })
	got := queueTitlesOf(s)
	if i := slices.Index(got, testTracks[4].Title); i != slices.Index(got, testTracks[2].Title)+1 {
		t.Errorf("undo put %s at %d in %q, not after %s", testTracks[4].Title, i, got, testTracks[2].Title)
	}

	// The entry that plays never slides.
	x, y := rowOf(t, tt, testTracks[2].Title)
	shiftDrag(tt, x, y, 100, 0, true)
	settle(tt)
	s.drain()
	if !slices.Contains(queueTitlesOf(s), testTracks[2].Title) {
		t.Error("a swipe took the entry that plays out")
	}
}

// TestUpNextPlainDragReorders keeps the reorder drag of Up next for a plain
// drag, and turns it off with Shift held at the press, where the row slides
// instead.
func TestUpNextPlainDragReorders(t *testing.T) {
	s, tt := swipeShell(t)
	from, over := testTracks[4], testTracks[5]
	fx, fy := rowOf(t, tt, from.Title)
	ox, oy := rowOf(t, tt, over.Title)
	drag := func() {
		tt.Press(fx, fy)
		tt.Frame()
		for i := float32(1); i <= 10; i++ {
			tt.Move(fx+(ox-fx)*i/10, fy+(oy-fy)*i/10)
			tt.Advance(16 * time.Millisecond)
		}
		tt.Release(ox, oy)
		tt.HoldModifiers(0)
		settle(tt)
		s.drain()
		tt.Frame()
	}
	drag()
	got := queueTitlesOf(s)
	if i, j := slices.Index(got, from.Title), slices.Index(got, over.Title); i != j+1 && i != j-1 || i < j {
		t.Fatalf("a plain drag left the queue as %q", got)
	}
	before := queueTitlesOf(s)
	tt.HoldModifiers(ui.Shift)
	tt.Frame()
	fx, fy = rowOf(t, tt, over.Title)
	ox, oy = rowOf(t, tt, from.Title)
	drag()
	if got := queueTitlesOf(s); !slices.Equal(got, before) {
		t.Errorf("a drag with Shift reordered the queue: %q, was %q", got, before)
	}
}
