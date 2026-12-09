package main

import (
	"bytes"
	"image/color"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/player"
)

// batteryShell is a test shell on a fake power source: plug(true) puts the
// computer on battery, and plug(false) plugs it in, as the app's check of
// the power finds (#675).
func batteryShell(t *testing.T) (s *shell, plug func(on bool)) {
	t.Helper()
	var on atomic.Bool
	s = newTestShellOf(t, func(o *app.Options) { o.OnBattery = on.Load })
	return s, func(v bool) {
		on.Store(v)
		s.a.CheckPower()
	}
}

// TestBatterySaving tells the shell to ease effects off while the
// computer runs on battery and the switch is on, and only then; a
// computer that asks for less motion is still on battery or not.
func TestBatterySaving(t *testing.T) {
	s, plug := batteryShell(t)
	var still bool
	tt := ui.NewTester(func(c *ui.Context) { still = s.still(c); ui.Column(c).Fill() }, 100, 100)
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
		s.set.LighterOnBattery = c.on
		tt.SetPreferences(ui.Preferences{ReduceMotion: c.reduce})
		tt.Frame()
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
		tt := ui.NewTester(func(ctx *ui.Context) {
			s.st = s.p.State()
			s.ground(ctx, ui.Column(ctx).Fill())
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
		auroraStart = tt.Now().Add(-auroraPeriod / 4)
		t.Cleanup(func() { auroraStart = start })
		for _, battery := range []bool{false, true, false} {
			plug(battery)
			tt.Frame()
			before := pix(tt)
			tt.Advance(3 * time.Second)
			moved := !bytes.Equal(before, pix(tt))
			if moved == battery {
				t.Errorf("%s with battery %v: the ground moved %v", theme, battery, moved)
			}
			if battery && tt.FramePending() {
				t.Errorf("%s on battery still asks for frames", theme)
			}
		}
	}
	for _, c := range []struct {
		theme string
		move  func()
		long  time.Duration
	}{
		{"greenroom", func() { s.artColor = "#d8572a" }, tintFade},
		{"glasshouse", func() { s.artColor = "#2a6fd8" }, tintFade},
		{"anime", func() {
			i := s.p.State().Index
			s.p.Next()
			s.settle(t, func(st player.State) bool { return st.Index == i+1 })
		}, burstFor},
	} {
		wear(s, c.theme, nil)
		for _, battery := range []bool{false, true} {
			plug(battery)
			s.artColor = ""
			tt := ground()
			tt.Advance(c.long + time.Second)
			c.move()
			tt.Frame()
			before := pix(tt)
			tt.Advance(c.long / 2)
			if moved := !bytes.Equal(before, pix(tt)); moved == battery {
				t.Errorf("%s with battery %v: the ground moved %v halfway through its change", c.theme, battery, moved)
			}
			tt.Advance(c.long)
			if tt.FramePending() {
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
		face := func(under ui.Color) color.NRGBA {
			tt := ui.NewTester(func(ctx *ui.Context) {
				ui.Column(ctx).Fill().Background(under).Children(func() {
					s.frosted(ui.Column(ctx)).Width(120).Height(80)
				})
			}, 200, 120)
			tt.Frame()
			return color.NRGBAModel.Convert(tt.Image().At(60, 40)).(color.NRGBA)
		}
		for _, battery := range []bool{false, true, false} {
			plug(battery)
			magenta, blue := face(ui.RGB(0xe1, 0x1d, 0x48)), face(ui.RGB(0x2a, 0x4b, 0xb8))
			if solid := magenta == blue; solid != battery {
				t.Errorf("%s with battery %v: the dialog is solid %v (%v over one tile, %v over another)", theme, battery, solid, magenta, blue)
			}
		}
	}
}
