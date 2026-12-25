package main

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
)

// TestSheetCloses closes a sheet by a throw down, or once a quarter of it
// is gone, and by no throw up or short move.
func TestSheetCloses(t *testing.T) {
	for _, c := range []struct {
		pos, velocity, h float32
		want             bool
	}{
		{0, 0, 800, false}, {10, 2000, 800, false}, {60, 300, 800, false},
		{60, 1000, 800, true}, {199, 0, 800, false}, {201, 0, 800, true},
		{500, -1000, 800, false}, {-60, -1000, 800, false},
	} {
		if got := sheetCloses(c.pos, c.velocity, c.h); got != c.want {
			t.Errorf("let go %v down a sheet of %v at %v a second: closes %v", c.pos, c.h, c.velocity, got)
		}
	}
}

// TestPhoneSheetSwipesAway closes the now playing sheet by a thumb's swipe
// down, 160 DIPs at 1,250 a second, from its chips, its cover, its title
// and each of its other pages at their top, on a tall phone and on a short
// one, whose page scrolls (#1230). A nudge, and a swipe back up, leave it.
func TestPhoneSheetSwipesAway(t *testing.T) {
	const fast, slow = 20, 5 // a frame of 16 ms: 1,250 and 312 a second
	open := func(h int) (*shell, *ui.Tester) {
		s := newTestShellWith(t, nil, func(a *app.App) player.Services { return testPlayer{a: a} },
			player.Saved{Tracks: []media.Track{testTracks[0], testTracks[1], testTracks[2]}})
		tt := testerOf(t, s, 390, h)
		tt.SetInsets(24, 0, 34, 0)
		show(s, tt, "/")
		s.openNowSheet()
		drain(s)
		settle(tt)
		return s, tt
	}
	drag := func(s *shell, tt *ui.Tester, y, by, step float32) {
		tt.FingerDown(pt(195, y))
		for i := float32(1); i <= abs32(by)/step; i++ {
			tt.FingerMove(pt(195, y+by*i*step/abs32(by)))
		}
		tt.FingerUp(pt(195, y+by))
		drain(s)
		settle(tt)
	}
	for _, h := range []int{844, 560} {
		for _, from := range []struct {
			name string
			page int
			y    float32
		}{
			{"chips", sheetPlaying, 60}, {"cover", sheetPlaying, 220}, {"title", sheetPlaying, 0},
			{"lyrics", sheetLyrics, 300}, {"queue", sheetQueue, 300}, {"comments", sheetComments, 300},
		} {
			s, tt := open(h)
			s.phone.pageSig().Set(from.page)
			drain(s)
			settle(tt)
			if from.name == "title" {
				r, ok := tt.Find(testTracks[0].Title)
				if !ok || r.Y < 300 || r.Y+r.H/2+160 > float32(h) {
					t.Fatalf("%d high: the title is at %v, %v", h, r, ok)
				}
				from.y = r.Y + r.H/2
			}
			at := func() float32 {
				a, _ := tt.AccessByRole(ui.RoleDialog, "")
				return a.Bounds.Y
			}
			rest := at()
			drag(s, tt, from.y, 40, slow)
			drag(s, tt, min(from.y+200, float32(h)-40), -160, fast)
			if !s.phone.sheetSig().Peek() || at() != rest {
				t.Errorf("%d high: a nudge, or a swipe up, from the %s closed the sheet or moved it: open %v, at %v, not %v", h, from.name, s.phone.sheetSig().Peek(), at(), rest)
				continue
			}
			s, tt = open(h)
			s.phone.pageSig().Set(from.page)
			drain(s)
			settle(tt)
			drag(s, tt, from.y, 160, fast)
			if s.phone.sheetSig().Peek() {
				t.Errorf("%d high: a swipe down from the %s leaves the sheet open", h, from.name)
			}
		}
	}
}

// fingerAlong is a finger that comes down at the first of points, is at the
// next each frame of 16 ms, and lifts at the last.
func fingerAlong(tt *ui.Tester, points ...ui.Point) {
	tt.FingerDown(points[0])
	for _, p := range points[1:] {
		tt.FingerMove(p)
	}
	tt.FingerUp(points[len(points)-1])
}

