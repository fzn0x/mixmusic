package main

import (
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

// keptEpisodes are episodes of real video IDs, which downloads keep files of.
var keptEpisodes = []media.Track{
	testEpisode("yt:eeeeeeeeeee", "Sleep and the brain", "2026-11-02", 8280000),
	testEpisode("yt:fffffffffff", "Light at night", "2025-12-29", 3600000),
	testEpisode("yt:ggggggggggg", "Why we dream", "2026-10-26", 2040000),
}

// TestDownloadedEpisodes lists the episodes downloaded in Library ›
// Podcasts, the newest first, which a sort by length or title reorders,
// and leaves them out of the downloads' songs (#683).
func TestDownloadedEpisodes(t *testing.T) {
	s, _ := newKeptShell(t, keptEpisodes...)
	tt := testerOf(t, s, 1280, 1600)
	show(s, tt, "/library/podcasts")
	if !tt.HasText("downloaded") {
		t.Fatalf("no Downloaded section: %q", tt.Texts())
	}
	var ys []float32
	for _, title := range []string{"Sleep and the brain", "Why we dream", "Light at night"} {
		r, ok := tt.Find(title)
		if !ok {
			t.Fatalf("%q isn't listed: %q", title, tt.Texts())
		}
		ys = append(ys, r.Y)
	}
	if !slices.IsSorted(ys) {
		t.Errorf("the episodes aren't newest first: %v", ys)
	}
	if got := s.downloadedEpisodes(); len(got) != 3 || got[0].Title != "Sleep and the brain" || got[2].Title != "Light at night" {
		t.Errorf("downloadedEpisodes = %v", got)
	}
	show(s, tt, "/library/downloads")
	if tt.HasText("Light at night") {
		t.Errorf("the downloads' songs list an episode: %q", tt.Texts())
	}
}

// TestDownloadEpisodesMenu offers Download episodes in a show's menu, for
// those the page lists that aren't downloaded, and none for Spotify's.
func TestDownloadEpisodesMenu(t *testing.T) {
	s := newPodcastShell(t)
	if n := len(s.episodesToDownload(testShow.Episodes)); n != 3 {
		t.Errorf("%d episodes to download, want 3", n)
	}
	spotify := testEpisode("sp:ep", "On Spotify", "2026-01-01", 1000)
	spotify.Source = media.SourceSpotify
	if n := len(s.episodesToDownload([]media.Track{spotify})); n != 0 {
		t.Errorf("a Spotify episode offers its download")
	}
	if s.downloadable(spotify) {
		t.Error("a Spotify episode downloads")
	}
}
