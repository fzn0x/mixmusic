package main

import (
	"context"
	"image/color"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestFingerKeepsSlider drags sliders of a phone back and forth past where
// the finger landed, a little below there: each follows the finger until it
// lifts, and what is around it stays. The page took the finger, and the
// slider went back to where it landed (#1575).
func TestFingerKeepsSlider(t *testing.T) {
	for _, c := range []struct {
		name, path, label string
		up, rtl           bool
		set               func(st *settings.Settings)
		value             func(st settings.Settings) float64
		// most is how far the slider goes, from one end to the other, and
		// step what it goes by.
		most, step float64
	}{
		{"brightness", "/settings/appearance", locales.BackgroundBrightness(), false, false,
			nil,
			func(st settings.Settings) float64 { return float64(st.Background.Brightness) },
			settings.BackgroundLevelMax - settings.BackgroundLevelMin, 1},
		{"text size", "/settings/appearance", locales.AppearanceTextSize(), false, false, nil,
			func(st settings.Settings) float64 { return st.FontScale }, settings.MaxFontScale - settings.MinFontScale, settings.FontScaleStep},
		{"pitch", "/settings/playback", locales.PitchOfSongs(), false, false, nil,
			func(st settings.Settings) float64 { return st.Pitch }, pitchSliderMax - pitchSliderMin, pitchSliderStep},
		{"pitch, right to left", "/settings/playback", locales.PitchOfSongs(), false, true, nil,
			func(st settings.Settings) float64 { return st.Pitch }, pitchSliderMax - pitchSliderMin, pitchSliderStep},
		{"equalizer", "/settings/playback", locales.EqualizerBandDB("1k"), true, false,
			func(st *settings.Settings) { st.Equalizer.Enabled, st.Equalizer.Simple = true, false },
			func(st settings.Settings) float64 { return st.Equalizer.Gains[5] }, 2 * settings.MaxGain, 0.5},
	} {
		t.Run(c.name, func(t *testing.T) {
			asDevice(t, "android", 393, 873)
			s := newTestShell(t)
			if c.name == "brightness" {
				pictureBehind(t, s, pictureFile(t, "wall.png", 0, color.RGBA{10, 80, 160, 255}), ui.Preferences{})
			}
			if c.set != nil {
				s.setPref(c.set)
			}
			tt := testerOf(t, s, 393, 873)
			tt.SetInsets(24, 0, 24, 0)
			if c.rtl {
				tt.SetDirection(ui.RightToLeft)
			}
			show(s, tt, c.path)
			settle(tt)
			reveal(tt, c.label)
			settle(tt)
			a, ok := tt.AccessByRole(ui.RoleSlider, c.label)
			if !ok {
				t.Fatalf("no slider: %q", tt.Texts())
			}
			bar := a.Bounds
			x, y := bar.X+bar.W/2, bar.Y+bar.H/2
			// at is where the finger is: along the slider, and off it.
			at := func(along, off float32) ui.Point {
				switch {
				case c.up:
					return pt(x+off, y-along)
				case c.rtl:
					return pt(x-along, y+off)
				}
				return pt(x+along, y+off)
			}
			long := bar.W
			if c.up {
				long = bar.H
			}
			tt.FingerDown(at(0, 0))
			tt.Advance(150 * time.Millisecond)
			start := math.NaN()
			for _, p := range [][2]float32{
				{12, 1}, {24, 2}, {36, 4}, {24, 8}, {12, 12}, {4, 14}, {0, 14}, {-4, 14}, {-12, 14}, {-24, 14}, {-36, 16},
				{-12, 18}, {0, 18}, {6, 18}, {30, 18},
				// On past slideHoldMost: no save takes the slider meanwhile.
				{12, 18}, {0, 16}, {-12, 18}, {-30, 20}, {-6, 18}, {6, 14}, {30, 18},
			} {
				tt.FingerMove(at(p[0], p[1]))
				if math.IsNaN(start) {
					// The slider's value under a finger still at its middle.
					start = c.value(s.set) - float64(p[0]/(long-20))*c.most
				}
				// Slow enough for the save that makes the page again.
				tt.Advance(300 * time.Millisecond)
				want := start + float64(p[0]/(long-20))*c.most
				if got := c.value(s.set); math.Abs(got-want) > c.step*1.01 {
					t.Errorf("the finger %+v along and %+v off: %v, want about %v", p[0], p[1], got, want)
				}
				if now, _ := tt.AccessByRole(ui.RoleSlider, c.label); now.Bounds != bar {
					t.Fatalf("the finger %+v along and %+v off: the slider went from %v to %v", p[0], p[1], bar, now.Bounds)
				}
			}
			held := c.value(s.set)
			tt.FingerUp(at(30, 18))
			settle(tt)
			if got := c.value(s.set); got != held {
				t.Errorf("let go at %v, it went to %v", held, got)
			}
			if s.slideHolds != 0 {
				t.Errorf("let go, %d sliders are held", s.slideHolds)
			}
			drain(s)
			if got := c.value(s.svc.Preferences.Get()); got != held {
				t.Errorf("let go at %v, %v is saved", held, got)
			}
		})
	}
}

// TestCancelledSliderStays takes the finger away from a slider it holds, as a
// second finger, a call or a gesture of the system does: the slider stays
// where the finger had it, and that is saved. It went to its end, the
// equalizer's to +12 dB.
func TestCancelledSliderStays(t *testing.T) {
	size := func(st settings.Settings) float64 { return st.FontScale }
	pitch := func(st settings.Settings) float64 { return st.Pitch }
	gain := func(st settings.Settings) float64 { return st.Equalizer.Gains[5] }
	balance := func(st settings.Settings) float64 { return float64(st.Equalizer.Balance) }
	along := [][2]float32{{12, 1}, {24, 2}, {30, 2}}
	// The box around the slider takes a finger that turns back so soon, on a
	// page that scrolls.
	box := [][2]float32{{6, 0}, {10, 1}, {14, 2}, {10, 5}, {4, 9}, {-10, 11}, {-30, 12}}
	for _, c := range []struct {
		name, path, label string
		up, rtl, computer bool
		// from is how far from the slider's middle the finger lands, and drag
		// where it goes from there, along the slider and off it.
		from  float32
		drag  [][2]float32
		value func(st settings.Settings) float64
	}{
		{name: "only pressed", path: "/settings/appearance", label: locales.AppearanceTextSize(), value: size},
		{name: "dragged", path: "/settings/appearance", label: locales.AppearanceTextSize(), drag: along, value: size},
		{name: "in the box", path: "/settings/playback", label: locales.PitchOfSongs(), drag: box, value: pitch},
		{name: "right to left", path: "/settings/playback", label: locales.PitchOfSongs(), rtl: true, drag: along, value: pitch},
		{name: "equalizer", path: "/settings/playback", label: locales.EqualizerBandDB("1k"), up: true, drag: along, value: gain},
		{name: "equalizer, in the box", path: "/settings/playback", label: locales.EqualizerBandDB("1k"), up: true, drag: box, value: gain},
		// Within its detent, where a jump away and back rests at the centre.
		{name: "balance", path: "/settings/playback", label: locales.EqualizerBalance(), from: 3, value: balance},
		{name: "a computer's touch screen", path: "/settings/appearance", label: locales.AppearanceTextSize(), computer: true, drag: along, value: size},
	} {
		t.Run(c.name, func(t *testing.T) {
			if !c.computer {
				asDevice(t, "android", 393, 873)
			}
			s := newTestShell(t)
			s.setPref(func(st *settings.Settings) { st.Equalizer.Enabled, st.Equalizer.Simple = true, false })
			tt := testerOf(t, s, 393, 873)
			if c.rtl {
				tt.SetDirection(ui.RightToLeft)
			}
			show(s, tt, c.path)
			settle(tt)
			reveal(tt, c.label)
			settle(tt)
			a, ok := tt.AccessByRole(ui.RoleSlider, c.label)
			if !ok {
				t.Fatalf("no slider: %q", tt.Texts())
			}
			at := func(along, off float32) ui.Point {
				x, y := a.Bounds.X+a.Bounds.W/2, a.Bounds.Y+a.Bounds.H/2
				if c.up {
					return pt(x+off, y-c.from-along)
				}
				return pt(x+c.from+along, y+off)
			}
			before := c.value(s.set)
			tt.FingerDown(at(0, 0))
			tt.Advance(120 * time.Millisecond)
			for _, p := range c.drag {
				tt.FingerMove(at(p[0], p[1]))
				tt.Advance(30 * time.Millisecond)
			}
			held := c.value(s.set)
			if held == before {
				t.Fatalf("the finger leaves the slider at %v", before)
			}
			tt.FingerCancel()
			settle(tt)
			tt.Advance(time.Second)
			drain(s)
			if got, saved := c.value(s.set), c.value(s.svc.Preferences.Get()); got != held || saved != held || s.slideHolds != 0 {
				t.Errorf("held at %v, the slider is at %v, and %v is saved, still held by %d", held, got, saved, s.slideHolds)
			}
		})
	}
}

// TestSliderHeldPastTheCorner drags a slider by the mouse to the window's very
// corner, where MyGo has a press that the system took, and lets go of it there:
// the slider is at its end, and that is saved.
func TestSliderHeldPastTheCorner(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1200, 800)
	show(s, tt, "/settings/appearance")
	settle(tt)
	reveal(tt, locales.AppearanceTextSize())
	settle(tt)
	a, ok := tt.AccessByRole(ui.RoleSlider, locales.AppearanceTextSize())
	if !ok {
		t.Fatalf("no slider: %q", tt.Texts())
	}
	tt.Press(pt(a.Bounds.X+a.Bounds.W/2, a.Bounds.Y+a.Bounds.H/2), 0)
	tt.MoveTo(pt(0, 0))
	tt.Release(pt(0, 0))
	settle(tt)
	tt.Advance(time.Second)
	drain(s)
	if got, saved := s.set.FontScale, s.svc.Preferences.Get().FontScale; got != 0.85 || saved != 0.85 {
		t.Errorf("let go of at the corner, the text size is %v, and %v is saved, want 0.85", got, saved)
	}
}