// TestPhoneSheetKeepsOther leaves the now playing sheet open for the swipes
// that mean something else: across its pages, with a list at its top under
// the finger; slowly aslant on the cover, whose finger the pages give the
// sheet on its way; and down a list or lyrics scrolled down, which scroll.
func TestPhoneSheetKeepsOther(t *testing.T) {
	line := func(x, y, dx, dy float32, n int) (points []ui.Point) {
		for i := range n + 1 {
			f := float32(i) / float32(n)
			points = append(points, pt(x+f*dx, y+f*dy))
		}
		return points
	}
	open := func(what string, s *shell, tt *ui.Tester) {
		t.Helper()
		drain(s)
		settle(tt)
		if !s.phone.sheetSig().Peek() {
			t.Errorf("%s closes the sheet", what)
		}
	}
	for _, by := range [][2]float32{{140, 70}, {-120, 80}} {
		s, tt := longQueueSheet(t)
		fingerAlong(tt, line(200, 400, by[0], by[1], 7)...)
		open("a swipe across Up next", s, tt)
	}
	s, tt := sheetShell(t)
	points := line(195, 250, 40, 38, 20)
	fingerAlong(tt, append(points, pt(235, 290.8))...)
	open("a slow drag aslant on the cover", s, tt)

	s, tt = longQueueSheet(t)
	flick(tt, 195, 600, 195, 300)
	settle(tt)
	was, _ := tt.Find("Song 12")
	fingerAlong(tt, line(195, 350, 0, 100, 5)...)
	open("a swipe down a list scrolled down", s, tt)
	if now, ok := tt.Find("Song 12"); !ok || now.Y <= was.Y {
		t.Errorf("a swipe down Up next scrolled down doesn't scroll it: from %v to %v", was, now)
	}
	s, tt, _ = sheetLyricsAt(t, 60)
	fingerAlong(tt, line(195, 350, 0, 100, 5)...)
	open("a swipe down lyrics scrolled down", s, tt)
}

// TestPhoneSheetSecondSwipe has a second finger come down on the sheet as
// it goes, and stay past it: opened again, the sheet rests where it did.
func TestPhoneSheetSecondSwipe(t *testing.T) {
	s, tt := sheetShell(t)
	at := func() float32 {
		a, _ := tt.AccessByRole(ui.RoleDialog, "")
		return a.Bounds.Y
	}
	rest := at()
	down := func(y, step float32, n int) {
		points := []ui.Point{pt(195, y)}
		for i := range n {
			points = append(points, pt(195, y+step*float32(i+1)))
		}
		fingerAlong(tt, points...)
	}
	down(250, 20, 8)
	for range 5 {
		tt.Frame()
	}
	down(600, 8, 30)
	drain(s)
	settle(tt)
	if s.phone.sheetSig().Peek() {
		t.Fatal("the sheet stays")
	}
	s.openNowSheet()
	drain(s)
	settle(tt)
	if got := at(); got != rest {
		t.Errorf("opened again, the sheet is at %v, not at %v", got, rest)
	}
}

// TestPhoneSheetTouchTakenAway leaves the sheet as it was, on its page, once
// the system takes the finger away, as a second one lands or for its own
// back gesture: on the cover's right half, which turned the page, and on its
// way down, where the sheet jumped to the window's top.
func TestPhoneSheetTouchTakenAway(t *testing.T) {
	s, tt := sheetShell(t)
	settle(tt)
	at := func() float32 {
		a, _ := tt.AccessByRole(ui.RoleDialog, "")
		return a.Bounds.Y
	}
	rest := at()
	for _, down := range []float32{0, 300} {
		tt.FingerDown(pt(250, 250))
		for y := float32(20); y <= down; y += 20 {
			tt.FingerMove(pt(250, 250+y))
		}
		tt.FingerCancel()
		for range 40 {
			if y := at(); y < rest-2 {
				t.Fatalf("%v down, then taken away: the sheet is at %v, over its rest at %v", down, y, rest)
			}
			tt.Frame()
		}
		settle(tt)
		if page, y := s.phone.pages.Peek(), at(); page != sheetPlaying || y != rest || !s.phone.sheetSig().Peek() {
			t.Errorf("%v down, then taken away: page %d, the sheet at %v, not %v, open %v", down, page, y, rest, s.phone.sheetSig().Peek())
		}
	}
}

