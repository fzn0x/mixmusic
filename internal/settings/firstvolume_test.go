package settings

import "testing"

// TestFirstVolume starts a phone, a tablet and a TV at full volume, which
// their own buttons turn down, in a new install and in one that kept the
// first volume of earlier versions, 3.9 dB down; a volume the user chose
// stays, and so does a computer's (#1811).
func TestFirstVolume(t *testing.T) {
	for _, c := range []struct {
		goos      string
		first     float64
		kept, now float64
	}{
		{"android", 1, 0.8, 1},
		{"ios", 1, 0.8, 1},
		{"android", 1, 0.5, 0.5},
		{"ios", 1, 0, 0},
		{"android", 1, 1, 1},
		{"windows", 0.8, 0.8, 0.8},
		{"darwin", 0.8, 0.5, 0.5},
		{"linux", 0.8, 1, 1},
	} {
		if got := firstVolume(c.goos); got != c.first {
			t.Errorf("a new install on %s plays at %v, want %v", c.goos, got, c.first)
		}
		if got := volumeOn(c.goos, c.kept); got != c.now {
			t.Errorf("on %s, a volume kept as %v is %v, want %v", c.goos, c.kept, got, c.now)
		}
	}
	// What the app reads and starts from, on each.
	defer func(was string) { system = was }(system)
	for goos, want := range map[string]float64{"android": 1, "ios": 1, "windows": 0.8, "darwin": 0.8, "linux": 0.8} {
		system = goos
		s, err := Decode([]byte(`{"volume": 0.8}`))
		if err != nil {
			t.Fatal(err)
		}
		if s.Volume != want {
			t.Errorf("on %s, settings.json with the first volume of 0.5.16 reads %v, want %v", goos, s.Volume, want)
		}
		if s, err = Decode([]byte(`{}`)); err != nil || s.Volume != want || Default().Volume != want {
			t.Errorf("on %s, a new install plays at %v, or %v without settings.json (%v), want %v", goos, s.Volume, Default().Volume, err, want)
		}
	}
}
