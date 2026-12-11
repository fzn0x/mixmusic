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
	data, err := os.ReadFile(filepath.Join("ogg", "testdata", "tone.opus"))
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
	s.settle(t, nil)
	tt.Frame()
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
	for deadline := time.Now().Add(20 * time.Second); s.svc.LocalFiles.LoudnessTagsWantedOfAlbum(tones.ID) != 0; {
		if time.Now().After(deadline) {
			t.Fatal("the album's file wasn't written")
		}
		s.drain()
		time.Sleep(20 * time.Millisecond)
	}
	s.drain()
	tt.Frame()
	if !tt.HasText("Wrote ReplayGain tags into 1 song of Tones.") {
		t.Errorf("no toast of the tags written in %q", tt.Texts())
	}
}
