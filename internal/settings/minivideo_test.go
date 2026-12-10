package settings

import "testing"

// TestMiniVideo keeps the mini player's picture of music videos off in new
// installs and in the settings of earlier versions, which don't have the
// keys, its video window off, and the mini player on top, as it always was,
// until its pin lets it go (#685).
func TestMiniVideo(t *testing.T) {
	for _, c := range []struct {
		file              string
		video, window, on bool
	}{
		{`{}`, false, false, true},
		{`{"miniShape":"card"}`, false, false, true},
		{`{"miniVideo":true}`, true, false, true},
		{`{"miniVideo":true,"miniVideoWindow":true}`, true, true, true},
		{`{"miniOnTop":false}`, false, false, false},
		{`{"miniOnTop":true,"keepOnTop":false}`, false, false, true},
	} {
		s, err := Decode([]byte(c.file))
		if err != nil {
			t.Fatal(err)
		}
		got := s.Clean()
		if got.MiniVideo != c.video || got.MiniVideoWindow != c.window || got.MiniOnTop != c.on {
			t.Errorf("%s: video %v, window %v, on top %v; want %v, %v, %v", c.file,
				got.MiniVideo, got.MiniVideoWindow, got.MiniOnTop, c.video, c.window, c.on)
		}
	}
	if d := Default(); d.MiniVideo || d.MiniVideoWindow || !d.MiniOnTop {
		t.Errorf("a new install has the mini player's video %v, its window %v, and on top %v", d.MiniVideo, d.MiniVideoWindow, d.MiniOnTop)
	}
}
