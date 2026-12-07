package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
)

// cacheTrack puts the audio of t, a track of YouTube Music, in the offline
// cache of s, with the record the cache keeps of it.
func cacheTrack(t *testing.T, s *shell, tr media.Track) {
	t.Helper()
	_, video, err := media.ParseID(tr.ID)
	if err != nil {
		t.Fatal(err)
	}
	audio := s.svc.System.CacheFolder()
	if err := os.MkdirAll(audio, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(audio, video+".webm"), []byte("webm"), 0o644); err != nil {
		t.Fatal(err)
	}
	records := filepath.Join(filepath.Dir(s.svc.System.DefaultCacheFolder()), "offline-tracks")
	data, err := json.Marshal(map[string]any{"track": tr})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(records, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(records, video+".json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestCachedList lists the tracks of the offline cache in Library ›
// Downloads (#550), without downloads too, and Settings › Playback's
// Tracks kept shows them.
func TestCachedList(t *testing.T) {
	s := newTestShellOf(t, func(*app.Options) {})
	lanterns := testTrack("yt:lanternsaaa", "Paper Lanterns", "Ola Brine", "Harbour Lights", media.SourceYouTube)
	cacheTrack(t, s, lanterns)
	tt := testerOf(t, s, 1280, 1400)
	show(s, tt, "/library/downloads")
	until(t, s, tt, "the cache's list", func() bool { return tt.HasText("in the offline cache") && tt.HasText(lanterns.Title) })

	show(s, tt, "/settings/playback")
	click(t, s, tt, "Show the tracks the offline cache keeps")
	s.drain()
	tt.Frame()
	if got := s.router.Path(); got != "/library/downloads" {
		t.Errorf("Show opened %s", got)
	}
}
