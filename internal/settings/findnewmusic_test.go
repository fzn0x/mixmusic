package settings

import (
	"encoding/json"
	"testing"
)

// TestFindNewMusic has new installs and the settings of earlier versions
// keep MixMusic from asking MusicBrainz and ListenBrainz (#669) until the
// user turns it on.
func TestFindNewMusic(t *testing.T) {
	for file, want := range map[string]bool{`{}`: false, `{"findNewMusic":true}`: true, `{"findNewMusic":false}`: false} {
		s := Default()
		if err := json.Unmarshal([]byte(file), &s); err != nil {
			t.Fatal(err)
		}
		if s = s.Clean(); s.FindNewMusic != want {
			t.Errorf("%s: FindNewMusic %v, not %v", file, s.FindNewMusic, want)
		}
	}
}
