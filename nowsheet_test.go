package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// sheetShell is a phone's window, 390 by 844 with an iPhone's bars, with
// three tracks queued, and its now playing sheet open from the player bar.
func sheetShell(t *testing.T) (*shell, *ui.Tester) {
	t.Helper()
	s := newTestShellWith(t, nil, func(a *app.App) player.Services { return testPlayer{a: a} },
		player.Saved{Tracks: []media.Track{testTracks[0], testTracks[1], testTracks[2]}})
	tt := testerOf(t, s, 390, 844)
	tt.SetInsets(47, 0, 34, 0)
	show(s, tt, "/")
	tapOn(t, s, tt, locales.PlayerOpenNowPlaying())
	settle(tt)
	if !s.phone.sheet {
		t.Fatal("the player bar opened no sheet")
	}
	return s, tt
}

// settle lets what moves, as the sheet and its pages, come to rest.
func settle(tt *ui.Tester) {
	for range 10 {
		tt.Advance(100 * time.Millisecond)
	}
}

// fingerSwipe drags a finger from (x0, y0) to (x1, y1) and lets it go.
func fingerSwipe(tt *ui.Tester, x0, y0, x1, y1 float32) {
	tt.FingerDown(x0, y0)
	for i := float32(1); i <= 10; i++ {
		tt.FingerMove(x0+(x1-x0)*i/10, y0+(y1-y0)*i/10)
		tt.Advance(16 * time.Millisecond)
	}
	tt.FingerUp(x1, y1)
	settle(tt)
}

// TestPhoneNowPlayingSheet opens the now playing sheet from the phone's
// player bar, over the page shown: the cover and the controls first, then
// the queue by its chip and the lyrics by a swipe. Escape, as Android's
// back, closes it.
func TestPhoneNowPlayingSheet(t *testing.T) {
	s, tt := sheetShell(t)
	if s.router.Path() != "/" {
		t.Errorf("the sheet went to %q", s.router.Path())
	}
	for _, label := range []string{locales.PlayerShuffle(), locales.PlayerPrevious(), locales.PlayerSeek(), locales.LyricsFullScreen()} {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("the sheet's first page has no %q", label)
		}
	}
	tapOn(t, s, tt, s.lk.words(locales.PanelUpNext()))
	settle(tt)
	if s.phone.pages.Page != sheetQueue || !tt.HasText("Strobe") {
		t.Fatalf("Up next shows page %d: %q", s.phone.pages.Page, tt.Texts())
	}
	fingerSwipe(tt, 60, 500, 340, 500)
	if s.phone.pages.Page != sheetLyrics {
		t.Errorf("a swipe from the queue went to page %d, want the lyrics", s.phone.pages.Page)
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if _, ok := tt.Find(locales.PlayerShuffle()); s.phone.sheet || ok {
		t.Errorf("Escape left the sheet open %v, its controls showing %v", s.phone.sheet, ok)
	}
}

// TestPhoneSheetSeekKeepsTheFinger seeks where a finger drags the sheet's
// seek bar, either way from its middle, at once or after holding it, while
// the bar and the sheet's pages stay (#1038). The pages took the finger
// from the bar and slid along with it, toward the lyrics, and the seek
// stayed at the middle, where the finger went down.
func TestPhoneSheetSeekKeepsTheFinger(t *testing.T) {
	for _, hold := range []time.Duration{0, 200 * time.Millisecond} {
		at := map[float32]float64{}
		for _, dir := range []float32{-1, 1} {
			asDevice(t, "android", 393, 873)
			s := newTestShell(t)
			s.p.PlayTracks(testTracks[:1], 0)
			s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
			tt := testerOf(t, s, 393, 873)
			s.openNowSheet()
			tt.Frame()
			settle(tt)
			bar, ok := tt.Find(locales.PlayerSeek())
			if !ok {
				t.Fatalf("the sheet has no seek bar: %q", tt.Texts())
			}
			x, y := bar.X+bar.W/2, bar.Y+bar.H/2
			tt.FingerDown(x, y)
			tt.Advance(hold)
			for i := float32(1); i <= 8; i++ {
				tt.FingerMove(x+dir*i*12, y)
				tt.Advance(16 * time.Millisecond)
			}
			moved, _ := tt.Find(locales.PlayerSeek())
			at[dir] = s.seekTo
			tt.FingerUp(x+dir*96, y)
			settle(tt)
			if moved.X != bar.X || s.phone.pages.Page != sheetPlaying {
				t.Errorf("a drag of %+.0f after %v: the bar went from %v to %v, and the sheet to page %d",
					dir*96, hold, bar.X, moved.X, s.phone.pages.Page)
			}
		}
		// 96 DIPs either way of the bar's middle: a third of the track at least.
		if at[1]-at[-1] < 60 {
			t.Errorf("after %v, a drag back sought %.1f s and one on %.1f s", hold, at[-1], at[1])
		}
	}
}

