package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// dragHomeGrip drags the shelf row titled from onto onto by its leading
// grip handle on a phone, in Edit home.
func dragHomeGrip(t *testing.T, s *shell, tt *ui.Tester, from, onto string) {
	t.Helper()
	a, ok := tt.Find(from + ", YouTube Music")
	b, ok2 := tt.Find(onto + ", YouTube Music")
	if !ok || !ok2 {
		t.Fatalf("the edit doesn't list %q and %q: %q", from, onto, tt.Texts())
	}
	x := a.X + 22
	y0 := a.Y + a.H/2
	y1 := b.Y + b.H/2
	tt.FingerDown(pt(x, y0))
	for step := float32(1); step <= 8; step++ {
		tt.FingerMove(pt(x, y0+(y1-y0)*step/8))
		tt.Advance(16 * time.Millisecond)
	}
	tt.FingerUp(pt(x, y1))
	settle(tt)
	drain(s)
	tt.Frame()
}

// TestPhoneEditHomeScrollsOverCardsAndDragsByGrip scrolls Edit home by
// swiping vertically over shelf cards on a phone without reordering them,
// and still reorders shelves when dragged by their grip handle (#1244).
func TestPhoneEditHomeScrollsOverCardsAndDragsByGrip(t *testing.T) {
	wasPhone := onPhone
	onPhone = true
	t.Cleanup(func() { onPhone = wasPhone })
	s := newTestShell(t)
	tt := testerOf(t, s, 390, 844)
	s.loads["home:youtube"] = &loaded[[]media.Shelf]{done: true, value: shelves(16, 2)}
	show(s, tt, "/")
	openHomeEdit(t, s, tt, "Shelf 0", "Shelf 1", "Shelf 2")
	before := homeRowOrder(tt, "Shelf 0", "Shelf 1", "Shelf 2", "Shelf 3", "Shelf 4", "Shelf 5")

	// Swipe up from the middle of a shelf card.
	row, ok := tt.Find("Shelf 3, YouTube Music")
	if !ok {
		t.Fatalf("Shelf 3 doesn't show: %q", tt.Texts())
	}
	fingerSwipe(tt, row.X+row.W/2, row.Y+row.H/2, row.X+row.W/2, row.Y+row.H/2-260)
	drain(s)
	tt.Frame()
	if s.pageScrolled().Y() <= 100 {
		t.Fatalf("swiping the middle of a card scrolled to %v, want > 100", s.pageScrolled().Y())
	}
	if got := homeKept(t, s); len(got) != 0 {
		t.Fatalf("swiping the middle of a card reordered shelves: %v", keysOf(got))
	}

	// Swipe back down from the right side of a visible card (clear of Hide).
	beforeY := s.pageScrolled().Y()
	row, ok = tt.Find("Shelf 10, YouTube Music")
	if !ok {
		t.Fatalf("Shelf 10 doesn't show after scrolling to %v: %q", beforeY, tt.Texts())
	}
	fingerSwipe(tt, row.X+row.W*0.65, row.Y+row.H/2, row.X+row.W*0.65, row.Y+row.H/2+220)
	drain(s)
	tt.Frame()
	if s.pageScrolled().Y() >= beforeY-60 {
		t.Fatalf("swiping the right side of a card scrolled from %v to %v", beforeY, s.pageScrolled().Y())
	}
	if got := homeKept(t, s); len(got) != 0 {
		t.Fatalf("swiping the right side of a card reordered shelves: %v", keysOf(got))
	}

	// Return to the top and drag by the leading grip handle.
	s.pageScrolled().ScrollTo(0, 0)
	tt.Frame()
	tt.Advance(time.Second)
	dragHomeGrip(t, s, tt, "Shelf 2", "Shelf 0")
	want := []string{"Shelf 2", "Shelf 0", "Shelf 1"}
	if got := homeRowOrder(tt, "Shelf 0", "Shelf 1", "Shelf 2"); !slices.Equal(got, want) {
		t.Errorf("grip drag gave %q (before %q), want %q", got, before[:3], want)
	}
	if got := keysOf(homeKept(t, s)); len(got) < 3 || !slices.Equal(got[:3], []string{"youtube:title:Shelf 2", "youtube:title:Shelf 0", "youtube:title:Shelf 1"}) {
		t.Errorf("settings.json keeps %q after grip drag", got)
	}
}

