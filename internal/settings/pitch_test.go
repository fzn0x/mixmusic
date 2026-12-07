package settings

import (
	"encoding/json"
	"math"
	"testing"
)

// TestCleanPitch keeps a pitch of the steps, takes the nearest step for
// another, brings one out of range back into it, and plays songs at their
// own pitch in settings from before it, or with no pitch that is a number.
func TestCleanPitch(t *testing.T) {
	for _, c := range []struct{ in, want float64 }{
		{0, 0}, {2, 2}, {-12, -12}, {-24, -24}, {12, 12}, {-2.35, -2.35}, {0.05, 0.05},
		{1.234, 1.25}, {-0.02, 0}, {-30, -24}, {13, 12},
		{math.NaN(), 0}, {math.Inf(1), 0}, {math.Inf(-1), 0},
	} {
		if got := CleanPitch(c.in); got != c.want || math.Signbit(got) && got == 0 {
			t.Errorf("a pitch of %v reads as %v, want %v", c.in, got, c.want)
		}
	}
	// Every step reads as itself: 721 of them.
	steps := 0
	for k := -480; k <= 240; k++ {
		v := float64(k) / 20
		if got := CleanPitch(v); got != v {
			t.Errorf("the step %v reads as %v", v, got)
		}
		steps++
	}
	if steps != 721 {
		t.Errorf("%d steps", steps)
	}
}

// TestPitchSettings keep songs at their own pitch, and their speed from
// moving it, in a new install and in settings from before the pitch, and
// write the pitch as pitch and Keep the pitch as keepPitch.
func TestPitchSettings(t *testing.T) {
	if d := Default(); d.Pitch != 0 || !d.KeepPitch {
		t.Errorf("a new install plays songs %v semitones up, keeping the pitch %v", d.Pitch, d.KeepPitch)
	}
	for file, want := range map[string]Playback{
		`{}`:                                {Pitch: 0, KeepPitch: true},
		`{"pitch":-7}`:                      {Pitch: -7, KeepPitch: true},
		`{"pitch":3.333,"keepPitch":false}`: {Pitch: 3.35, KeepPitch: false},
		`{"pitch":99}`:                      {Pitch: 12, KeepPitch: true},
	} {
		s := Default()
		if err := json.Unmarshal([]byte(file), &s); err != nil {
			t.Fatal(err)
		}
		if got := s.Clean(); got.Pitch != want.Pitch || got.KeepPitch != want.KeepPitch {
			t.Errorf("%s: %v semitones, keeping the pitch %v; want %v and %v", file, got.Pitch, got.KeepPitch, want.Pitch, want.KeepPitch)
		}
	}
	s := Default()
	s.Pitch, s.KeepPitch = -2.35, false
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(b, &keys); err != nil {
		t.Fatal(err)
	}
	if p, k := string(keys["pitch"]), string(keys["keepPitch"]); p != "-2.35" || k != "false" {
		t.Errorf("the pitch writes as %s, Keep the pitch as %s", p, k)
	}
}