// TestPageDragTakesTheEventsTime tells how fast a finger goes by when it was
// at each place, as the events tell, not by when they come: Android hands
// over what it queued at once.
func TestPageDragTakesTheEventsTime(t *testing.T) {
	var got float32
	tt := ui.NewTester(func() {
		d := &pageDrag{c: ui.Current(), down: true, at: ui.NewSignal[float32](0), dragging: ui.NewSignal(false)}
		d.bounds = func() (float32, float32) { return 0, 800 }
		d.release = func(_, velocity float32) { got = velocity }
		ui.Box().OnClick(func() {
			// 100 DIPs a second, 240 times a second, in no time.
			ev := ui.PointerEvent{Kind: ui.PointerPress, Time: 5000}
			d.pointer(ev)
			for range 60 {
				ev.Kind, ev.Time, ev.Window.Y = ui.PointerMove, ev.Time+1000.0/240, ev.Window.Y+100.0/240
				d.pointer(ev)
			}
			// Android tells the lift at the next scan, where the finger was.
			ev.Kind, ev.Time = ui.PointerRelease, ev.Time+1000.0/120
			d.pointer(ev)
		}).Label("drag").Style(style.Width(50), style.Height(50))
	}, 100, 100)
	defer tt.Close()
	if err := tt.Click("drag"); err != nil {
		t.Fatal(err)
	}
	if got < 90 || got > 110 {
		t.Errorf("a finger at 100 DIPs a second goes at %v", got)
	}
}

// androidThrow has a finger go way DIPs at speed, in DIPs a second, and
// lift, as Android tells it: every 8 ms, handed over once a frame. The last
// move of a frame runs ahead to where the finger is expected, and the lift
// tells where it was last seen. MyGo's beta 15 tells every move of a frame at
// the place of the last (together); from beta 16 each is at its own.
func androidThrow(d *pageDrag, speed, way float32, frame float64, together bool) {
	const scan, ahead = 8.0, 4.0
	ev := ui.PointerEvent{Kind: ui.PointerPress, Time: 5000}
	tell := func(kind ui.PointerEventKind, ms, place float64) {
		ev.Kind, ev.Time, ev.Window.Y = kind, 5000+ms, 100+speed*float32(place)/1000
		d.pointer(ev)
	}
	tell(ui.PointerPress, 0, 0)
	ms := 0.0
	for abs32(speed)*float32(ms)/1000 < way {
		next := ms + frame
		for t := ms + scan; t <= next; t += scan {
			if together {
				tell(ui.PointerMove, t, next+ahead)
			} else {
				tell(ui.PointerMove, t, t)
			}
		}
		tell(ui.PointerMove, next+ahead, next+ahead)
		ms = next
	}
	// MyGo moves what a finger holds to where it lifts first.
	tell(ui.PointerMove, ms+scan, ms)
	tell(ui.PointerRelease, ms+scan, ms)
}