// TestPhoneGripScrollsThePage holds a grip near the foot of Edit home: the page
// scrolls under the finger, the row stays with it, and it goes to a place that
// didn't show as the drag began. A drag the system takes away moves nothing.
func TestPhoneGripScrollsThePage(t *testing.T) {
	wasPhone := onPhone
	onPhone = true
	t.Cleanup(func() { onPhone = wasPhone })
	s := newTestShell(t)
	tt := testerOf(t, s, 390, 844)
	s.loads["home:youtube"] = &loaded[[]media.Shelf]{done: true, value: shelves(16, 2)}
	show(s, tt, "/")
	openHomeEdit(t, s, tt, "Shelf 0", "Shelf 1", "Shelf 2")
	const name = "Shelf 0, YouTube Music"
	row, _ := tt.Find(name)
	x, y, foot := row.X+22, row.Y+row.H/2, 844-ui.Untrack(s.footRoom)-8
	drag := func() {
		tt.FingerDown(pt(x, y))
		for step := float32(1); step <= 8; step++ {
			tt.FingerMove(pt(x, y+(foot-y)*step/8))
			tt.Advance(16 * time.Millisecond)
		}
		for range 60 {
			tt.Advance(16 * time.Millisecond)
		}
	}
	drag()
	scrolled := s.pageScrolled().Y()
	if scrolled < 100 {
		t.Fatalf("held near the foot of the page, it scrolled to %v", scrolled)
	}
	if at, ok := tt.Find(name); !ok || foot < at.Y || foot > at.Y+at.H {
		t.Errorf("the finger is at %v, and the row it drags at %v", foot, at)
	}
	over := s.gripped().Peek().onto
	if over == "" {
		t.Fatal("the row is over none")
	}
	tt.FingerUp(pt(x, foot))
	settle(tt)
	drain(s)
	tt.Frame()
	if s.gripped().Peek() != (gripDrag{}) {
		t.Errorf("let go of, %+v is dragged", s.gripped().Peek())
	}
	got := keysOf(homeKept(t, s))
	at := slices.Index(got, "youtube:title:Shelf 0")
	if at < 1 || got[at-1] != over {
		t.Fatalf("dragged onto %q, settings.json keeps %q", over, got)
	}
	s.pageScrolled().ScrollTo(0, 0)
	settle(tt)
	row, _ = tt.Find("Shelf 1, YouTube Music")
	y = row.Y + row.H/2
	drag()
	scrolled = s.pageScrolled().Y()
	tt.FingerCancel()
	settle(tt)
	drain(s)
	tt.Frame()
	if now := keysOf(homeKept(t, s)); !slices.Equal(now, got) || s.gripped().Peek() != (gripDrag{}) {
		t.Errorf("a drag taken away keeps %q, and drags %+v", now, s.gripped().Peek())
	}
	if at := s.pageScrolled().Y(); at != scrolled {
		t.Errorf("a drag taken away scrolls the page from %v to %v", scrolled, at)
	}
}

