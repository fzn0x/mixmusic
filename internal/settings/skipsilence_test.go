package settings

import (
	"encoding/json"
	"testing"
)

// TestSkipSilence has new installs and the settings of earlier versions
// play every silence, and Skip silence pass over them everywhere until
// the user chooses the start and end only (#552).
func TestSkipSilence(t *testing.T) {
	for _, c := range []struct {
		file    string
		on, end bool
	}{
		{`{}`, false, false},
		{`{"skipSilence":true}`, true, false},
		{`{"skipSilence":true,"skipSilenceEnds":true}`, true, true},
		{`{"skipSilenceEnds":true}`, false, true},
	} {
		s := Default()
		if err := json.Unmarshal([]byte(c.file), &s); err != nil {
			t.Fatal(err)
		}
		if s = s.Clean(); s.SkipSilence != c.on || s.SkipSilenceEnds != c.end {
			t.Errorf("%s: SkipSilence %v, SkipSilenceEnds %v", c.file, s.SkipSilence, s.SkipSilenceEnds)
		}
	}
}
