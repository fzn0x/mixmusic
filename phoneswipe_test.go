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
		tapOn(t, s, tt, locales.PlayerOpenNowPlaying())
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