// TestAndroidThrowsCount tells the speed of a finger thrown on Android, down
// a sheet and across its pages, by the frames of a fast phone, of a slow one
// and of one that stutters: a throw down closed no sheet, as it seemed to go
// back up (#1700).
func TestAndroidThrowsCount(t *testing.T) {
	for _, together := range []bool{true, false} {
		for _, frame := range []float64{8, 16, 32, 120} {
			for _, speed := range []float32{600, 1250, 3000, -600, -3000} {
				var pos, got float32
				tt := ui.NewTester(func() {
					d := &pageDrag{c: ui.Current(), down: true, at: ui.NewSignal[float32](0), dragging: ui.NewSignal(false)}
					d.bounds = func() (float32, float32) { return -800, 800 }
					d.release = func(p, velocity float32) { pos, got = p, velocity }
					ui.Box().OnClick(func() { androidThrow(d, speed, 100, frame, together) }).Label("drag").Style(style.Width(50), style.Height(50))
				}, 100, 100)
				if err := tt.Click("drag"); err != nil {
					t.Fatal(err)
				}
				tt.Close()
				what := fmt.Sprintf("a finger at %v a second, by frames of %v ms, moves together %v", speed, frame, together)
				if ratio := got / speed; ratio < 0.75 || ratio > 1.05 {
					t.Errorf("%s: goes at %v", what, got)
				}
				if closes := sheetCloses(pos, got, 700); closes != (speed > 0) {
					t.Errorf("%s: closes the sheet: %v", what, closes)
				}
				page := 2
				if speed > 0 {
					page = 0
				}
				if after := pageAfter(1, pos, got, 390); after != page {
					t.Errorf("%s: turns from page 1 to %d, not %d", what, after, page)
				}
			}
		}
	}
}

// TestShortThrowsCount closes the sheet by a finger that lifts right after
// the one move told of it, as on a slow phone, and turns a page the same way
// over a list: MyGo presses what drags only at that move, at its time.
func TestShortThrowsCount(t *testing.T) {
	s, tt := sheetShell(t)
	fingerAlong(tt, pt(195, 220), pt(195, 320))
	drain(s)
	settle(tt)
	if s.phone.sheetSig().Peek() {
		t.Error("a short throw down leaves the sheet open")
	}
	s, tt = longQueueSheet(t)
	fingerAlong(tt, pt(120, 400), pt(220, 400))
	drain(s)
	settle(tt)
	if s.phone.pages.Peek() == sheetQueue {
		t.Error("a short throw across Up next doesn't turn its page")
	}
}

// TestPageDragToldStill has a finger thrown stop for 100 ms, which Android
// goes on telling, a frame at a time, and lift: it isn't thrown any more.
func TestPageDragToldStill(t *testing.T) {
	var d *pageDrag
	got := float32(-1)
	tt := ui.NewTester(func() {
		d = &pageDrag{c: ui.Current(), down: true, at: ui.NewSignal[float32](0), dragging: ui.NewSignal(false)}
		d.bounds = func() (float32, float32) { return 0, 800 }
		d.release = func(_, velocity float32) { got = velocity }
	}, 100, 100)
	defer tt.Close()
	ev := ui.PointerEvent{Kind: ui.PointerPress, Time: 5000}
	d.pointer(ev)
	ev.Kind = ui.PointerMove
	for i := range 6 {
		tt.Advance(32 * time.Millisecond)
		ev.Time += 32
		if i < 3 {
			ev.Window.Y += 96 // 3,000 a second
		}
		d.pointer(ev)
	}
	ev.Kind = ui.PointerRelease
	d.pointer(ev)
	if got < 0 || got > pageFlingSpeed {
		t.Errorf("lifted after 100 ms told still, it goes at %v", got)
	}
}

// TestRestThenThrow throws the sheet, and Up next, with a finger that rested
// where it came down: by the throw alone, not by how long it was down.
func TestRestThenThrow(t *testing.T) {
	throw := func(s *shell, tt *ui.Tester, from ui.Point, to ...ui.Point) {
		tt.FingerDown(from)
		tt.Advance(300 * time.Millisecond)
		for _, p := range to {
			tt.FingerMove(p)
		}
		tt.FingerUp(to[len(to)-1])
		drain(s)
		settle(tt)
	}
	s, tt := sheetShell(t)
	throw(s, tt, pt(195, 220), pt(195, 260), pt(195, 300))
	if s.phone.sheetSig().Peek() {
		t.Error("rested, then thrown down, the sheet stays")
	}
	s, tt = longQueueSheet(t)
	throw(s, tt, pt(120, 400), pt(160, 400), pt(200, 400))
	if s.phone.pages.Peek() == sheetQueue {
		t.Error("rested, then thrown across, Up next stays")
	}
}