// TestCancelledVolumeStays takes the finger away from the volume of a tablet's
// player, and of an iPad's mini player: neither goes through another volume,
// as a volume of 0 is silence.
func TestCancelledVolumeStays(t *testing.T) {
	for _, c := range []struct {
		name string
		goos string
		view func(t *testing.T, s *shell) *ui.Tester
	}{
		{"a tablet's player", "android", func(t *testing.T, s *shell) *ui.Tester { return testerOf(t, s, 1280, 820) }},
		{"an iPad's mini player", "ios", func(t *testing.T, s *shell) *ui.Tester {
			mini := newTester(t, s, s.miniView, miniWidth, miniHeight)
			mini.Frame()
			// A finger on the button shows the slider.
			b, ok := mini.Find("Mute")
			if !ok {
				t.Fatalf("no mute button: %q", mini.Texts())
			}
			mini.FingerDown(pt(b.X+b.W/2, b.Y+b.H/2))
			mini.Advance(50 * time.Millisecond)
			mini.FingerUp(pt(b.X+b.W/2, b.Y+b.H/2))
			mini.Advance(100 * time.Millisecond)
			return mini
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			asDevice(t, c.goos, 1280, 820)
			s := newTestShell(t)
			s.p.PlayTracks(testTracks, 0)
			s.p.SetVolume(0.5)
			s.settle(t, func(st player.State) bool { return st.Playing && st.Volume == 0.5 })
			tt := c.view(t, s)
			var bar ui.Rect
			for _, name := range []string{locales.PlayerVolume(), locales.VolumeCurveGroup()} {
				if a, ok := tt.AccessByRole(ui.RoleSlider, name); ok {
					bar = a.Bounds
				}
			}
			if bar.W == 0 {
				t.Fatalf("no volume slider: %q", tt.Texts())
			}
			tt.FingerDown(pt(bar.X+bar.W*0.7, bar.Y+bar.H/2))
			tt.Advance(100 * time.Millisecond)
			s.p.Await()
			held := s.p.State().Volume
			if held <= 0.5 {
				t.Fatalf("the finger leaves the volume at %v", held)
			}
			var mu sync.Mutex
			var heard []float64
			stop := s.p.Subscribe(func(player.Event) {
				mu.Lock()
				defer mu.Unlock()
				if v := s.p.State().Volume; v != held {
					heard = append(heard, v)
				}
			})
			defer stop()
			tt.FingerCancel()
			settle(tt)
			s.p.Await()
			mu.Lock()
			defer mu.Unlock()
			if got := s.p.State().Volume; got != held || len(heard) > 0 {
				t.Errorf("held at %v, the volume is %v, by way of %v", held, got, heard)
			}
		})
	}
}

