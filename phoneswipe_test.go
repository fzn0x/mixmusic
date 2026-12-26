package main

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
)

// slowSwipe drags a finger sideways from x, y by dx, step at a time, and
// lets it go: slow enough to pass every place a swipe is still undecided.
// It goes a little down too, as far as a swipe may at first.
func slowSwipe(tt *ui.Tester, x, y, dx, step float32) {
	if dx < 0 {
		step = -step
	}
	tt.FingerDown(pt(x, y))
	for d := step; d*dx < dx*dx; d += step {
		tt.FingerMove(pt(x+d, y+min(abs32(d)/2, 7.5)))
		tt.Advance(16 * time.Millisecond)
	}
	// Still as it lifts, it throws nothing on.
	tt.FingerMove(pt(x+dx, y+7.5))
	tt.Advance(150 * time.Millisecond)
	tt.FingerUp(pt(x+dx, y+7.5))
	settle(tt)
}

// TestPhoneSwipeReorderedRow swipes a row of a mix ordered by hand aside,
// slowly: it follows the finger, rests over its actions or back in its
// place, and moves nowhere, though it drags to reorder too (#1573).
func TestPhoneSwipeReorderedRow(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s := newTestShell(t)
	var tracks []media.Track
	for i := range 6 {
		tracks = append(tracks, testTrack(fmt.Sprintf("yt:m%d", i), fmt.Sprintf("Song %02d", i), "Artist", "Album", media.SourceYouTube))
	}
	mix, err := s.svc.Collection.CreatePlaylist("Night drive", "", tracks)
	if err != nil {
		t.Fatal(err)
	}
	tt := testerOf(t, s, 390, 844)
	tt.SetInsets(47, 0, 34, 0)
	show(s, tt, playlistPath(mix.ID))
	until(t, s, tt, "the mix's tracks", func() bool { return tt.HasText("Song 02") })
	settle(tt)
	home, _ := tt.Find("Song 02")
	y := home.Y + home.H/2
	for _, step := range []float32{3, 7, 12, 15.5, 20} {
		// From the middle of its words, then from their end.
		for _, x := range []float32{home.X + home.W/2, home.X + home.W - 10} {
			for _, dx := range []float32{-120, 120} {
				slowSwipe(tt, x, y, dx, step)
				if at, _ := tt.Find("Song 02"); (at.X-home.X)*dx <= 0 {
					t.Errorf("from %v by %v, %v at a time: the row rests at %+v, not over its actions", x, dx, step, at.X-home.X)
				}
				// Back from what still shows of it, either side open.
				slowSwipe(tt, 130, y, -dx, step)
				if at, _ := tt.Find("Song 02"); at.X != home.X {
					t.Fatalf("from %v by %v, %v at a time: swiped back, the row rests at %+v", x, dx, step, at.X-home.X)
				}
			}
		}
	}
	p, err := s.svc.Catalog.PlaylistStart(t.Context(), mix.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.EqualFunc(p.Tracks, tracks, func(a, b media.Track) bool { return a.ID == b.ID }) {
		t.Errorf("a swipe moved a track: %v", p.Tracks)
	}
}

// asideShell is a playlist's page on a phone, laid out way, and where the
// words of its third row are.
func asideShell(t *testing.T, way ui.Direction) (*ui.Tester, ui.Rect) {
	was := onPhone
	t.Cleanup(func() { onPhone = was })
	onPhone = true
	s := newTestShell(t)
	var tracks []media.Track
	for i := range 4 {
		tracks = append(tracks, testTrack(fmt.Sprintf("yt:c%d", i), fmt.Sprintf("Song %02d", i), "Artist", "Album", media.SourceYouTube))
	}
	mix, err := s.svc.Collection.CreatePlaylist("Night drive", "", tracks)
	if err != nil {
		t.Fatal(err)
	}
	tt := testerOf(t, s, 390, 844)
	tt.SetDirection(way)
	show(s, tt, playlistPath(mix.ID))
	until(t, s, tt, "the mix's tracks", func() bool { return tt.HasText("Song 02") })
	settle(tt)
	home, _ := tt.Find("Song 02")
	return tt, home
}

// TestPhoneSwipeClosesOnly swipes an open row of a playlist back, faster and
// faster, in lines that go either way: it closes, and never opens its other
// side (#1782).
func TestPhoneSwipeClosesOnly(t *testing.T) {
	for _, way := range []ui.Direction{ui.LeftToRight, ui.RightToLeft} {
		tt, home := asideShell(t, way)
		y := home.Y + home.H/2
		// Toward the line's end it uncovers one button, toward its start two.
		right, left := float32(80), float32(-160)
		if way == ui.RightToLeft {
			right, left = 160, -80
		}
		for _, step := range []float32{4, 12, 30, 60} {
			for _, open := range []float32{120, -200} {
				want, dx := right, -step
				if open < 0 {
					want, dx = left, step
				}
				slowSwipe(tt, 195, y, open, 12)
				if at, _ := tt.Find("Song 02"); at.X-home.X != want {
					t.Fatalf("lines going %v: swiped by %v, the row rests at %v, not %v", way, open, at.X-home.X, want)
				}
				// Let go as it goes, with no rest at its end.
				x := float32(195)
				tt.FingerDown(pt(x, y))
				for abs32(x-195) < 120 {
					x += dx
					tt.FingerMove(pt(x, y))
				}
				tt.FingerUp(pt(x, y))
				settle(tt)
				if at, _ := tt.Find("Song 02"); at.X != home.X {
					t.Fatalf("lines going %v: open by %v and swiped back %v at a time, the row rests at %v", way, open, step, at.X-home.X)
				}
			}
		}
	}
}

// TestPhoneSwipeLeavesRow swipes a row a little and slowly, looks at its
// buttons and flicks it back, and has the system take the finger away: the
// row rests where it was each time, and never over its other side's buttons
// (#1782).
func TestPhoneSwipeLeavesRow(t *testing.T) {
	tt, home := asideShell(t, ui.LeftToRight)
	y := home.Y + home.H/2
	rests := func(what string, want float32) {
		t.Helper()
		settle(tt)
		if at, _ := tt.Find("Song 02"); at.X-home.X != want {
			t.Fatalf("%s: the row rests at %v, not %v", what, at.X-home.X, want)
		}
	}
	drag := func(xs ...float32) {
		tt.FingerDown(pt(200, y))
		for _, x := range xs {
			tt.FingerMove(pt(200+x, y))
		}
	}
	for _, way := range []float32{1, -1} {
		for _, far := range []float32{18, 22, 30} {
			// 62 DIPs a second.
			var xs []float32
			for x := float32(1); x <= far; x++ {
				xs = append(xs, way*x)
			}
			drag(xs...)
			tt.FingerUp(pt(200+way*far, y))
			rests(fmt.Sprintf("%v slowly", way*far), 0)
		}
		drag(way*15, way*30, way*45, way*60)
		tt.Advance(120 * time.Millisecond)
		for _, x := range []float32{45, 25, 10} {
			tt.FingerMove(pt(200+way*x, y))
		}
		tt.FingerUp(pt(200+way*10, y))
		rests(fmt.Sprintf("%v, then flicked back", way*60), 0)
		drag(way*15, way*30)
		tt.FingerCancel()
		rests(fmt.Sprintf("%v, then taken away", way*30), 0)
	}
	slowSwipe(tt, 195, y, 120, 12)
	rests("opened", 80)
	drag(-15, -30, -60)
	tt.FingerCancel()
	rests("open, then taken away", 80)
	// Past its place it goes a third as far: 60 of the 140 are.
	drag(-15, -80, -140)
	if at, _ := tt.Find("Song 02"); abs32(at.X-home.X+20) > 1 {
		t.Errorf("open, held past its place: the row shows at %v, not -20", at.X-home.X)
	}
	tt.FingerUp(pt(60, y))
	rests("open, then swiped past its place", 0)
	// One move told of the finger, then its lift, as on a slow phone.
	for _, c := range []struct{ by, want float32 }{{30, 80}, {-30, -160}} {
		drag(c.by)
		tt.FingerUp(pt(200+c.by, y))
		rests(fmt.Sprintf("%v at once", c.by), c.want)
		slowSwipe(tt, 195, y, -4*c.by, 12)
		rests("closed again", 0)
	}
}

// TestRowAsideByFrames opens a row, and closes it, by touches a phone hands
// over a frame at a time: it rests where the finger takes it, by the frames
// of a fast phone and of a slow one (#1782).
func TestRowAsideByFrames(t *testing.T) {
	for _, together := range []bool{true, false} {
		for _, frame := range []float64{8, 16, 32} {
			for _, c := range []struct{ rest, speed, way, want float32 }{
				{0, 300, 100, 80}, {0, -300, 120, -160}, {0, 1500, 60, 80}, {0, -1500, 60, -160},
				{80, -190, 57, 0}, {80, -1500, 120, 0}, {-160, 250, 120, 0}, {-160, 1500, 150, 0},
			} {
				var got float32
				tt := ui.NewTester(func() {
					r := newRowAside(asideActs{lead: make([]asideAct, 1), trail: make([]asideAct, 2)})
					r.rest.Set(c.rest)
					// Down, as androidThrow goes.
					r.drag.down = true
					ui.Box().OnClick(func() {
						androidThrow(r.drag, c.speed, c.way, frame, together)
						got = r.rest.Peek()
					}).Label("drag").Style(style.Width(50), style.Height(50))
				}, 100, 100)
				if err := tt.Click("drag"); err != nil {
					t.Fatal(err)
				}
				tt.Close()
				if got != c.want {
					t.Errorf("from %v by %v at %v a second, by frames of %v ms, moves together %v: the row rests at %v, not %v",
						c.rest, c.way, c.speed, frame, together, got, c.want)
				}
			}
		}
	}
}

// TestPhoneSwipeQueuePage turns the page of the now playing sheet by a
// slow swipe from an entry of the queue, which drags to reorder too: the
// entry stays, and the pages come to rest (#1573).
func TestPhoneSwipeQueuePage(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	// Long enough to scroll, as what a swipe competes with.
	var tracks []media.Track
	for i := range 30 {
		tracks = append(tracks, testTrack(fmt.Sprintf("yt:q%d", i), fmt.Sprintf("Song %02d", i), "Artist", "Album", media.SourceYouTube))
	}
	for _, step := range []float32{3, 7, 12, 20} {
		s := newTestShellWith(t, nil, func(a *app.App) player.Services { return testPlayer{a: a} }, player.Saved{Tracks: tracks})
		tt := testerOf(t, s, 390, 844)
		tt.SetInsets(47, 0, 34, 0)
		show(s, tt, "/")
		tapBarSong(t, s, tt)
		settle(tt)
		page := s.phone.pageSig()
		page.Set(sheetQueue)
		settle(tt)
		order := func() []string {
			var out []string
			for _, it := range s.st.Queue {
				out = append(out, it.Track.ID)
			}
			return out
		}
		before := order()
		at, ok := tt.Find(tracks[2].Title)
		if !ok {
			t.Fatalf("no queue: %q", tt.Texts())
		}
		dx := float32(-250)
		if sheetQueue > 0 {
			dx = 250
		}
		slowSwipe(tt, map[bool]float32{true: 90, false: 340}[dx > 0], at.Y+at.H/2, dx, step)
		if got := page.Peek(); got == sheetQueue {
			t.Errorf("%v at a time: the swipe turned no page", step)
		}
		page.Set(sheetQueue)
		settle(tt)
		if now, _ := tt.Find(tracks[2].Title); now.X != at.X {
			t.Errorf("%v at a time: the queue's page rests %+v off", step, now.X-at.X)
		}
		if got := order(); !slices.Equal(got, before) {
			t.Errorf("%v at a time: the swipe moved an entry: %q", step, got)
		}
	}
}

// TestPhoneHoldMovesRow moves a track of a mix one place, held near its
// lower edge and dragged just past it: the distance that keeps the drag
// from a swipe is no longer than that needs (dragPastSwipe).
func TestPhoneHoldMovesRow(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s := newTestShell(t)
	var tracks []media.Track
	for i := range 6 {
		tracks = append(tracks, testTrack(fmt.Sprintf("yt:m%d", i), fmt.Sprintf("Song %02d", i), "Artist", "Album", media.SourceYouTube))
	}
	mix, err := s.svc.Collection.CreatePlaylist("Night drive", "", tracks)
	if err != nil {
		t.Fatal(err)
	}
	tt := testerOf(t, s, 390, 844)
	tt.SetInsets(47, 0, 34, 0)
	show(s, tt, playlistPath(mix.ID))
	until(t, s, tt, "the mix's tracks", func() bool { return tt.HasText("Song 02") })
	settle(tt)
	one, _ := tt.Find("Song 01")
	two, _ := tt.Find("Song 02")
	x, y := one.X+one.W/2, (one.Y+one.H/2+two.Y+two.H/2)/2-14
	tt.FingerDown(pt(x, y))
	tt.Advance(700 * time.Millisecond)
	for d := float32(3); d <= 21; d += 3 {
		tt.FingerMove(pt(x, y+d))
		tt.Advance(16 * time.Millisecond)
	}
	tt.FingerUp(pt(x, y+21))
	settle(tt)
	until(t, s, tt, "Song 01 to move below Song 02", func() bool {
		p, err := s.svc.Catalog.PlaylistStart(t.Context(), mix.ID)
		return err == nil && len(p.Tracks) > 2 && p.Tracks[1].Title == "Song 02" && p.Tracks[2].Title == "Song 01"
	})
}

// TestPhoneTapShutsRow puts a track's row that rests over its buttons back
// by a tap on its words, its cover or its More button, in the results of a
// search and in a mix, and does nothing else (#1573); the next tap plays it.
func TestPhoneTapShutsRow(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	var tracks []media.Track
	for i := range 6 {
		tracks = append(tracks, testTrack(fmt.Sprintf("yt:m%d", i), fmt.Sprintf("Song %02d", i), "Artist", "Album", media.SourceYouTube))
	}
	for _, page := range []string{"search", "mix"} {
		s := newTestShell(t)
		path := "/search?q=song"
		if page == "mix" {
			mix, err := s.svc.Collection.CreatePlaylist("Night drive", "", tracks)
			if err != nil {
				t.Fatal(err)
			}
			path = playlistPath(mix.ID)
		} else {
			s.loads["search:song"] = &loaded[app.SearchResponse]{done: true, value: app.SearchResponse{YouTube: media.SearchResults{Tracks: tracks}}}
		}
		tt := testerOf(t, s, 390, 844)
		tt.SetInsets(47, 0, 34, 0)
		show(s, tt, path)
		until(t, s, tt, "the tracks of the "+page, func() bool { return tt.HasText("Song 00") })
		settle(tt)
		home, _ := tt.Find("Song 00")
		y := home.Y + home.H/2
		at := func() float32 { r, _ := tt.Find("Song 00"); return r.X - home.X }
		tap := func(x float32) {
			tt.FingerDown(pt(x, y))
			tt.Advance(60 * time.Millisecond)
			tt.FingerUp(pt(x, y))
			drain(s)
			settle(tt)
		}
		for _, c := range []struct {
			dx, x float32
			part  string
		}{{120, home.X + 80 + 10, "words"}, {120, home.X + 80 - 30, "cover"}, {-120, 200, "More button"}} {
			slowSwipe(tt, home.X+home.W/2, y, c.dx, 12)
			if at()*c.dx <= 0 {
				t.Fatalf("%s: swiped by %v, the row rests at %+v", page, c.dx, at())
			}
			tap(c.x)
			if at() != 0 {
				t.Errorf("%s: a tap on its %s leaves the row at %+v", page, c.part, at())
			}
			if got := s.curTrack.Peek(); got != "" {
				t.Fatalf("%s: a tap on the %s of a row swiped aside plays %q", page, c.part, got)
			}
		}
		tap(home.X + 10)
		if got, ok := playsSoon(s, "Song 00"); !ok {
			t.Errorf("%s: a tap on the row back in its place played %q", page, got)
		}
	}
}
