package settings

import (
	"encoding/json"
	"testing"
)

// TestAutoplayPlays has new installs and the settings of earlier versions
// balance autoplay's songs, and keeps a choice, but one that isn't (#593).
func TestAutoplayPlays(t *testing.T) {
	for file, want := range map[string]AutoplayPlays{
		`{}`:                           AutoplayBalanced,
		`{"autoplayPlays":"familiar"}`: AutoplayFamiliar,
		`{"autoplayPlays":"discover"}`: AutoplayDiscover,
		`{"autoplayPlays":"loud"}`:     AutoplayBalanced,
		`{"autoplayPlays":""}`:         AutoplayBalanced,
	} {
		s := Default()
		if err := json.Unmarshal([]byte(file), &s); err != nil {
			t.Fatal(err)
		}
		if s = s.Clean(); s.AutoplayPlays != want {
			t.Errorf("%s: AutoplayPlays %q, not %q", file, s.AutoplayPlays, want)
		}
	}
}