// TestFingerScrollsFromSlider scrolls the settings by a finger that goes
// up from a slider at first.
func TestFingerScrollsFromSlider(t *testing.T) {
	asDevice(t, "android", 393, 873)
	s := newTestShell(t)
	tt := testerOf(t, s, 393, 873)
	tt.SetInsets(24, 0, 24, 0)
	show(s, tt, "/settings/appearance")
	settle(tt)
	label := locales.AppearanceTextSize()
	reveal(tt, label)
	settle(tt)
	a, ok := tt.AccessByRole(ui.RoleSlider, label)
	if !ok {
		t.Fatalf("no slider: %q", tt.Texts())
	}
	x, y := a.Bounds.X+a.Bounds.W*0.8, a.Bounds.Y+a.Bounds.H/2
	fingerSwipe(tt, x, y, x+10, y-200)
	if now, _ := tt.AccessByRole(ui.RoleSlider, label); now.Bounds.Y > a.Bounds.Y-100 {
		t.Errorf("a swipe up from the slider took it from %v to %v", a.Bounds.Y, now.Bounds.Y)
	}
}

// shortDrags are the ways of a finger, along and off a slider, that MyGo alone
// gives to the page under it, where that scrolls: it turns back, or slopes,
// before it went 16 DIPs along, and twice as far as off.
var shortDrags = map[string][][2]float32{
	"turned back soon": {{6, 0}, {10, 1}, {14, 2}, {10, 5}, {4, 9}, {0, 10}, {-10, 11}, {-40, 12}},
	"at a slope":       {{5, 3}, {9, 6}, {14, 10}, {22, 15}, {40, 20}, {60, 22}},
	"off it soon":      {{6, 0}, {12, 1}, {13, 5}, {13, 9}, {13, 12}, {30, 12}},
}

