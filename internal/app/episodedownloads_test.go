package app

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/downloads"
	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/youtube"
)

// longEpisode is anEpisode with the ID of a video, as the downloads need.
var longEpisode = func() media.Track {
	t := anEpisode
	t.ID = "yt:episodeabcd"
	return t
}()

// longPage is detailsPage, whose times are of longEpisode.
var longPage = strings.ReplaceAll(detailsPage, "ep2", "episodeabcd")

// episodeApp is an app whose downloads, in the folder it returns, hold
// episodes of YouTube Music, and whose YouTube Music answers with answer.
func episodeApp(t *testing.T, answer http.HandlerFunc, fn ...func(*settings.Settings)) (*Catalog, *App, string) {
	t.Helper()
	c, _ := detailsCatalog(t, answer)
	a := c.a
	a.settings = testSettings(t, fn...)
	var err error
	if a.positions, err = library.OpenPositions(filepath.Join(t.TempDir(), "positions.json")); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "downloads")
	a.downloads = downloads.Open(dir, downloads.Options{Fetcher: webmFetcher{webmOf(t)}, Done: a.downloadDone})
	t.Cleanup(func() { a.downloads.Close() })
	return c, a, dir
}

// TestDownloadKeepsEpisodeDetails keeps an episode's details beside its
// download once it is done (#683), and reads them, with their chapters,
// before the network: offline, after a restart too.
func TestDownloadKeepsEpisodeDetails(t *testing.T) {
	c, a, dir := episodeApp(t, status(http.StatusOK, longPage))
	a.downloads.Add([]media.Track{longEpisode}, "best")
	a.downloads.Start()
	path := filepath.Join(dir, "audio", "episodeabcd.details.json")
	eventually(t, "the details kept", func() bool { _, err := os.Stat(path); return err == nil })
	a.downloads.Close()

	// The network is gone, and so is what the app held in memory.
	c.a.youtube = youtube.New()
	c.a.youtube.BaseURL = "http://127.0.0.1:1"
	c.a.episodeDetails = newMemo[media.EpisodeDetails](4)
	a.downloads = downloads.Open(dir, downloads.Options{Fetcher: webmFetcher{webmOf(t)}})
	t.Cleanup(func() { a.downloads.Close() })
	d, err := c.EpisodeDetails(context.Background(), longEpisode)
	if err != nil || len(d.Chapters) != 2 || d.Chapters[1] != (media.Chapter{AtMs: 570000, Title: "Dreams", Line: 2}) {
		t.Fatalf("after a restart, without the network: %+v, %v", d, err)
	}
	// It goes with the download.
	a.downloads.Remove(longEpisode.ID)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the details stayed with the download removed: %v", err)
	}
}

// played reports an episode at position of its length, as the player does.
func played(t media.Track, ms int) NowPlaying {
	return NowPlaying{Track: &t, Playing: true, PositionMs: ms, DurationMs: t.DurationMs}
}

// TestDeleteOncePlayed removes a downloaded episode once it counts as
// played and stops playing, in a private session too, which changes
// nothing for downloads; with the setting off, it stays (#683).
func TestDeleteOncePlayed(t *testing.T) {
	for _, tc := range []struct {
		name    string
		on      bool
		private bool
		gone    bool
	}{{"off", false, false, false}, {"on", true, false, true}, {"on in a private session", true, true, true}} {
		t.Run(tc.name, func(t *testing.T) {
			_, a, _ := episodeApp(t, status(http.StatusOK, longPage), func(s *settings.Settings) {
				s.DeletePlayedEpisodes, s.Private.On = tc.on, tc.private
			})
			a.downloads.Add([]media.Track{longEpisode}, "best")
			a.downloads.Start()
			eventually(t, "the download", func() bool { return a.downloads.State(longEpisode.ID).Kind == downloads.Done })
			// Heard partway: it stays.
			a.keepPlace(played(longEpisode, 600000))
			a.keepPlace(NowPlaying{})
			if a.downloads.State(longEpisode.ID).Kind != downloads.Done {
				t.Fatal("an episode left partway was removed")
			}
			// Heard to its end: it stays while it plays, and goes after.
			a.keepPlace(played(longEpisode, longEpisode.DurationMs-1000))
			if a.downloads.State(longEpisode.ID).Kind != downloads.Done {
				t.Fatal("the episode that plays was removed from under it")
			}
			a.keepPlace(NowPlaying{})
			time.Sleep(50 * time.Millisecond)
			if got := a.downloads.State(longEpisode.ID).Kind == downloads.None; got != tc.gone {
				t.Errorf("removed %v, want %v", got, tc.gone)
			}
		})
	}
}

// TestDeleteOncePlayedMarked removes an episode marked played, and keeps
// one marked not played again.
func TestDeleteOncePlayedMarked(t *testing.T) {
	_, a, _ := episodeApp(t, status(http.StatusOK, longPage), func(s *settings.Settings) { s.DeletePlayedEpisodes = true })
	col := &Collection{a: a}
	a.downloads.Add([]media.Track{longEpisode}, "best")
	a.downloads.Start()
	eventually(t, "the download", func() bool { return a.downloads.State(longEpisode.ID).Kind == downloads.Done })
	col.SetPlayed(longEpisode, true)
	col.SetPlayed(longEpisode, false)
	a.sweepHeard("")
	if a.downloads.State(longEpisode.ID).Kind != downloads.Done {
		t.Fatal("an episode marked played, then not, was removed")
	}
	col.SetPlayed(longEpisode, true)
	a.sweepHeard("")
	eventually(t, "the removal", func() bool { return a.downloads.State(longEpisode.ID).Kind == downloads.None })
}

// TestRemovePlayed removes the episodes played already, as the switch is
// turned on, but the one that plays.
func TestRemovePlayed(t *testing.T) {
	_, a, _ := episodeApp(t, status(http.StatusOK, longPage), func(s *settings.Settings) { s.DeletePlayedEpisodes = true })
	a.downloads.Add([]media.Track{longEpisode}, "best")
	a.downloads.Start()
	eventually(t, "the download", func() bool { return a.downloads.State(longEpisode.ID).Kind == downloads.Done })
	a.positions.SetPlayed(longEpisode, true)
	(&Downloads{a}).RemovePlayed()
	eventually(t, "the removal", func() bool { return a.downloads.State(longEpisode.ID).Kind == downloads.None })
}
