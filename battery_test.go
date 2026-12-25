package main

import (
	"bytes"
	"image/color"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// testOnBattery is the power of the computer the test shells see: plugged
// in, until plugOf puts it on battery (#675).
var testOnBattery atomic.Bool

// plugOf returns a function that puts the computer of s on battery, with
// true, or plugs it in, as the app's check of the power finds. A test's
// computer is plugged in again when it ends.
func plugOf(t testing.TB, s *shell) (plug func(on bool)) {
	t.Helper()
	t.Cleanup(func() { testOnBattery.Store(false) })
	return func(on bool) {
		testOnBattery.Store(on)
		s.a.CheckPower()
		s.saves.Set(s.savesNow()) // as refresh does, which it has the window do
	}
}

// batteryShell is a test shell with the computer's power to change.
func batteryShell(t *testing.T) (s *shell, plug func(on bool)) {
	t.Helper()
	s = newTestShell(t)
	return s, plugOf(t, s)
}

// TestBatterySaving tells the shell to ease effects off while the
// computer runs on battery and the switch is on, and only then; a
// computer that asks for less motion is still on battery or not.
func TestBatterySaving(t *testing.T) {
	s, plug := batteryShell(t)
	var still bool
	tt := partTester(t, s, func() {
		ui.Dynamic(func() { still = s.still() })
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 100, 100)
	for _, c := range []struct {
		battery, on, reduce, saving, still bool
	}{
		{false, true, false, false, false},
		{true, true, false, true, true},
		{true, false, false, false, false},
		{false, true, true, false, true},
		{true, false, true, false, true},
	} {
		plug(c.battery)
		s.setPref(func(st *settings.Settings) { st.LighterOnBattery = c.on })
		tt.SetPreferences(ui.Preferences{ReduceMotion: c.reduce})
		redraw(s)
		if got := s.saving(); got != c.saving || still != c.still {
			t.Errorf("battery %v, switch %v, reduce %v: saving %v, still %v; want %v, %v", c.battery, c.on, c.reduce, got, still, c.saving, c.still)
		}
	}
}

// TestBatteryGrounds holds still the grounds that move on their own, as
// under Reduced motion, while the computer runs on battery: Aurora's
// lights, Mochi's sparkles, Anime's speed lines, and the fade of Greenroom's
// and Glasshouse's grounds to a new cover's colour; and has them move again
// when it is plugged in.
func TestBatteryGrounds(t *testing.T) {
	s, plug := batteryShell(t)
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	ground := func() *ui.Tester {
		// The grounds of the windows before go, whose clocks are others.
		for _, was := range shownOf[s] {
			was.Close()
		}
		shownOf[s] = nil
		tt := partTester(t, s, func() {
			s.ground(ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)))
		}, 200, 160)
		tt.Frame()
		return tt
	}
	pix := func(tt *ui.Tester) []byte { return append([]byte(nil), tt.Image().Pix...) }
	for _, theme := range []string{"aurora", "mochi"} {
		wear(s, theme, map[string]string{"motion": "true"})
		tt := ground()
		// The lights drift across and back: they start a quarter of the way
		// across, so that the 3 s below don't span a turn.
		start := auroraStart
		auroraStart = s.ctx.Now().Add(-auroraPeriod / 4)
		t.Cleanup(func() { auroraStart = start })
		// Drawn from there: the ground of the first frame started with the
		// tests, and 13 s into them it looked as this one does 3 s later.
		tt.Advance(auroraFrame)
		for _, battery := range []bool{false, true, false} {
			plug(battery)
			tt.Frame()
			before := pix(tt)
			tt.Advance(3 * time.Second)
			moved := !bytes.Equal(before, pix(tt))
			if moved == battery {
				t.Errorf("%s with battery %v: the ground moved %v", theme, battery, moved)
			}
			if battery && tt.FrameRequested() {
				t.Errorf("%s on battery still asks for frames", theme)
			}
		}
	}
	for _, c := range []struct {
		theme string
		move  func()
		long  time.Duration
	}{
		{"greenroom", func() { setArtColor(s, "#d8572a") }, tintFade},
		{"glasshouse", func() { setArtColor(s, "#2a6fd8") }, tintFade},
		{"anime", func() {
			i := s.p.State().Index
			s.p.Next()
			s.settle(t, func(st player.State) bool { return st.Index == i+1 })
		}, burstFor},
	} {
		wear(s, c.theme, nil)
		for _, battery := range []bool{false, true} {
			plug(battery)
			setArtColor(s, "")
			tt := ground()
			tt.Advance(c.long + time.Second)
			c.move()
			redraw(s)
			before := pix(tt)
			tt.Advance(c.long / 2)
			if moved := !bytes.Equal(before, pix(tt)); moved == battery {
				t.Errorf("%s with battery %v: the ground moved %v halfway through its change", c.theme, battery, moved)
			}
			tt.Advance(c.long)
			if tt.FrameRequested() {
				t.Errorf("%s with battery %v: the ground asks for frames after its change", c.theme, battery)
			}
		}
	}
}