// TestPhoneGripPageMadeAgain has the page made again, as when a shelf loads,
// while a grip is dragged and the page scrolled under it: another row's grip lies
// where the finger went down then, and the finger goes on with the row it took.
func TestPhoneGripPageMadeAgain(t *testing.T) {
	wasPhone := onPhone
	onPhone = true
	t.Cleanup(func() { onPhone = wasPhone })
	s := newTestShell(t)
	tt := testerOf(t, s, 390, 844)
	s.loads["home:youtube"] = &loaded[[]media.Shelf]{done: true, value: shelves(16, 2)}
	show(s, tt, "/")
	openHomeEdit(t, s, tt, "Shelf 0", "Shelf 1", "Shelf 2")
	const name = "Shelf 0, YouTube Music"
	row, _ := tt.Find(name)
	x, y, foot := row.X+22, row.Y+row.H/2, 844-ui.Untrack(s.footRoom)-8
	tt.FingerDown(pt(x, y))
	for step := float32(1); step <= 8; step++ {
		tt.FingerMove(pt(x, y+(foot-y)*step/8))
		tt.Advance(16 * time.Millisecond)
	}
	for range 40 {
		tt.Advance(16 * time.Millisecond)
	}
	if at := s.pageScrolled().Y(); at < 100 {
		t.Fatalf("held near the foot of the page, it scrolled to %v", at)
	}
	s.touch()
	tt.Frame()
	tt.Advance(16 * time.Millisecond)
	var up float32
	for i := range 6 {
		up = foot - float32(i+1)*20
		tt.FingerMove(pt(x, up))
		tt.Advance(16 * time.Millisecond)
	}
	if d := s.gripped().Peek(); d.key != "youtube:title:Shelf 0" || d.onto == "" {
		t.Fatalf("the page made again, the finger drags %+v", d)
	}
	if at, ok := tt.Find(name); !ok || up < at.Y || up > at.Y+at.H {
		t.Errorf("the finger is at %v, and the row it drags at %v", up, at)
	}
	over := s.gripped().Peek().onto
	tt.FingerUp(pt(x, up))
	settle(tt)
	drain(s)
	tt.Frame()
	got := keysOf(homeKept(t, s))
	at := slices.Index(got, "youtube:title:Shelf 0")
	if at < 1 || got[at-1] != over {
		t.Fatalf("dragged onto %q, settings.json keeps %q", over, got)
	}
	// The rest keeps its order.
	rest := slices.Delete(slices.Clone(got), at, at+1)
	rest = slices.DeleteFunc(rest, func(key string) bool { return !strings.HasPrefix(key, "youtube:title:Shelf ") })
	for i, key := range rest {
		if want := fmt.Sprintf("youtube:title:Shelf %d", i+1); key != want {
			t.Fatalf("settings.json keeps %q: %s is at %d, not %s", got, key, i, want)
		}
	}
}

// TestPhoneEditHomeHeaderSpacingAndPin adds top spacing under the system
// header in Edit home and pins the action buttons while scrolling (#1244).
func TestPhoneEditHomeHeaderSpacingAndPin(t *testing.T) {
	wasPhone, wasBar := onPhone, systemBarNames
	onPhone = true
	systemBarNames = func(*shell) bool { return true }
	t.Cleanup(func() { onPhone, systemBarNames = wasPhone, wasBar })
	s := newTestShell(t)
	tt := testerOf(t, s, 390, 844)
	s.loads["home:youtube"] = &loaded[[]media.Shelf]{done: true, value: shelves(16, 2)}
	show(s, tt, "/")
	openHomeEdit(t, s, tt, "Shelf 0", "Shelf 1", "Shelf 2")

	done, ok := tt.Find(locales.HomeEditDone())
	if !ok {
		t.Fatalf("no Done button: %q", tt.Texts())
	}
	if done.Y < 16 {
		t.Errorf("at top of Edit home under system bar, Done starts at y=%v, want >= 16", done.Y)
	}

	row, ok := tt.Find("Shelf 3, YouTube Music")
	if !ok {
		t.Fatalf("Shelf 3 doesn't show: %q", tt.Texts())
	}
	fingerSwipe(tt, row.X+row.W/2, row.Y+row.H/2, row.X+row.W/2, row.Y+row.H/2-300)
	drain(s)
	tt.Frame()
	if s.pageScrolled().Y() <= 150 {
		t.Fatalf("scrolled to %v, want > 150", s.pageScrolled().Y())
	}
	// A tap while the page still glides only stops it.
	for y := float32(-1); y != s.pageScrolled().Y(); tt.Advance(100 * time.Millisecond) {
		y = s.pageScrolled().Y()
	}
	pinned, ok := tt.Find(locales.HomeEditDone())
	if !ok || pinned.Y < pinPad-1 || pinned.Y > pinPad+1 {
		t.Errorf("scrolled, Done is at %v (ok=%v), want y near %d", pinned, ok, pinPad)
	}
	tapOn(t, s, tt, locales.HomeEditDone())
	if s.homeEditing().Peek() {
		t.Error("tapping pinned Done left Edit home open")
	}
	if s.pageScrolled().Y() != 0 {
		t.Errorf("exiting Edit home left scroll.Y=%v, want 0", s.pageScrolled().Y())
	}
}

