package settings

import (
	"encoding/json"
	"testing"
	"time"
)

// TestCrossfadeExact keeps the whole seconds of Crossfade in `crossfade`
// and the half second in `crossfadeExact`, from 0 to 30 seconds, and has
// the whole seconds win when they disagree, as after an older MixMusic
// changed them (#655).
func TestCrossfadeExact(t *testing.T) {
	for _, c := range []struct {
		file  string
		whole int
		secs  float64
		fade  time.Duration
	}{
		{`{}`, 0, 0, 0},
		{`{"crossfade":5}`, 5, 5, 5 * time.Second},
		{`{"crossfade":2,"crossfadeExact":2.5}`, 2, 2.5, 2500 * time.Millisecond},
		{`{"crossfade":0,"crossfadeExact":0.5}`, 0, 0.5, 500 * time.Millisecond},
		{`{"crossfade":30,"crossfadeExact":30}`, 30, 30, 30 * time.Second},
		// Changed by an older MixMusic: the whole seconds are the later word.
		{`{"crossfade":7,"crossfadeExact":2.5}`, 7, 7, 7 * time.Second},
		{`{"crossfade":0,"crossfadeExact":2.5}`, 0, 0, 0},
		// Out of range, or not a half second.
		{`{"crossfade":99,"crossfadeExact":99}`, 30, 30, 30 * time.Second},
		{`{"crossfade":2,"crossfadeExact":2.3}`, 2, 2.5, 2500 * time.Millisecond},
		{`{"crossfade":-1,"crossfadeExact":-1}`, 0, 0, 0},
	} {
		s := Default()
		if err := json.Unmarshal([]byte(c.file), &s); err != nil {
			t.Fatal(err)
		}
		s = s.Clean()
		if s.Crossfade != c.whole || s.CrossfadeExact != c.secs || s.Fade() != c.fade {
			t.Errorf("%s: crossfade %d, exact %v, a fade of %v; want %d, %v, %v", c.file, s.Crossfade, s.CrossfadeExact, s.Fade(), c.whole, c.secs, c.fade)
		}
	}
}

// TestSetCrossfade writes both keys, so that a file an older MixMusic
// reads has the whole seconds.
func TestSetCrossfade(t *testing.T) {
	for secs, want := range map[float64][2]float64{0: {0, 0}, 0.4: {0, 0.5}, 2.5: {2, 2.5}, 12: {12, 12}, 29.5: {29, 29.5}, 31: {30, 30}} {
		var p Playback
		p.SetCrossfade(secs)
		if float64(p.Crossfade) != want[0] || p.CrossfadeExact != want[1] {
			t.Errorf("SetCrossfade(%v) = %d, %v; want %v", secs, p.Crossfade, p.CrossfadeExact, want)
		}
		if got := p.CrossfadeSecs(); got != want[1] {
			t.Errorf("CrossfadeSecs after SetCrossfade(%v) = %v", secs, got)
		}
	}
}

// TestCrossfadeFileOfBefore has an older file, with no crossfadeExact,
// read as its whole seconds, and the file written have both keys.
func TestCrossfadeFileOfBefore(t *testing.T) {
	s := Default()
	s.SetCrossfade(2.5)
	out, err := json.Marshal(s.Playback)
	if err != nil {
		t.Fatal(err)
	}
	var keys map[string]any
	if err := json.Unmarshal(out, &keys); err != nil {
		t.Fatal(err)
	}
	if keys["crossfade"] != float64(2) || keys["crossfadeExact"] != 2.5 {
		t.Errorf("crossfade %v, crossfadeExact %v", keys["crossfade"], keys["crossfadeExact"])
	}
}

// TestLoudnessLevel has Even loudness at -14 LKFS at first, and one of
// its choices.
func TestLoudnessLevel(t *testing.T) {
	for file, want := range map[string]int{
		`{}`:                      -14,
		`{"loudnessLevel":-20}`:   -20,
		`{"loudnessLevel":-11}`:   -11,
		`{"loudnessLevel":-7}`:    -7,
		`{"loudnessLevel":-9}`:    -14,
		`{"loudnessLevel":0}`:     -14,
		`{"loudnessLevel":-14}`:   -14,
		`{"loudnessLevel":-1000}`: -14,
	} {
		s := Default()
		if err := json.Unmarshal([]byte(file), &s); err != nil {
			t.Fatal(err)
		}
		if got := s.Clean().LoudnessLevel; got != want {
			t.Errorf("%s: level %d, want %d", file, got, want)
		}
	}
}