// TestBatteryDialogs paints the dialogs of Aurora and Glasshouse solid,
// not frosted glass the page shows through, while the computer runs on
// battery, and as frosted again when it is plugged in.
func TestBatteryDialogs(t *testing.T) {
	s, plug := batteryShell(t)
	for _, theme := range []string{"aurora", "glasshouse"} {
		wear(s, theme, nil)
		face := func(under style.Color) color.NRGBA {
			tt := partTester(t, s, func() {
				ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(under)).Children(func() {
					s.frosted(ui.Column()).Style(style.Width(120), style.Height(80))
				})
			}, 200, 120)
			tt.Frame()
			return color.NRGBAModel.Convert(tt.Image().At(60, 40)).(color.NRGBA)
		}
		for _, battery := range []bool{false, true, false} {
			plug(battery)
			magenta, blue := face(style.RGB(0xe1, 0x1d, 0x48)), face(style.RGB(0x2a, 0x4b, 0xb8))
			if solid := magenta == blue; solid != battery {
				t.Errorf("%s with battery %v: the dialog is solid %v (%v over one tile, %v over another)", theme, battery, solid, magenta, blue)
			}
		}
	}
}

// TestBatteryWavy holds the wave of the seek bar still while the computer
// runs on battery, as under Reduced motion, and has it move again when it
// is plugged in; the mini player's progress and the notch's bars too.
func TestBatteryWavy(t *testing.T) {
	s := playingAt(t)
	plug := plugOf(t, s)
	setWavy(t, s, true)
	tt := newTester(t, s, s.view, 1280, 820)
	redraw(s)
	tt.Advance(waveEase + 100*time.Millisecond)
	mini := newTester(t, s, s.miniView, 420, 132)
	mini.Frame()
	mini.Advance(waveEase + 100*time.Millisecond)
	for _, battery := range []bool{false, true, false} {
		plug(battery)
		tt.Frame()
		mini.Frame()
		tt.Advance(waveEase)
		mini.Advance(waveEase)
		bar, small := seekPixels(t, tt), miniSeekPixels(t, mini, 420)
		tt.Advance(wavePeriod / 4)
		mini.Advance(wavePeriod / 4)
		if moved := differ(seekPixels(t, tt), bar) != 0; moved == battery {
			t.Errorf("battery %v: the seek bar's wave moved %v", battery, moved)
		}
		if moved := differ(miniSeekPixels(t, mini, 420), small) != 0; moved == battery {
			t.Errorf("battery %v: the mini player's wave moved %v", battery, moved)
		}
	}
}

// TestBatteryNotchBars holds the notch's bars still while the computer
// runs on battery, and has them dance again when it is plugged in.
func TestBatteryNotchBars(t *testing.T) {
	x := playingNotch(t, testHousing)
	plug := plugOf(t, x.s)
	for _, battery := range []bool{false, true, false} {
		plug(battery)
		x.frame()
		before := append([]byte(nil), x.tt.Image().Pix...)
		x.advance(700 * time.Millisecond)
		if moved := !bytes.Equal(before, x.tt.Image().Pix); moved == battery {
			t.Errorf("battery %v: the bars moved %v", battery, moved)
		}
	}
}

// TestBatterySungWords lights each word whole as it starts while the
// computer runs on battery, as under Reduced motion, and word by word, as
// sung, when it is plugged in.
func TestBatterySungWords(t *testing.T) {
	s, tt := sungIn(t, "en", lanterns, 2100*time.Millisecond)
	plug := plugOf(t, s)
	at := wordsAt(t, s, tt, "Lanterns drifting home", "Lanterns", "drifting", "home")
	end := at[1]
	end.X, end.W = end.X+end.W*0.6, end.W*0.4
	for _, battery := range []bool{false, true, false} {
		plug(battery)
		drain(s)
		tt.Frame()
		img := tt.Image()
		whole := lit(t, s, img, end, "drifting's end")
		if whole != battery {
			t.Errorf("battery %v: the word just begun is lit whole %v", battery, whole)
		}
		if lit(t, s, img, at[2], "home") {
			t.Errorf("battery %v: a word that wasn't sung is lit", battery)
		}
	}
}

