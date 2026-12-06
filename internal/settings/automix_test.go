package settings

import (
	"encoding/json"
	"testing"
)

// TestAutomix has Automix off at first, its longest blend 8 bars, one of
// its choices, and its fade 6 seconds while Crossfade is at 0.
func TestAutomix(t *testing.T) {
	for _, c := range []struct {
		file      string
		automix   bool
		bars      int
		fadeAfter int
	}{
		{`{}`, false, 8, 0},
		{`{"crossfade":5}`, false, 8, 5},
		{`{"automix":true}`, true, 8, AutomixFade},
		{`{"automix":true,"crossfade":3,"automixBars":32}`, true, 32, 3},
		{`{"automix":true,"automixBars":12}`, true, 8, AutomixFade},
	} {
		s := Default()
		if err := json.Unmarshal([]byte(c.file), &s); err != nil {
			t.Fatal(err)
		}
		s = s.Clean()
		if s.Automix != c.automix || s.AutomixBars != c.bars || s.FadeSeconds() != c.fadeAfter {
			t.Errorf("%s: Automix %v of %d bars, a fade of %d s", c.file, s.Automix, s.AutomixBars, s.FadeSeconds())
		}
	}
}
