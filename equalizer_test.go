package main

import (
	"image/color"
	"testing"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestEqualizerNote says the equalizer and the sound effects work only on
// what MixMusic plays itself, not on a cast device, and sends Spotify to
// the system's equalizer, linking Spotify's own note.
func TestEqualizerNote(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, "/settings/playback")
	for _, want := range []string{"work only on what MixMusic plays itself", "don't reach a cast device", "use a system-wide equalizer", "Spotify notes"} {
		if !tt.HasText(want) {
			t.Errorf("the equalizer doesn't say %q", want)
		}
	}
}

// TestEqualizerPreset names the preset of the bands, and Custom once they
// are the user's own, as after a slider moved: the box was empty.
func TestEqualizerPreset(t *testing.T) {
	for _, c := range []struct{ preset, shows string }{
		{"treble", "Treble boost"},
		{"custom", "Custom"},
		{"gone", "Custom"},
	} {
		s := newTestShell(t)
		s.setPref(func(st *settings.Settings) { st.Equalizer.Preset = c.preset })
		tt := testerOf(t, s, 1280, 2400)
		show(s, tt, "/settings/playback")
		if !tt.HasText(c.shows) {
			t.Errorf("with the preset %q, the box doesn't show %q", c.preset, c.shows)
		}
	}
}

// TestEqualizerSliders draws each band's slider, which SliderBase leaves to
// its caller: a flat band shows its track and knob, and the accent fills
// up from the middle for a boost, down for a cut.
func TestEqualizerSliders(t *testing.T) {
	s := newTestShell(t)
	s.setPref(func(st *settings.Settings) {
		st.Equalizer.Enabled = true
		st.Equalizer.Gains = make([]float64, len(settings.Bands))
		st.Equalizer.Gains[1], st.Equalizer.Gains[2] = 12, -12
	}) // 64 Hz up, 125 Hz down
	// Tall enough for the sliders to show whole above the player bar,
	// under the groups of Playback before them.
	tt := testerOf(t, s, 1280, 4000)
	show(s, tt, "/settings/playback")
	// The group comes into view, under the rows of Sound and the groups
	// of Playback before it.
	s.find.reveal = locales.EqualizerTitle()
	tt.Frame()
	img := tt.Image()
	near := func(c color.Color, want color.NRGBA) bool {
		r, g, b, _ := c.RGBA()
		d := func(x uint32, y uint8) bool { return int(x>>8)-int(y) <= 8 && int(y)-int(x>>8) <= 8 }
		return d(r, want.R) && d(g, want.G) && d(b, want.B)
	}
	for _, c := range []struct {
		label string
		gain  float64
	}{{"32 dB", 0}, {"64 dB", 12}, {"125 dB", -12}} {
		r, ok := tt.Find(c.label)
		if !ok {
			t.Fatalf("no slider %q: %q", c.label, tt.Texts())
		}
		mid := r.Y + r.H/2
		drawn, above, below := 0, 0, 0
		for y := int(r.Y); y < int(r.Y+r.H); y++ {
			for x := int(r.X); x < int(r.X+r.W); x++ {
				px := img.At(x, y)
				if !near(px, nrgba(s.lk.bg)) {
					drawn++
				}
				if near(px, nrgba(s.lk.accent)) {
					if float32(y) < mid {
						above++
					} else {
						below++
					}
				}
			}
		}
		switch {
		case drawn == 0:
			t.Errorf("%s: the slider draws nothing", c.label)
		case c.gain > 0 && (above == 0 || below > above/10):
			t.Errorf("%s at %+.0f: the accent fills %d pixels above the middle, %d below", c.label, c.gain, above, below)
		case c.gain < 0 && (below == 0 || above > below/10):
			t.Errorf("%s at %+.0f: the accent fills %d pixels above the middle, %d below", c.label, c.gain, above, below)
		}
	}
}