// TestSlowDragToldLate has a phone that stalled tell a slow drag all at once:
// it is as slow as the system says, no throw.
func TestSlowDragToldLate(t *testing.T) {
	var d *pageDrag
	got := float32(-1)
	tt := ui.NewTester(func() {
		d = &pageDrag{c: ui.Current(), down: true, at: ui.NewSignal[float32](0), dragging: ui.NewSignal(false)}
		d.bounds = func() (float32, float32) { return 0, 800 }
		d.release = func(_, velocity float32) { got = velocity }
	}, 100, 100)
	defer tt.Close()
	d.landed = tt.Now()
	tt.Frame()
	ev := ui.PointerEvent{Kind: ui.PointerPress, Time: 5008}
	d.pointer(ev)
	ev.Kind, ev.Window.Y = ui.PointerMove, 40
	for ; ev.Time <= 5200; ev.Time += 8 {
		d.pointer(ev)
	}
	ev.Kind = ui.PointerRelease
	d.pointer(ev)
	if got < 0 || got > pageFlingSpeed {
		t.Errorf("40 DIPs in 200 ms, told at once, go at %v", got)
	}
}

// TestPageDragStops tells of a finger that stood still before it lifted, or
// turned back, by that and not by how it went before; and of one that stood
// still first, by how it went after.
func TestPageDragStops(t *testing.T) {
	var got float32
	throw := func(after func(d *pageDrag, ev ui.PointerEvent)) float32 {
		tt := ui.NewTester(func() {
			d := &pageDrag{c: ui.Current(), down: true, at: ui.NewSignal[float32](0), dragging: ui.NewSignal(false)}
			d.bounds = func() (float32, float32) { return 0, 800 }
			d.release = func(_, velocity float32) { got = velocity }
			ui.Box().OnClick(func() {
				ev := ui.PointerEvent{Kind: ui.PointerPress, Time: 5000}
				d.pointer(ev)
				for range 10 {
					ev.Kind, ev.Time, ev.Window.Y = ui.PointerMove, ev.Time+8, ev.Window.Y+16 // 2,000 a second
					d.pointer(ev)
				}
				after(d, ev)
			}).Label("drag").Style(style.Width(50), style.Height(50))
		}, 100, 100)
		defer tt.Close()
		if err := tt.Click("drag"); err != nil {
			t.Fatal(err)
		}
		return got
	}
	if v := throw(func(d *pageDrag, ev ui.PointerEvent) {
		ev.Kind, ev.Time = ui.PointerRelease, ev.Time+400
		d.pointer(ev)
	}); v > pageFlingSpeed {
		t.Errorf("lifted after 400 ms still, it goes at %v", v)
	}
	if v := throw(func(d *pageDrag, ev ui.PointerEvent) {
		for range 50 {
			ev.Time += 8
			d.pointer(ev)
		}
		ev.Kind = ui.PointerRelease
		d.pointer(ev)
	}); v > pageFlingSpeed {
		t.Errorf("lifted after 400 ms told still, it goes at %v", v)
	}
	if v := throw(func(d *pageDrag, ev ui.PointerEvent) {
		for range 8 {
			ev.Time, ev.Window.Y = ev.Time+8, ev.Window.Y-16
			d.pointer(ev)
		}
		ev.Kind = ui.PointerRelease
		d.pointer(ev)
	}); v > -pageFlingSpeed {
		t.Errorf("thrown back up, it goes at %v", v)
	}
	if v := throw(func(d *pageDrag, ev ui.PointerEvent) {
		ev.Time += 300
		for range 5 {
			ev.Time, ev.Window.Y = ev.Time+8, ev.Window.Y+16
			d.pointer(ev)
		}
		ev.Kind = ui.PointerRelease
		d.pointer(ev)
	}); v < pageFlingSpeed {
		t.Errorf("thrown after 300 ms still, it goes at %v", v)
	}
}
