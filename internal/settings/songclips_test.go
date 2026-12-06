package settings

import (
	"encoding/json"
	"testing"
)

// TestSongClips lets the plugins that give songs' clips loop them in new
// installs and in the settings of earlier versions, which lack the key,
// until the user turns them off (#635).
func TestSongClips(t *testing.T) {
	for _, c := range []struct {
		file string
		on   bool
	}{
		{`{}`, true},
		{`{"movingCovers":true}`, true},
		{`{"songClips":false}`, false},
		{`{"songClips":true}`, true},
	} {
		s := Default()
		if err := json.Unmarshal([]byte(c.file), &s); err != nil {
			t.Fatal(err)
		}
		if s = s.Clean(); s.SongClips != c.on {
			t.Errorf("%s: songs' clips %v, not %v", c.file, s.SongClips, c.on)
		}
	}
}
