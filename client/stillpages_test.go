package main

import (
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

// untimedSong has two lines, far apart, whose words have no times: nothing
// moves in them.
var untimedSong = []lyrics.Line{{TimeMs: 0, Text: "Stones remember every tide"}, {TimeMs: 150000, Text: "Slow wind over the pier"}}

// hearSound has the visualizer hear a tone, for the test: tests play none.
func hearSound(t *testing.T) {
	t.Helper()
	was := heardNow
	t.Cleanup(func() { heardNow = was })
	heardNow = func(*shell) []int {
		bins := make([]int, 128)
		for i := range bins {
			bins[i] = 90
		}
		return bins
	}
}

// framesIn is how many frames the window draws in d once it came to rest.
func framesIn(tt *ui.Tester, d time.Duration) int {
	tt.Advance(3 * time.Second)
	was := tt.Stats().Frames
	tt.Advance(d)
	return tt.Stats().Frames - was
}

// TestStillPagesRest has pages on which nothing moves draw no frame, playing
// or paused: the song's time, in the player bar, comes with the player's news.
func TestStillPagesRest(t *testing.T) {
	for _, playing := range []bool{true, false} {
		s, tt := stageOn(t, untimedSong, 10*time.Second, false)
		if !playing {
			s.p.Pause()
			s.settle(t, func(st player.State) bool { return !st.Playing })
		}
		if n := framesIn(tt, 2*time.Second); n > 0 {
			t.Errorf("playing %v, the full-screen lyrics draw %d frames in 2 s", playing, n)
		}
		s.toggleStage()
		paths := []string{"/", "/library", "/stats", "/settings/appearance"}
		if !playing {
			// Playing, its visualizer moves.
			paths = append(paths, "/now-playing")
		}
		for _, path := range paths {
			show(s, tt, path)
			if n := framesIn(tt, 2*time.Second); n > 0 {
				t.Errorf("playing %v, %s draws %d frames in 2 s", playing, path, n)
			}
		}
	}
}

// TestStageRestsTheWindow has nothing under the full-screen lyrics, which cover
// the window, ask for frames: on a computer, in its full-screen player, on a
// phone and on a tablet, with all that moves there switched on.
func TestStageRestsTheWindow(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	hearSound(t)
	for _, c := range []struct {
		name  string
		w, h  float32
		phone bool
		full  bool
	}{{"a computer", 1280, 820, false, false}, {"the full-screen player", 1280, 820, false, true}, {"a phone", 390, 844, true, false}, {"a tablet", 820, 1180, true, false}} {
		t.Run(c.name, func(t *testing.T) {
			onPhone = c.phone
			// Without a cover, whose blur may move behind the lyrics.
			s, tt := stageOn(t, untimedSong, 10*time.Second, false)
			s.setPref(func(st *settings.Settings) {
				st.NowPlayingGround, st.WavyProgress = settings.GroundDrifting, true
			})
			s.toggleStage()
			tt.Resize(c.w, c.h)
			show(s, tt, "/now-playing")
			switch {
			case c.full:
				s.openFullPlayer()
			case c.phone:
				s.openNowSheet()
			}
			drain(s)
			if c.phone && !s.phone.sheetSig().Peek() {
				t.Fatal("the now playing sheet didn't open")
			}
			if n := framesIn(tt, time.Second); n < 15 {
				t.Fatalf("with music playing, the window draws %d frames a second", n)
			}
			s.toggleStage()
			drain(s)
			if n := framesIn(tt, 2*time.Second); n > 0 {
				t.Errorf("under the full-screen lyrics, the window draws %d frames in 2 s", n)
			}
			// The window's covers follow the display's scale all the same.
			tt.SetScale(1.5)
			tt.Frame()
			if s.pixelScale != 1.5 {
				t.Errorf("on a display of scale 1.5, the covers are for %v", s.pixelScale)
			}
			s.toggleStage()
			drain(s)
			if n := framesIn(tt, time.Second); n < 15 {
				t.Errorf("once they close, the window draws %d frames a second", n)
			}
		})
	}
}

// TestStageNeverBlank has the first frame of the full-screen lyrics show them,
// and the first after them the page: the window's parts, which don't paint
// under them, leave no frame empty.
func TestStageNeverBlank(t *testing.T) {
	s, tt := stageOn(t, untimedSong, 10*time.Second, false)
	colors := func() int {
		img, seen := tt.Image(), map[[3]uint8]bool{}
		for y := 0; y < img.Rect.Dy(); y += 2 {
			for x := 0; x < img.Rect.Dx(); x += 2 {
				c := img.RGBAAt(x, y)
				seen[[3]uint8{c.R, c.G, c.B}] = true
			}
		}
		return len(seen)
	}
	corner := func(img *image.RGBA) uint8 { return img.RGBAAt(img.Rect.Dx()/2, 4).A }
	for _, what := range []string{"closed", "opened"} {
		s.toggleStage()
		tt.Frame()
		if n := colors(); n < 20 || corner(tt.Image()) != 255 {
			t.Errorf("just %s, the window shows %d colours", what, n)
		}
	}
}

// TestVisualizerRests has the visualizer draw a few frames a second while
// MixMusic hears nothing, as of a Spotify device elsewhere, and all of them once
// it does.
func TestVisualizerRests(t *testing.T) {
	s, tt := stageOn(t, untimedSong, 10*time.Second, false)
	s.toggleStage()
	show(s, tt, "/now-playing")
	if n := framesIn(tt, 2*time.Second); n < 4 || n > 10 {
		t.Errorf("hearing nothing, the visualizer has %d frames drawn in 2 s", n)
	}
	hearSound(t)
	if n := framesIn(tt, 2*time.Second); n < 100 {
		t.Errorf("hearing a tone, the visualizer has %d frames drawn in 2 s", n)
	}
}