// TestFingerKeepsSliderShort is TestFingerKeepsSlider of short and sloping
// drags, as a thumb sets a slider by a little.
func TestFingerKeepsSliderShort(t *testing.T) {
	for name, path := range shortDrags {
		t.Run(name, func(t *testing.T) {
			asDevice(t, "android", 393, 873)
			s := newTestShell(t)
			tt := testerOf(t, s, 393, 873)
			tt.SetInsets(24, 0, 24, 0)
			show(s, tt, "/settings/playback")
			settle(tt)
			label := locales.PitchOfSongs()
			reveal(tt, label)
			settle(tt)
			a, ok := tt.AccessByRole(ui.RoleSlider, label)
			if !ok {
				t.Fatalf("no slider: %q", tt.Texts())
			}
			bar := a.Bounds
			x, y := bar.X+bar.W/2, bar.Y+bar.H/2
			tt.FingerDown(pt(x, y))
			tt.Advance(120 * time.Millisecond)
			for _, p := range path {
				tt.FingerMove(pt(x+p[0], y+p[1]))
				tt.Advance(30 * time.Millisecond)
				want := float64(p[0]/(bar.W-20)) * (pitchSliderMax - pitchSliderMin)
				if got := s.set.Pitch; math.Abs(got-want) > pitchSliderStep*1.01 {
					t.Errorf("the finger %+v along and %+v off: %v, want about %v", p[0], p[1], got, want)
				}
				if now, _ := tt.AccessByRole(ui.RoleSlider, label); now.Bounds != bar || s.slideHolds == 0 {
					t.Fatalf("the finger %+v along and %+v off: the slider went from %v to %v, held by %d", p[0], p[1], bar, now.Bounds, s.slideHolds)
				}
			}
			last := path[len(path)-1]
			tt.FingerUp(pt(x+last[0], y+last[1]))
			settle(tt)
		})
	}
}

// TestFingerSliderLocks locks the speed's slider while a finger drags it
// below its line, as a live stream that starts does: it goes back to the
// speed set, and the finger sets none.
func TestFingerSliderLocks(t *testing.T) {
	asDevice(t, "android", 393, 873)
	s := newTestShell(t)
	locked := ui.NewSignal(false)
	tt := newTester(t, s, func() {
		speed := ui.NewSignal(s.prefs.Peek().SongSpeed)
		s.speedChoices(ui.NewSignal(true), speed, locales.SpeedOfSongs, locked.Get)
	}, 393, 600)
	tt.Frame()
	bar := func() ui.AccessInfo {
		a, ok := tt.AccessByRole(ui.RoleSlider, locales.SpeedOfSongs())
		if !ok {
			t.Fatalf("no slider: %q", tt.Texts())
		}
		return a
	}
	b := bar().Bounds
	x, y := b.X+b.W/2, b.Y+b.H/2
	tt.FingerDown(pt(x, y))
	for _, p := range [][2]float32{{15, 1}, {30, 4}, {4, 18}, {-20, 24}} {
		tt.FingerMove(pt(x+p[0], y+p[1]))
		tt.Advance(100 * time.Millisecond)
	}
	set, at := s.set.SongSpeed, bar().Now
	if set >= 1.5 || math.Abs(at-set) > 0.001 {
		t.Fatalf("dragged, the speed is %v, and the slider at %v", set, at)
	}
	drain(s)
	locked.Set(true)
	tt.Frame()
	for _, dx := range []float32{-40, -70} {
		tt.FingerMove(pt(x+dx, y+24))
		tt.Advance(100 * time.Millisecond)
	}
	tt.FingerUp(pt(x-70, y+24))
	settle(tt)
	if got := s.set.SongSpeed; got != set {
		t.Errorf("locked at %v, the finger set %v", set, got)
	}
	if got := bar().Now; math.Abs(got-set) > 0.001 {
		t.Errorf("locked at %v, the slider rests at %v", set, got)
	}
}

