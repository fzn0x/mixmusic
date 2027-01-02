package tags

import "testing"

// TestCueSheet reads the cue sheet a FLAC file holds in its CUESHEET
// comment, as it is, beside its other tags.
func TestCueSheet(t *testing.T) {
	const sheet = "PERFORMER \"Orin Vale\"\r\nFILE \"Long Shore.flac\" WAVE\r\n  TRACK 01 AUDIO\r\n    INDEX 01 00:00:00\r\n"
	got := read(t, flacFile([]byte{4}, vcomments("ALBUM=Long Shore", "cuesheet="+sheet)))
	if got.CueSheet != sheet || got.Album != "Long Shore" {
		t.Errorf("read %+v", got)
	}
	if got := read(t, flacFile([]byte{4}, vcomments("ALBUM=Long Shore"))); got.CueSheet != "" {
		t.Errorf("a file of no sheet holds %q", got.CueSheet)
	}
}