// TestPhoneNowPlayingSheetCloses closes the sheet by a swipe down from its
// top, by its button, as the window widens past a phone's, and as a link in
// it opens another page.
func TestPhoneNowPlayingSheetCloses(t *testing.T) {
	s, tt := sheetShell(t)
	fingerSwipe(tt, 195, 60, 195, 820)
	if s.phone.sheet {
		t.Error("a swipe down left the sheet open")
	}

	s, tt = sheetShell(t)
	tapOn(t, s, tt, locales.PanelClose(locales.NowPlayingTitle()))
	settle(tt)
	if s.phone.sheet {
		t.Error("its close button left the sheet open")
	}

	s, tt = sheetShell(t)
	tt.SetSize(1280, 820)
	if s.phone.sheet {
		t.Error("a window as wide as a computer's kept the sheet")
	}

	s, tt = sheetShell(t)
	s.navigate(albumPath("yt:album"))
	tt.Frame()
	if s.phone.sheet {
		t.Error("another page shown, the sheet stayed open over it")
	}
}

// TestPhoneSheetFillsTheScreen lays the sheet's first page out over the
// whole screen of a tall phone, as a Galaxy S24+'s 412 by 915 DIPs: the
// cover at the top, the title, the seek bar and the buttons at the foot,
// not with the foot empty (#1036). A short phone's page keeps its buttons
// under its seek bar, and scrolls.
func TestPhoneSheetFillsTheScreen(t *testing.T) {
	for _, d := range []struct {
		w, h int
		tall bool
	}{{412, 915, true}, {360, 640, false}} {
		asDevice(t, "android", d.w, d.h)
		s := newTestShell(t)
		s.p.PlayTracks(testTracks[:1], 0)
		s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
		tt := testerOf(t, s, d.w, d.h)
		tt.SetInsets(24, 0, 48, 0)
		s.openNowSheet()
		tt.Frame()
		settle(tt)
		bar, ok := tt.Find(locales.PlayerSeek())
		if !ok {
			t.Fatalf("%dx%d: the sheet shows no seek bar: %q", d.w, d.h, tt.Texts())
		}
		// The sheet's like button, under its seek bar: the player bar under
		// the sheet has one too.
		var like ui.Rect
		for _, a := range tt.AccessAll() {
			if a.Name == locales.PlayerLike() && a.Bounds.Y > bar.Y {
				like = a.Bounds
			}
		}
		if like.H == 0 {
			t.Fatalf("%dx%d: the sheet shows no like button under its seek bar", d.w, d.h)
		}
		// The page's foot: the screen's, over the home bar, less the page's
		// padding and the buttons' room.
		if foot := float32(d.h - 48 - 24 - 48); d.tall && like.Y+like.H < foot {
			t.Errorf("%dx%d: the buttons end at %v, over an empty foot from %v", d.w, d.h, like.Y+like.H, foot)
		}
	}
}

// TestPhoneNowPlayingSheetStage opens the full-screen lyrics from the
// sheet's first page and from its lyrics.
func TestPhoneNowPlayingSheetStage(t *testing.T) {
	s, tt := sheetShell(t)
	tapOn(t, s, tt, locales.LyricsFullScreen())
	if !s.stage.open {
		t.Error("the sheet's full screen button left the lyrics closed")
	}
	s.stage.open = false
	s.phone.pages.Page = sheetLyrics
	settle(tt)
	tapOn(t, s, tt, locales.LyricsFullScreen())
	if !s.stage.open {
		t.Error("the sheet's lyrics' full screen button left them closed")
	}
}
