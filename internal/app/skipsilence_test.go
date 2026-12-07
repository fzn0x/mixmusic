package app

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// TestSilenceOfTheSettings has the engine pass over the silences Skip
// silence says, everywhere or at the ends only, and none while this
// computer follows the host of a room, whose guests keep every sample
// (#552).
func TestSilenceOfTheSettings(t *testing.T) {
	a := &App{}
	s := settings.Default()
	for _, c := range []struct {
		on, ends bool
		want     audio.Silence
	}{
		{false, false, audio.SilenceKept},
		{false, true, audio.SilenceKept},
		{true, false, audio.SilenceSkipped},
		{true, true, audio.SilenceAtEnds},
	} {
		s.SkipSilence, s.SkipSilenceEnds = c.on, c.ends
		if got := silenceOf(a.roomSettings(s)); got != c.want {
			t.Errorf("on %v, at the ends %v: %v, want %v", c.on, c.ends, got, c.want)
		}
	}
	a.room.following.Store(true)
	if got := silenceOf(a.roomSettings(s)); got != audio.SilenceKept {
		t.Errorf("following a host: %v", got)
	}
}

// TestFileSourceReadsAhead reads a file of the computer ahead of the
// engine's reads, apart from them.
func TestFileSourceReadsAhead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.wav")
	data := bytes.Repeat([]byte("0123456789"), 1000)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	src := newFileSource(f)
	defer src.Close()
	if _, err := src.Seek(5000, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	r, err := src.Ahead()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Seek(9000, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	if got, err := io.ReadAll(r); err != nil || !bytes.Equal(got, data[9000:]) {
		t.Errorf("ahead read %d bytes, %v", len(got), err)
	}
	r.Close()
	b := make([]byte, 10)
	if _, err := io.ReadFull(src, b); err != nil || !bytes.Equal(b, data[5000:5010]) {
		t.Errorf("the engine's read after: %q, %v", b, err)
	}
}
