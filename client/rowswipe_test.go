package main

import (
	"image"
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
	tt.Press(pt(x, y), ui.Shift)
	tt.Frame()
	for i := float32(1); i <= 10; i++ {
		tt.MoveTo(pt(x+dx*i/10, y+dy*i/10))
		tt.Advance(16 * time.Millisecond)
	}
	if release {
		tt.Release(pt(x+dx, y+dy))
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
	tt.Release(pt(x+100, y))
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
	tt.Release(pt(x-100, y))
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
	drain(s)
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
	tt.MoveTo(pt(x+swipeDisarm+4, y))
	tt.Frame()
	if !s.swipe.armed {
		t.Error("the action disarmed above swipeDisarm: letting go would still decide")
	}
	tt.MoveTo(pt(x+swipeDisarm-4, y))
	tt.Frame()
	if s.swipe.armed {
		t.Error("the action stayed armed under swipeDisarm")
	}
	tt.Release(pt(x+swipeDisarm-4, y))
	tt.HoldModifiers(0)
	settle(tt)
	drain(s)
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
	drain(s)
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
	drain(s)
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
	tt.Press(pt(x, y), ui.Shift)
	tt.Frame()
	for i := float32(1); i <= 8; i++ {
		tt.MoveTo(pt(x, y+i))
		tt.Advance(16 * time.Millisecond)
	}
	for i := float32(1); i <= 10; i++ {
		tt.MoveTo(pt(x+i*12, y+8))
		tt.Advance(16 * time.Millisecond)
	}
	if s.swipe.live || s.swipe.by != 0 {
		t.Errorf("a press that began down slid the row by %v", s.swipe.by)
	}
	tt.Release(pt(x+120, y+8))
	tt.HoldModifiers(0)
	settle(tt)
	drain(s)
	if queued(s, tr) {
		t.Error("a press that began down queued the track")
	}

	// Without Shift a sideways drag of a row of a list does nothing.
	tt.Press(pt(x, y), 0)
	for i := float32(1); i <= 10; i++ {
		tt.MoveTo(pt(x+i*12, y))
		tt.Advance(16 * time.Millisecond)
	}
	tt.Release(pt(x+120, y))
	settle(tt)
	drain(s)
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
		tt.Release(pt(x+dx, y))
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
	drain(s)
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
		tt.Press(pt(fx, fy), 0)
		tt.Frame()
		for i := float32(1); i <= 10; i++ {
			tt.MoveTo(pt(fx+(ox-fx)*i/10, fy+(oy-fy)*i/10))
			tt.Advance(16 * time.Millisecond)
		}
		tt.Release(pt(ox, oy))
		tt.HoldModifiers(0)
		settle(tt)
		drain(s)
		tt.Frame()
	}
	drag()
	// The player moves the entry on its own goroutine, a moment after the
	// drop.
	moved := func() bool {
		got := queueTitlesOf(s)
		i, j := slices.Index(got, from.Title), slices.Index(got, over.Title)
		return j >= 0 && i == j+1
	}
	for deadline := time.Now().Add(5 * time.Second); !moved(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("a plain drag left the queue as %q", queueTitlesOf(s))
		}
	}
	before := queueTitlesOf(s)
	tt.HoldModifiers(ui.Shift)
	tt.Frame()
	fx, fy = rowOf(t, tt, over.Title)
	ox, oy = rowOf(t, tt, from.Title)
	drag()
	// The player takes what it's asked in order: once the repeat asked for
	// after the drag changed, a move the drag asked for would have too.
	was := s.p.State().Repeat
	s.p.CycleRepeat()
	s.settle(t, func(st player.State) bool { return st.Repeat != was })
	if got := queueTitlesOf(s); !slices.Equal(got, before) {
		t.Errorf("a drag with Shift reordered the queue: %q, was %q", got, before)
	}
}

