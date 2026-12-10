package settings

import (
	"encoding/json"
	"testing"
	"time"
)

// TestAutomix has Automix off at first, its longest blend 8 bars, one of
// its choices, and its fade 6 seconds while Crossfade is at 0.
func TestAutomix(t *testing.T) {
	for _, c := range []struct {
		file      string
		automix   bool
		bars      int
		fadeAfter time.Duration
	}{
		{`{}`, false, 8, 0},
		{`{"crossfade":5}`, false, 8, 5 * time.Second},
		{`{"automix":true}`, true, 8, AutomixFade * time.Second},
		{`{"automix":true,"crossfade":3,"automixBars":32}`, true, 32, 3 * time.Second},
		{`{"automix":true,"automixBars":12}`, true, 8, AutomixFade * time.Second},
	} {
		s := Default()
		if err := json.Unmarshal([]byte(c.file), &s); err != nil {
			t.Fatal(err)
		}
		s = s.Clean()
		if s.Automix != c.automix || s.AutomixBars != c.bars || s.Fade() != c.fadeAfter {
			t.Errorf("%s: Automix %v of %d bars, a fade of %v", c.file, s.Automix, s.AutomixBars, s.Fade())
		}
	}
}

// TestAutomixKeys has Match keys off at first, and kept as set.
func TestAutomixKeys(t *testing.T) {
	for _, c := range []struct {
		file string
		want bool
	}{
		{`{}`, false},
		{`{"automix":true,"automixKeys":true}`, true},
		{`{"automixKeys":false}`, false},
	} {
		s := Default()
		if err := json.Unmarshal([]byte(c.file), &s); err != nil {
			t.Fatal(err)
		}
		if s = s.Clean(); s.AutomixKeys != c.want {
			t.Errorf("%s: Match keys %v, want %v", c.file, s.AutomixKeys, c.want)
		}
	}
}