// TestHeldSliderKeepsRowsLate makes the rows again as a slider that saves
// nothing is let go, as a tablet's volume, where the picture behind the app
// changed while a finger held it (touchFreed).
func TestHeldSliderKeepsRowsLate(t *testing.T) {
	s := newTestShell(t)
	var hold func(down bool)
	tt := newTester(t, s, func() { hold = s.slideHold() }, 393, 600)
	tt.Frame()
	hold(true)
	was := s.viewVer.Peek()
	s.ownChanged()
	if got := s.viewVer.Peek(); got != was {
		t.Error("the rows were made again under the hand")
	}
	hold(false)
	if got := s.viewVer.Peek(); got == was {
		t.Error("let go, the rows stay as they were")
	}
	hold(true)
	was = s.viewVer.Peek()
	hold(false)
	if got := s.viewVer.Peek(); got != was {
		t.Error("the rows were made again for nothing")
	}
}

// TestLikeKeepsHeldSlider likes a track while a finger drags a slider of
// the settings: the rows stay under the finger, and are made again as it
// lifts (#1584).
func TestLikeKeepsHeldSlider(t *testing.T) {
	asDevice(t, "android", 393, 873)
	s := newTestShell(t)
	stop := s.followLibrary()
	defer stop()
	tt := testerOf(t, s, 393, 873)
	tt.SetInsets(24, 0, 24, 0)
	show(s, tt, "/settings/playback")
	settle(tt)
	label := locales.PitchOfSongs()
	reveal(tt, label)
	settle(tt)
	a, ok := tt.AccessByRole(ui.RoleSlider, label)
	if !ok {
		t.Fatalf("no slider: %q", tt.Texts())
	}
	bar := a.Bounds
	x, y := bar.X+bar.W/2, bar.Y+bar.H/2
	tt.FingerDown(pt(x, y))
	for _, dx := range []float32{12, 24} {
		tt.FingerMove(pt(x+dx, y))
		tt.Advance(50 * time.Millisecond)
	}
	was, at := s.viewVer.Peek(), s.set.Pitch
	if err := s.svc.Collection.SetLiked(context.Background(), testTracks[0], true); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(5 * time.Second); !s.slideTouch && s.viewVer.Peek() == was; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the window wasn't told of the like")
		}
		drain(s)
		tt.Frame()
	}
	if s.viewVer.Peek() != was {
		t.Error("the rows were made again under the finger")
	}
	tt.FingerMove(pt(x-60, y))
	tt.Advance(50 * time.Millisecond)
	if got := s.set.Pitch; got >= at {
		t.Errorf("after the like, the finger dragged the pitch from %v to %v", at, got)
	}
	tt.FingerUp(pt(x-60, y))
	settle(tt)
	drain(s)
	if s.viewVer.Peek() == was {
		t.Error("let go, the rows stay as they were")
	}
}

// TestSlideAt has a slide tell the value under a finger as MyGo's sliders
// do: on its steps, at its ends past them, and to the decimals of its step.
func TestSlideAt(t *testing.T) {
	speed := slide{lo: 0.2, hi: 3, step: 0.01, pad: 10}
	for _, c := range []struct {
		o     slide
		along float32
		want  float64
	}{
		{speed, -5, 0.2}, {speed, 10, 0.2}, {speed, 107, 1.56}, {speed, 110, 1.6}, {speed, 210, 3}, {speed, 300, 3},
		{slide{hi: 1, pad: 10}, 60, 0.25},
		{slide{lo: -12, hi: 12, step: 0.5, pad: 10}, 111, 0},
		// No step ends at its end.
		{slide{hi: 10, step: 4, pad: 10}, 210, 8},
	} {
		if got := c.o.at(c.along, 220); math.Abs(got-c.want) > 1e-7 || c.o.step > 0 && got != c.want {
			t.Errorf("%+v at %v: %v, want %v", c.o, c.along, got, c.want)
		}
	}
}