// TestUpNextDraggedRowHidesWhatItPasses drags an entry of Up next over
// the next one, and holds it there: the copy that follows the pointer is
// opaque, so the title under it doesn't show through its own (#1255).
func TestUpNextDraggedRowHidesWhatItPasses(t *testing.T) {
	_, tt := swipeShell(t)
	// A short title, up over a long one: the long one's end has no ink of
	// the short one's to hide behind. The test plays the third, which
	// doesn't move.
	from, over := testTracks[4], testTracks[3]
	fx, fy := rowOf(t, tt, from.Title)
	_, oy := rowOf(t, tt, over.Title)
	under, ok := tt.Find(over.Title)
	if !ok {
		t.Fatalf("no %q", over.Title)
	}
	// A copy: the tester draws the next frames in the same pixels.
	img := tt.Image()
	rest := &image.RGBA{Pix: slices.Clone(img.Pix), Stride: img.Stride, Rect: img.Rect}
	tt.Press(pt(fx, fy), 0)
	tt.Frame()
	for i := float32(1); i <= 10; i++ {
		tt.MoveTo(pt(fx, fy+(oy-fy)*i/10))
		tt.Advance(16 * time.Millisecond)
	}
	tt.Frame()
	held := tt.Image()
	defer tt.Release(pt(fx, oy))
	// The copy lies on the entry under it, as the pointer moved. Where the
	// title under it has ink and the dragged row has none, a few pixels
	// around too, as the copy may lie a fraction of a pixel off, the title
	// under it shows faded through the copy, never at its own strength.
	b := image.Rect(int(under.X), int(under.Y), int(under.X+under.W), int(under.Y+under.H))
	dy := int(fy - oy)
	inked := func(m *image.RGBA, x, y int) bool { c := m.RGBAAt(x, y); return max(c.R, c.G, c.B) > 150 }
	near := func(x, y int) bool {
		for j := -2; j <= 2; j++ {
			for i := -2; i <= 2; i++ {
				if c := rest.RGBAAt(x+i, y+dy+j); max(c.R, c.G, c.B) > 60 {
					return true
				}
			}
		}
		return false
	}
	ink, shown := 0, 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if !inked(rest, x, y) || near(x, y) {
				continue
			}
			ink++
			if c := held.RGBAAt(x, y); max(c.R, c.G, c.B) > 128 {
				shown++
			}
		}
	}
	if ink < 20 {
		t.Fatalf("%q has %d pixels of ink apart from %q's: not enough to tell", over.Title, ink, from.Title)
	}
	if shown > 0 {
		t.Errorf("%d of %d pixels of %q show through the dragged row at full strength", shown, ink, over.Title)
	}
}

// TestDragTakesTheHoverAlong drags an entry of Up next over another: the
// button that an entry shows under the pointer goes from the one dragged to
// the one under it, and from there to none as the pointer leaves the list. Held
// still, the drag asks for no frames.
func TestDragTakesTheHoverAlong(t *testing.T) {
	_, tt := swipeShell(t)
	from, over := testTracks[4], testTracks[3]
	fx, fy := rowOf(t, tt, from.Title)
	ox, oy := rowOf(t, tt, over.Title)
	lit := func() (titles []string) {
		for _, tr := range testTracks {
			if _, ok := tt.Find(locales.PanelRemoveTrack(tr.Title)); ok {
				titles = append(titles, tr.Title)
			}
		}
		return titles
	}
	to := func(x0, y0, x1, y1 float32) {
		for i := float32(1); i <= 10; i++ {
			tt.MoveTo(pt(x0+(x1-x0)*i/10, y0+(y1-y0)*i/10))
			tt.Advance(16 * time.Millisecond)
		}
		settle(tt)
	}
	tt.MoveTo(pt(fx, fy))
	settle(tt)
	if got := lit(); !slices.Equal(got, []string{from.Title}) {
		t.Fatalf("under the pointer, %q shows its button, and %q do", from.Title, got)
	}
	tt.Press(pt(fx, fy), 0)
	tt.Frame()
	to(fx, fy, ox, oy)
	if got := lit(); !slices.Equal(got, []string{over.Title}) {
		t.Errorf("dragged over %q, %q show their button", over.Title, got)
	}
	if tt.FrameRequested() {
		t.Error("held still, the drag asks for frames")
	}
	to(ox, oy, 300, oy)
	if got := lit(); len(got) != 0 {
		t.Errorf("dragged out of the list, %q show their button", got)
	}
	tt.Release(pt(300, oy))
}

// padSwipe scrolls the touchpad over x, y by each of dxs, dy, a frame
// apart.
func padSwipe(tt *ui.Tester, x, y float32, steps ...[2]float32) {
	// The pointer rests on the row before the fingers scroll.
	tt.MoveTo(pt(x, y))
	tt.Frame()
	for _, d := range steps {
		tt.Scroll(pt(x, y), d[0], d[1])
		tt.Advance(16 * time.Millisecond)
	}
}

