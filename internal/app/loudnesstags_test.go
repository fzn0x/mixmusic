package app

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/fzn0x/mixmusic/internal/localfiles"
)

// TestWriteLoudnessTags writes MixMusic's measures into the tags of the
// songs of a folder whose tags tell no loudness, as its menu asks: an
// Opus file's as R128's, which read back as the file's loudness; a WAV
// file's tags aren't written, nor are those of files too short to have
// a loudness.
func TestWriteLoudnessTags(t *testing.T) {
	a, music := localApp(t)
	sineWAV(t, filepath.Join(music, "Shore", "03 Tone.wav"), 2, -24, 3)
	opusData, err := os.ReadFile(filepath.Join("..", "..", "ogg", "testdata", "tone.opus"))
	if err != nil {
		t.Fatal(err)
	}
	opus := filepath.Join(music, "Shore", "05 Tone.opus")
	if err := os.WriteFile(opus, opusData, 0o644); err != nil {
		t.Fatal(err)
	}
	a.apply(a.settings.Get())
	scanned(t, a)
	lf := &LocalFiles{a}
	folder := localfiles.FolderID(filepath.Join(music, "Shore"))
	if n := lf.LoudnessTagsWanted(folder); n != 4 {
		t.Errorf("%d songs of the folder want tags of loudness, not its 4", n)
	}
	// Not measured yet, they're measured first.
	if n, err := lf.WriteLoudnessTags(folder, nil); n != 1 || err == nil {
		t.Errorf("wrote the tags of loudness of %d files, %v; want of the Opus file alone", n, err)
	}
	m, ok := a.localFiles.Loudness(opus)
	if e, ok2 := a.localFiles.Entry(opus); !ok || !ok2 || e.Gain == nil || e.Gain.Kind != localfiles.FromR128 ||
		m.From != localfiles.FromR128 || math.Abs(*e.Gain.Track-m.Track) > 1e-9 || m.Track > -3 || m.Track < -70 {
		t.Errorf("the Opus file's tags read back as %+v, its loudness %+v", e.Gain, m)
	}
	if n := lf.LoudnessTagsWanted(folder); n != 3 {
		t.Errorf("%d songs want tags of loudness once written", n)
	}
}