// TestPhoneEditTabsScrollsAndPins verifies the same spacing, pinned action
// bar, card-body non-drag and grip-handle drag on Library Edit tabs (#1244).
func TestPhoneEditTabsScrollsAndPins(t *testing.T) {
	wasPhone, wasBar := onPhone, systemBarNames
	onPhone = true
	systemBarNames = func(*shell) bool { return true }
	t.Cleanup(func() { onPhone, systemBarNames = wasPhone, wasBar })
	s := libraryShell(t)
	tt := testerOf(t, s, 390, 520)
	s.toTab("/library")
	drain(s)
	tt.Frame()
	settle(tt)
	openEditTabs(t, s, tt)

	done, ok := tt.Find(locales.HomeEditDone())
	if !ok {
		t.Fatalf("no Done button: %q", tt.Texts())
	}
	if done.Y < 16 {
		t.Errorf("at top of Edit tabs under system bar, Done starts at y=%v, want >= 16", done.Y)
	}

	// Touch-dragging the middle of a tab card must not reorder it.
	a, ok := tt.Find("Mixes")
	b, ok2 := tt.Find("Liked")
	if !ok || !ok2 {
		t.Fatalf("Edit tabs missing Mixes or Liked: %q", tt.Texts())
	}
	tt.FingerDown(pt(a.X+a.W/2, a.Y+a.H/2))
	for step := float32(1); step <= 8; step++ {
		tt.FingerMove(pt(a.X+a.W/2, a.Y+a.H/2+(b.Y-a.Y)*step/8))
		tt.Advance(16 * time.Millisecond)
	}
	tt.FingerUp(pt(a.X+a.W/2, b.Y+b.H/2))
	settle(tt)
	drain(s)
	tt.Frame()
	if got := tabsKept(s); len(got) != 0 {
		t.Fatalf("touch-dragging the middle of Mixes reordered tabs: %v", got)
	}

	// Return to the top, then drag from the leading grip handle to reorder.
	s.pageScrolled().ScrollTo(0, 0)
	tt.Frame()
	tt.Advance(time.Second)
	a, _ = tt.Find("Mixes")
	b, _ = tt.Find("Liked")
	x := a.X + 22
	tt.FingerDown(pt(x, a.Y+a.H/2))
	for step := float32(1); step <= 8; step++ {
		tt.FingerMove(pt(x, a.Y+a.H/2+(b.Y-a.Y)*step/8))
		tt.Advance(16 * time.Millisecond)
	}
	tt.FingerUp(pt(x, b.Y+b.H/2))
	settle(tt)
	drain(s)
	tt.Frame()
	if got := tabsKept(s); len(got) < 2 || !slices.Equal(got[:2], []string{"mixes", "liked"}) {
		t.Errorf("grip drag kept %q, want mixes then liked first", got)
	}

	// Scroll down over a tab card so the action bar pins, then tap Done.
	row, ok := tt.Find("Artists")
	if !ok {
		t.Fatalf("Artists doesn't show: %q", tt.Texts())
	}
	fingerSwipe(tt, row.X+row.W/2, row.Y+row.H/2, row.X+row.W/2, row.Y+row.H/2-260)
	drain(s)
	tt.Frame()
	if s.pageScrolled().Y() <= 40 {
		t.Fatalf("swiping Artists scrolled to %v, want > 40", s.pageScrolled().Y())
	}
	pinned, ok := tt.Find(locales.HomeEditDone())
	if !ok || pinned.Y < pinPad-1 || pinned.Y > pinPad+1 {
		t.Errorf("scrolled, Done is at %v (ok=%v), want y near %d", pinned, ok, pinPad)
	}
	tapOn(t, s, tt, locales.HomeEditDone())
	if s.tabsEditing().Peek() {
		t.Error("tapping pinned Done left Edit tabs open")
	}
	if s.pageScrolled().Y() != 0 {
		t.Errorf("exiting Edit tabs left scroll.Y=%v, want 0", s.pageScrolled().Y())
	}
}