// TestTouchpadSwipe slides a row by two fingers scrolling sideways over
// it: the view moving right slides the row left, which adds the track.
// The gesture ends a quarter of a second after the last scrolling, or as
// the fingers leave.
func TestTouchpadSwipe(t *testing.T) {
	s, tt := swipeAlbum(t)
	tr := testTracks[3]
	x, y := rowOf(t, tt, tr.Title)
	padSwipe(tt, x, y, [2]float32{-20, 0}, [2]float32{-20, 0}, [2]float32{-20, 0}, [2]float32{-20, 0}, [2]float32{-10, 0})
	if !tt.HasText(strings.ToLower(locales.PanelPlayNext())) {
		t.Fatalf("no strip of a swipe to the right: %q", tt.Texts())
	}
	if queued(s, tr) {
		t.Fatal("the track queued before the gesture ended")
	}
	// The fingers leave.
	tt.Scroll(pt(x, y), 0, 0)
	s.settle(t, func(st player.State) bool { return len(st.Queue) == 2 })
	if got := s.p.State().Queue[1].Track.ID; got != tr.ID {
		t.Errorf("the track next is %s", got)
	}

	// Another gesture to the left ends by resting.
	tt.Advance(time.Second)
	add := testTracks[4]
	x, y = rowOf(t, tt, add.Title)
	padSwipe(tt, x, y, [2]float32{30, 0}, [2]float32{30, 0}, [2]float32{30, 0})
	tt.Advance(swipeRest + 20*time.Millisecond)
	drain(s)
	tt.Frame()
	s.settle(t, func(st player.State) bool { return len(st.Queue) == 3 })
	if got := s.p.State().Queue[2].Track.ID; got != add.ID {
		t.Errorf("the track added is %s", got)
	}
}

// TestTouchpadNeverStartsFrom ignores a mouse wheel, a scroll with a
// modifier held, momentum and a gesture that starts mostly up or down,
// which stays a scroll though it drifts sideways after.
func TestTouchpadNeverStartsFrom(t *testing.T) {
	s, tt := swipeAlbum(t)
	tr := testTracks[3]
	x, y := rowOf(t, tt, tr.Title)
	done := func(what string) {
		t.Helper()
		tt.Advance(time.Second)
		drain(s)
		tt.Frame()
		if s.swipe.live || queued(s, tr) {
			t.Errorf("%s slid the row", what)
		}
		tt.Advance(time.Second)
	}
	for range 6 {
		tt.Wheel(pt(x, y), 100, 0, false, 0)
		tt.Advance(16 * time.Millisecond)
	}
	done("a mouse wheel")
	tt.HoldModifiers(ui.Ctrl)
	padSwipe(tt, x, y, [2]float32{40, 0}, [2]float32{40, 0}, [2]float32{40, 0})
	tt.HoldModifiers(0)
	done("a scroll with a modifier")
	// Begins mostly down, then drifts far sideways.
	padSwipe(tt, x, y, [2]float32{2, 30}, [2]float32{4, 30}, [2]float32{40, 2}, [2]float32{40, 2}, [2]float32{40, 2}, [2]float32{40, 2})
	done("a vertical scroll that drifted sideways")
}

// pad unit tests: the gesture's state, without a window.

func padEvent(dx, dy float32) ui.ScrollEvent {
	return ui.ScrollEvent{DX: dx, DY: dy, Precise: true}
}

// TestRowSwipePadStates tells a gesture's ends, as pull to refresh's do:
// what follows the end, a fling's plain scrolling among it, slides nothing
// until a rest.
func TestRowSwipePadStates(t *testing.T) {
	ran := 0
	acts := swipeActs{right: swipeAct{run: func() { ran++ }}, left: swipeAct{run: func() { ran += 10 }}}
	var w rowSwipe
	at := time.Unix(100, 0)
	step := func(dx, dy float32) bool {
		at = at.Add(16 * time.Millisecond)
		return w.scroll("k", padEvent(dx, dy), at, acts, false)
	}
	for range 6 {
		step(-20, 0)
	}
	if !w.padding || w.by != 120 {
		t.Fatalf("the gesture slid the row by %v", w.by)
	}
	// The fingers left, which macOS and Linux tell.
	if !w.scroll("k", padEvent(0, 0), at, acts, false) || ran != 1 {
		t.Fatalf("the end ran %d", ran)
	}
	// A fling after it, as plain scrolling, slides nothing.
	for range 6 {
		if step(-20, 0) {
			t.Fatal("a fling after the end slid the row")
		}
	}
	// A rest, then a new gesture.
	at = at.Add(swipeRest)
	for range 6 {
		step(30, 0)
	}
	if w.by != -swipeFar || w.rest("k", at.Add(swipeRest)) != 0 || ran != 11 {
		t.Errorf("rest: by %v, ran %d", w.by, ran)
	}

	// Momentum ends one that slides, without being a start.
	w = rowSwipe{}
	at = at.Add(time.Second)
	for range 6 {
		step(-20, 0)
	}
	at = at.Add(16 * time.Millisecond)
	ev := padEvent(-20, 0)
	ev.Momentum = true
	if !w.scroll("k", ev, at, acts, false) || ran != 12 {
		t.Errorf("momentum ended it with %d", ran)
	}
	// Nothing inside the row scrolls sideways.
	w = rowSwipe{}
	at = at.Add(time.Second)
	for range 6 {
		if w.scroll("k", padEvent(-20, 0), at, acts, true) {
			t.Fatal("scrolling over what scrolls sideways slid the row")
		}
		at = at.Add(16 * time.Millisecond)
	}
}
