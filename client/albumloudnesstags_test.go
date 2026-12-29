package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/tagwrite"
)

// TestAlbumWritesLoudnessTags offers Write ReplayGain tags in the menu of
// an album on this computer, and asks before it writes the tags of the
// album's files that can hold them, as a folder's menu does (#923). An
// album of Opus files gets R128's tags, which read back as its loudness:
// none is left to write.
func TestAlbumWritesLoudnessTags(t *testing.T) {
	s, music := computerShell(t, settings.LayoutTiles, "mix")
	data, err := os.ReadFile(filepath.Join("..", "ogg", "testdata", "tone.opus"))
	if err != nil {
		t.Fatal(err)
	}
	opus := filepath.Join(music, "Tones", "01 Tone.opus")
	if err := os.MkdirAll(filepath.Dir(opus), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(opus, data, 0o644); err != nil {
		t.Fatal(err)
	}
	tags := tagwrite.Tags{Title: "Tone", Artists: []string{"Test Tones"}, Album: "Tones"}
	if err := tagwrite.Write(opus, tags, tagwrite.Title|tagwrite.Artists|tagwrite.Album, tagwrite.Options{}); err != nil {
		t.Fatal(err)
	}
	waitScanned(t, s)
	var tones media.Album
	for _, tr := range s.svc.LocalFiles.Tracks() {
		if strings.Contains(tr.Title, "Tone") && tr.Album != nil {
			tones.ID = tr.Album.ID
		}
	}
	if tones.ID == "" {
		t.Fatalf("no album of the Opus file in %+v", s.svc.LocalFiles.Tracks())
	}
	tt := testerOf(t, s, 1280, 1400)
	show(s, tt, albumPath(tones.ID))
	until(t, s, tt, "the album", func() bool {
		_, ok := tt.Find("More")
		return ok
	})
	if !slices.Contains(moreMenu(t, tt), "Write ReplayGain tags") {
		t.Fatalf("the album's menu holds %q", tt.Menu())
	}
	if err := tt.ChooseMenuItem("Write ReplayGain tags"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Write ReplayGain tags?") {
		t.Fatalf("it didn't ask first: %q", tt.Texts())
	}
	if n := s.svc.LocalFiles.LoudnessTagsWantedOfAlbum(tones.ID); n != 1 {
		t.Errorf("%d songs want tags before it's said yes, not 1", n)
	}
	if err := tt.Click("Write tags"); err != nil {
		t.Fatal(err)
	}
	// The notice comes after the file is written and read again, on the
	// main thread: wait for it.
	for deadline := time.Now().Add(20 * time.Second); ; {
		drain(s)
		tt.Frame()
		if tt.HasText("Wrote ReplayGain tags into 1 song of Tones.") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no notice of the tags written in %q", tt.Texts())
		}
		time.Sleep(20 * time.Millisecond)
	}
	if n := s.svc.LocalFiles.LoudnessTagsWantedOfAlbum(tones.ID); n != 0 {
		t.Errorf("%d songs still want tags after they were written", n)
	}
}