// TestBatteryVideo waits for the play button before a music video's
// picture while the computer runs on battery, as under Reduced motion, and
// shows the picture again when it is plugged in; the visualizer stays.
func TestBatteryVideo(t *testing.T) {
	track := musicVideo()
	s, tt, _, _ := videoShell(t, track)
	plug := plugOf(t, s)
	label := "Music video: " + track.Title
	until(t, s, tt, "the picture", func() bool { return hasLabel(tt, label) })
	plug(true)
	drain(s)
	tt.Frame()
	if hasLabel(tt, label) {
		t.Error("on battery, the picture plays by itself")
	}
	if !hasLabel(tt, "Play the video") {
		t.Errorf("on battery, no button plays the picture: %q", tt.Texts())
	}
	plug(false)
	drain(s)
	tt.Frame()
	until(t, s, tt, "the picture again", func() bool { return hasLabel(tt, label) })
}

// TestBatteryClip keeps the cover of a track with an album clip on battery,
// with a button that plays the clip.
func TestBatteryClip(t *testing.T) {
	s, tt, _, _ := clipShell(t)
	plug := plugOf(t, s)
	label := "Album clip: " + testTracks[0].Title
	until(t, s, tt, "the clip", func() bool { return hasLabel(tt, label) })
	plug(true)
	drain(s)
	tt.Frame()
	if hasLabel(tt, label) {
		t.Error("on battery, the clip plays by itself")
	}
	until(t, s, tt, "the button", func() bool { return hasLabel(tt, "Play the moving cover") })
	plug(false)
	drain(s)
	tt.Frame()
	until(t, s, tt, "the clip again", func() bool { return hasLabel(tt, label) })
}

// TestBatteryMovingCover shows the first frame of a GIF cover while the
// computer runs on battery, and has it move again when plugged in.
func TestBatteryMovingCover(t *testing.T) {
	s := newTestShell(t)
	plug := plugOf(t, s)
	track := localGIF(t, s, "moving.gif", solidGIF(t, 64, 64, 10, gifColors...))
	tt := movingShell(t, s, track, true)
	label := "Moving cover: " + track.Title
	until(t, s, tt, "the GIF", func() bool { return hasLabel(tt, label) })
	plug(true)
	drain(s)
	tt.Frame()
	tt.Advance(time.Second)
	if hasLabel(tt, label) {
		t.Error("on battery, the GIF moves")
	}
	plug(false)
	drain(s)
	tt.Frame()
	until(t, s, tt, "the GIF again", func() bool { return hasLabel(tt, label) })
}

// TestBatteryFrames asks for the display's frames for a drawing that
// moves, and for 15 a second at most on battery, as the visualizer and the
// drawings of plugins do; the visualizer still shows on battery, which only
// Reduced motion hides.
func TestBatteryFrames(t *testing.T) {
	var asked []float32
	was := askFrames
	askFrames = func(p *ui.Painter, fps float32) { asked = append(asked, fps); was(p, fps) }
	t.Cleanup(func() { askFrames = was })
	hearSound(t)

	track := musicVideo()
	s, tt, _, _ := videoShell(t, track)
	plug := plugOf(t, s)
	click(t, s, tt, "Show the cover")
	for _, battery := range []bool{false, true, false} {
		plug(battery)
		drain(s)
		tt.Frame()
		asked = asked[:0]
		tt.Advance(time.Second)
		if _, ok := tt.Find("Visualizer"); !ok {
			t.Errorf("battery %v: no visualizer", battery)
		}
		want := float32(0)
		if battery {
			want = batteryFrames
		}
		if len(asked) == 0 {
			t.Errorf("battery %v: the visualizer asked for no frames", battery)
		}
		for _, got := range asked {
			if got != want {
				t.Errorf("battery %v: a drawing asked for %v frames a second, not %v", battery, got, want)
				break
			}
		}
	}
	plug(true)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if _, ok := tt.Find("Visualizer"); ok {
		t.Error("under Reduced motion on battery, the visualizer shows")
	}
}
