package backup

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/fzn0x/mixmusic/internal/settings"
)

// TestPhoneKeepsItsVolume restores a computer's settings on a phone at the
// phone's own volume, as no slider there turns it up again, and a phone's
// on a computer at the computer's, as a phone's is full; a computer takes
// another computer's (#1811).
func TestPhoneKeepsItsVolume(t *testing.T) {
	defer func(was string) { runtimeGOOS = was }(runtimeGOOS)
	for _, c := range []struct {
		from, on string
		want     float64
	}{
		{"windows", "android", 0.7},
		{"darwin", "ios", 0.7},
		{"android", "android", 0.7},
		{"android", "windows", 0.7},
		{"ios", "darwin", 0.7},
		{"windows", "linux", 0.3},
	} {
		theirs, here := settings.Default(), t.TempDir()
		theirs.Volume, theirs.Theme = 0.3, "midnight"
		data := sourceData(t)
		if err := writeJSON(filepath.Join(data, "settings.json"), theirs); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "b.zip")
		if _, err := Write(path, source(data), Parts); err != nil {
			t.Fatal(err)
		}
		writeFiles(t, here, map[string]string{"settings.json": `{"volume": 0.7}`})
		runtimeGOOS = c.on
		b, err := Open(path, Work(here))
		if err != nil {
			t.Fatal(err)
		}
		b.Manifest.System = c.from
		err = b.Stage(here, Choice{Parts: []Part{Settings}})
		b.Close()
		if err != nil {
			t.Fatal(err)
		}
		if s := appliedSettings(t, here); s.Volume != c.want || s.Theme != "midnight" {
			t.Errorf("a backup of %s restored on %s plays at %v, want %v, with the theme %q", c.from, c.on, s.Volume, c.want, s.Theme)
		}
		os.RemoveAll(here)
	}
}
