package main

import (
	"image"
	"image/color"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// stageFound is the place of what is named name on the stage.
func stageFound(t *testing.T, tt *ui.Tester, name string) ui.Rect {
	t.Helper()
	r, ok := tt.Find(name)
	if !ok {
		t.Fatalf("the stage has no %q: %q", name, tt.Texts())
	}
	return r
}

// TestStagePlayerFits lays the cover, the song's names, its line and the
// buttons one under another, inside the window and beside the lyrics, from a
// small wide window to a large one.
func TestStagePlayerFits(t *testing.T) {
	for _, style := range []settings.LyricStyle{settings.LyricStyleGlass, lyricStyles[0].id} {
		s, _ := stageQueueOn(t)
		s.setPref(func(st *settings.Settings) { st.LyricsStyle = style })
		for _, c := range [][2]int{{640, 360}, {700, 600}, {844, 390}, {940, 600}, {960, 540}, {1024, 640}, {1280, 820}, {1920, 1040}, {2560, 1080}} {
			tt := testerOf(t, s, c[0], c[1])
			tt.Advance(time.Second)
			w, h := float32(c[0]), float32(c[1])
			title := stageFound(t, tt, testTracks[1].Title)
			next, mute, like := stageFound(t, tt, "Next track"), stageFound(t, tt, "Mute"), stageFound(t, tt, "Like")
			previous := stageFound(t, tt, "Previous track")
			seek := stageFound(t, tt, "Seek")
			side := stageSideWidth(w, lyricStyleOf(style))
			if size := stageCoverSize(w, h); size > side-24 || title.Y < size {
				t.Errorf("%s, %v: a cover %v wide in a side of %v, with the title at %v", style, c, size, side, title)
			}
			if seek.Y < title.Y+title.H || next.Y < seek.Y+seek.H-4 || next.Y+next.H > h-12 {
				t.Errorf("%s, %v: the title is at %v, the line at %v and the buttons at %v", style, c, title, seek, next)
			}
			if mute.X < 0 || like.X+like.W > side || mute.X+mute.W+4 > previous.X || like.X < next.X+next.W+4 {
				t.Errorf("%s, %v: the buttons are at %v, %v, %v and %v", style, c, mute, previous, next, like)
			}
			if middle := (previous.X + next.X + next.W) / 2; middle < side/2-1 || middle > side/2+1 {
				t.Errorf("%s, %v: the buttons' middle is at %v, not under the cover's at %v", style, c, middle, side/2)
			}
		}
	}
}

// TestStageSeek seeks with the line of the song, as the player bar's, and tells
// the time left.
func TestStageSeek(t *testing.T) {
	s, tt := stageQueueOn(t)
	line := stageFound(t, tt, "Seek")
	if got := slidersIn(t, "the full-screen lyrics", tt)[locales.PlayerSeek()]; !strings.HasSuffix(got, " of "+clockLength(s.st.Duration)) {
		t.Errorf("the line of a song %v long reads %q", s.st.Duration, got)
	}
	pad := s.st.Duration
	if pad <= 0 {
		t.Fatal("the track has no length")
	}
	tt.ClickAt(pt(line.X+line.W/2, line.Y+line.H/2))
	drain(s)
	half := pad / 2
	s.settle(t, func(st player.State) bool {
		return st.Position > half-3*time.Second && st.Position < half+3*time.Second
	})
	tt.Frame()
	tt.Advance(time.Second)
	left := s.st.Duration - time.Duration(s.seekSig().Peek()*float64(time.Second))
	if _, ok := tt.Find("-" + clock(left)); !ok {
		t.Errorf("the stage doesn't tell the %v left: %q", left, tt.Texts())
	}
	if !s.stageOpen().Peek() {
		t.Error("the line closed the stage")
	}
}

// TestStageLikeAndMute likes and mutes from the buttons at the ends.
func TestStageLikeAndMute(t *testing.T) {
	s, tt := stageQueueOn(t)
	// One of YouTube Music, whose like asks no service.
	s.p.Next()
	s.settle(t, func(st player.State) bool { return st.Index == 2 })
	drain(s)
	tt.Frame()
	id := testTracks[2].ID
	was := s.a.IsLiked(id)
	if err := tt.Click("Like"); err != nil {
		t.Fatal(err)
	}
	eventually(t, s, "the like", func() bool { return s.a.IsLiked(id) != was })
	tt.Frame()
	r := stageFound(t, tt, "Mute")
	tt.ClickAt(pt(r.X+r.W/2, r.Y+r.H/2))
	drain(s)
	s.settle(t, func(st player.State) bool { return st.Muted })
}

// TestStagePhoneMute has a phone on its side show no mute button on the stage,
// as nothing takes it back once it is upright; a tablet has one.
func TestStagePhoneMute(t *testing.T) {
	for _, c := range []struct {
		name string
		w, h int
		mute bool
	}{{"a phone", 390, 844, false}, {"a tablet", 800, 1280, true}} {
		t.Run(c.name, func(t *testing.T) {
			asDevice(t, "android", c.w, c.h)
			_, tt := stageQueueOn(t)
			tt.Resize(float32(c.h), float32(c.w))
			tt.Frame()
			tt.Advance(time.Second)
			// Beside its other buttons: a window as wide has one in the player
			// bar, behind the stage.
			like := stageFound(t, tt, "Like")
			r, ok := tt.Find("Mute")
			if ok = ok && r.W == like.W && abs32(r.Y-like.Y) < 1; ok != c.mute {
				t.Errorf("the stage of %s on its side has a mute button: %v", c.name, ok)
			}
		})
	}
}

// inTheme has s wear a theme at a text size, in the Glass style.
func inTheme(t *testing.T, s *shell, theme string, size float64) {
	t.Helper()
	st := s.svc.Preferences.Get()
	st.Theme, st.FontScale, st.LyricsStyle = theme, size, settings.LyricStyleGlass
	if _, err := s.svc.Preferences.Set(st); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	drain(s)
}

// TestStageInkInLightThemes draws a liked song's heart, and the handles of a
// loop, in the stage's ink in every theme: a light one's own would not show on
// the dark ground.
func TestStageInkInLightThemes(t *testing.T) {
	testLoops.Store(true)
	t.Cleanup(func() { testLoops.Store(false) })
	for _, theme := range []string{"daylight", "material"} {
		s, tt := stageQueueOn(t)
		inTheme(t, s, theme, 1)
		s.p.Next() // to one of YouTube Music, whose like asks no service
		s.settle(t, func(st player.State) bool { return st.Index == 2 && !st.Loading })
		s.p.SetLoop(40*time.Second, 120*time.Second)
		s.settle(t, func(st player.State) bool { return st.Loop != nil && st.Loop.Active() })
		drain(s)
		tt.Frame()
		if err := tt.Click("Like"); err != nil {
			t.Fatal(err)
		}
		eventually(t, s, "the like", func() bool {
			tt.Frame()
			like, _ := tt.AccessByRole(ui.RoleToggleButton, locales.PlayerLike())
			return like.Checked
		})
		tt.MoveTo(pt(5, 5))
		tt.Frame()
		tt.Advance(2 * time.Second)
		img := tt.Image()
		white := func(x, y float32) bool { p := img.RGBAAt(int(x), int(y)); return min(p.R, p.G, p.B) > 225 }
		r := stageFound(t, tt, locales.PlayerLike())
		if !white(r.X+r.W/2, r.Y+r.H/2) {
			t.Errorf("%s: a liked song's heart isn't filled in the stage's ink", theme)
		}
		line := stageFound(t, tt, "Seek")
		pad := float32(10) // the slider's, within its box
		x := line.X + pad + (line.W-2*pad)*float32(120*time.Second)/float32(s.st.Duration)
		if !white(x, line.Y+line.H/2-5) || white(x+8, line.Y+line.H/2-5) {
			t.Errorf("%s: the loop's handle doesn't show at %v", theme, x)
		}
	}
}

// TestStageTimesFit tells the times of a track of an hour and a half whole, in
// large text and in a theme whose letters are wide.
func TestStageTimesFit(t *testing.T) {
	for _, theme := range []string{"mix", "terminal"} {
		s, tt := stageQueueOn(t)
		inTheme(t, s, theme, 1.3)
		s.p.Time(time.Minute, 90*time.Minute)
		s.settle(t, func(st player.State) bool { return st.Duration == 90*time.Minute })
		tt.Frame()
		tt.Advance(time.Second)
		left := s.st.Duration - time.Duration(s.seekSig().Peek()*float64(time.Second))
		r := stageFound(t, tt, "-"+clock(left))
		line := stageFound(t, tt, "Seek")
		// Its letters lie past the line, and don't end in dots, which lie low.
		img, first, last := tt.Image(), float32(-1), float32(0)
		for x := r.X; x < r.X+r.W; x++ {
			for y := r.Y; y < r.Y+r.H*0.6; y++ {
				if p := img.RGBAAt(int(x), int(y)); min(p.R, p.G, p.B) > 150 {
					if first < 0 {
						first = x
					}
					last = x
				}
			}
		}
		if first < line.X+line.W || last < r.X+r.W-4 {
			t.Errorf("%s: the time left lies from %v to %v of %v, past a line at %v", theme, first, last, r, line)
		}
	}
}

// TestStageLoopLetGo has the stage closed while a loop's handle is dragged let
// go of it where it was.
func TestStageLoopLetGo(t *testing.T) {
	testLoops.Store(true)
	t.Cleanup(func() { testLoops.Store(false) })
	s, tt := stageOn(t, stageSong, 5*time.Second, false)
	s.p.SetLoop(40*time.Second, 80*time.Second)
	s.settle(t, func(st player.State) bool { return st.Loop != nil && st.Loop.Active() })
	drain(s)
	tt.Frame()
	line := stageFound(t, tt, "Seek")
	pad := float32(10) // the slider's, within its box
	at := pt(line.X+pad+(line.W-2*pad)*float32(40*time.Second)/float32(s.st.Duration), line.Y+line.H/2)
	tt.PressButton(at, 0, 1)
	tt.Frame()
	tt.MoveTo(pt(at.X+30, at.Y))
	tt.Frame()
	if s.loopDrag.grab == 0 {
		t.Fatal("the press took no handle")
	}
	tt.Key(0, ui.KeyEscape)
	drain(s)
	tt.Frame()
	tt.Advance(time.Second)
	if s.stageOpen().Peek() {
		t.Fatal("Escape didn't close the stage")
	}
	if l := s.loopShown(); l == nil || *l != *s.st.Loop {
		t.Errorf("the bars show the loop %v, and the player has %v", l, s.st.Loop)
	}
}

// readsOn tells how the stage's quieter ink reads on the lightest of r.
func readsOn(tt *ui.Tester, r image.Rectangle) float64 {
	img, least := tt.Image(), 21.0
	for y := r.Min.Y; y < r.Max.Y; y += 2 {
		for x := r.Min.X; x < r.Max.X; x += 2 {
			p := img.RGBAAt(x, y)
			ground := color.NRGBA{R: p.R, G: p.G, B: p.B, A: 255}
			least = min(least, contrast(over(nrgba(stageDim), ground), ground))
		}
	}
	return least
}

// TestStageReadsAsGlassIsChosen has the ink read on a white cover from the
// first frame of the Glass style, chosen while the stage is open, whose ground
// was baked for one that darkens all of it.
func TestStageReadsAsGlassIsChosen(t *testing.T) {
	s, tt := stageQueueWith(t, stageCover{white: true})
	until(t, s, tt, "the ground", func() bool { return s.stage.ground.cur != nil })
	tt.Advance(2 * time.Second)
	s.setPref(func(st *settings.Settings) { st.LyricsStyle = settings.LyricStyleGlass })
	drain(s)
	side := image.Rect(4, 300, 40, 700) // nothing but the ground
	for i := range 20 {
		tt.Advance(100 * time.Millisecond)
		drain(s)
		if got := readsOn(tt, side); got < 4.5 {
			t.Fatalf("frame %d of the Glass style: the ink reads at %.2f:1", i, got)
		}
	}
	if s.stage.ground.cur == nil {
		t.Error("the cover didn't come back")
	}
}

// TestLyricPreviewReads has the ink read in Settings' preview of every style,
// with a white cover playing, as on the stage.
func TestLyricPreviewReads(t *testing.T) {
	for _, st := range lyricStyles {
		s := newTestShell(t)
		s.set.LyricsStyle = st.id
		track := testTracks[0]
		track.Artwork = []media.Image{{URL: stageCoverURL, Width: 600, Height: 600}}
		s.art.src = stageCover{white: true}
		s.p.PlayTracks([]media.Track{track}, 0)
		s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
		tt := tester(t, s)
		show(s, tt, "/settings/appearance")
		if !reveal(tt, "Preview of the full-screen lyrics") {
			t.Fatalf("Settings has no preview: %q", tt.Texts())
		}
		until(t, s, tt, "the cover", func() bool { return s.lyricsView.previewGround.cur != nil })
		tt.Advance(2 * time.Second)
		r := stageFound(t, tt, "Preview of the full-screen lyrics")
		if got := readsOn(tt, image.Rect(int(r.X)+4, int(r.Y)+20, int(r.X)+12, int(r.Y+r.H)-20)); got < 4.5 {
			t.Errorf("%s: the preview's ink reads at %.2f:1 on a white cover", st.id, got)
		}
	}
}