// TestPhoneEditRowAlignmentAndEnterScroll checks that fixed rows align with
// draggable rows in Edit home on phones and in Settings > Appearance on
// tablets, and that entering Edit home while slightly scrolled resets to
// the top without clipping the action bar (#1244).
func TestPhoneEditRowAlignmentAndEnterScroll(t *testing.T) {
	wasPhone, wasBar := onPhone, systemBarNames
	onPhone = true
	systemBarNames = func(*shell) bool { return true }
	t.Cleanup(func() { onPhone, systemBarNames = wasPhone, wasBar })

	// Edit home: entering from a small scroll offset resets to 0, and the
	// fixed top-tiles row title aligns with a draggable shelf row title.
	s := newTestShell(t)
	tt := testerOf(t, s, 390, 844)
	s.loads["home:youtube"] = &loaded[[]media.Shelf]{done: true, value: shelves(16, 2)}
	show(s, tt, "/")
	s.pageScrolled().ScrollTo(0, 30)
	tt.Frame()
	openHomeEdit(t, s, tt, "Shelf 0", "Shelf 1")
	if got := s.pageScrolled().Y(); got != 0 {
		t.Errorf("entering Edit home kept scroll.Y=%v, want 0", got)
	}
	if done, ok := tt.Find(locales.HomeEditDone()); !ok || done.Y < 16 {
		t.Errorf("entering Edit home from scroll=30 placed Done at %v (ok=%v), want y >= 16", done, ok)
	}
	fixedTitle, ok := tt.Find(locales.HomeEditTopTiles())
	dragTitle, ok2 := tt.Find("Shelf 0")
	if !ok || !ok2 {
		t.Fatalf("missing row titles: fixed=%v drag=%v texts=%q", ok, ok2, tt.Texts())
	}
	if fixedTitle.X != dragTitle.X {
		t.Errorf("Edit home title X mismatch: fixed=%v draggable=%v", fixedTitle.X, dragTitle.X)
	}

	// Settings > Appearance on a tablet (onPhone=true, width>=600): fixed
	// rows (arrangeFixedRow) must align with draggable rows (arrangeRow).
	s2, tt2 := arrangedShell(t, settings.LayoutTiles, 1024, nil)
	tt2.Resize(1024, 768)
	openArrangeEditor(t, s2, tt2)
	fixedBarTitle, ok := tt2.Find(locales.PlayerLike())
	dragBarTitle, ok2 := tt2.Find(locales.EpisodeLyrics())
	if !ok || !ok2 {
		t.Fatalf("missing player bar row titles: fixed=%v drag=%v texts=%q", ok, ok2, tt2.Texts())
	}
	if fixedBarTitle.X != dragBarTitle.X {
		t.Errorf("tablet Settings > Appearance title X mismatch: fixed=%v draggable=%v", fixedBarTitle.X, dragBarTitle.X)
	}
}
