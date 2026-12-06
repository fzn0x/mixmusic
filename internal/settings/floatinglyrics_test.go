package settings

import "testing"

// TestFloatingLyrics has new installs and the settings of earlier versions
// keep the floating lyrics off and unlocked, with the next line, the
// words at 32 px, opaque, without a backdrop and in the accent; and puts
// sizes, opacities and colours out of their ranges back in them.
func TestFloatingLyrics(t *testing.T) {
	d := Default()
	if d.FloatingLyrics || d.FloatingLyricsLocked || !d.FloatingLyricsNext || d.FloatingLyricsSize != 32 ||
		d.FloatingLyricsOpacity != 100 || d.FloatingLyricsBackdrop != 0 || d.FloatingLyricsColor != "" {
		t.Errorf("a new install's floating lyrics: %+v", d.Desktop)
	}
	for _, c := range []struct {
		file                    string
		size, opacity, backdrop int
		color                   string
	}{
		{`{}`, 32, 100, 0, ""},
		{`{"floatingLyricsSize": 17, "floatingLyricsOpacity": 45, "floatingLyricsBackdrop": 34}`, 18, 50, 30, ""},
		{`{"floatingLyricsSize": 2, "floatingLyricsOpacity": 0, "floatingLyricsBackdrop": -20}`, 16, 40, 0, ""},
		{`{"floatingLyricsSize": 200, "floatingLyricsOpacity": 300, "floatingLyricsBackdrop": 101}`, 64, 100, 100, ""},
		{`{"floatingLyricsColor": "White"}`, 32, 100, 0, "white"},
		{`{"floatingLyricsColor": " #FF8800 "}`, 32, 100, 0, "#ff8800"},
		{`{"floatingLyricsColor": "orange"}`, 32, 100, 0, ""},
	} {
		s, err := Decode([]byte(c.file))
		if err != nil {
			t.Fatal(err)
		}
		s = s.Clean()
		if s.FloatingLyricsSize != c.size || s.FloatingLyricsOpacity != c.opacity || s.FloatingLyricsBackdrop != c.backdrop || s.FloatingLyricsColor != c.color {
			t.Errorf("%s: size %d, opacity %d, backdrop %d, colour %q", c.file, s.FloatingLyricsSize, s.FloatingLyricsOpacity, s.FloatingLyricsBackdrop, s.FloatingLyricsColor)
		}
	}
}
