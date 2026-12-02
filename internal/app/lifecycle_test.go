package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/store"
)

// TestSaveAsSuspended saves what waits to be saved as the system suspends
// MixMusic, as a phone's app goes to the background (#886): the queue, and
// what the windows hold back. MixMusic goes on, so it still follows
// settings.json, and makes no backup of a quit; the quit then does both.
func TestSaveAsSuspended(t *testing.T) {
	a := fileApp(t, `{"backupEvery": "quit", "backupKeep": 1, "notifications": false, "discordPresence": false}`)
	a.opts.BackupsDir = t.TempDir()
	stopped := 0
	a.stopWatch = func() { stopped++ }
	var err error
	if a.queue, err = store.Open(filepath.Join(a.opts.DataDir, "queue.json"), player.Saved{}); err != nil {
		t.Fatal(err)
	}
	stream := &quietStream{}
	p := player.New(offlineServices{playerServices{a}}, stream, connectDevice{a}, player.Saved{})
	stream.p.Store(p)
	a.goPlayer.Store(p)
	// The app's Close waits for the queue's write, which the player's
	// doesn't, before the data folder goes.
	t.Cleanup(func() {
		p.Close()
		a.Close()
	})
	windows := 0
	defer a.OnFlush(func() { windows++ })()

	track := func(id string) media.Track {
		return media.Track{ID: "yt:" + id, Source: media.SourceYouTube, Title: id, DurationMs: 200000}
	}
	until := func(what string, ok func(player.State) bool) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); !ok(p.State()); time.Sleep(time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("%s didn't happen: %+v", what, p.State())
			}
		}
	}
	p.PlayTracks([]media.Track{track("a"), track("b")}, 0)
	until("a playing", func(s player.State) bool { return s.Playing })
	p.Enqueue([]media.Track{track("c")})
	until("c queued", func(s player.State) bool { return len(s.Queue) == 3 })

	a.save()
	q, err := store.Open(filepath.Join(a.opts.DataDir, "queue.json"), player.Saved{})
	if err != nil {
		t.Fatal(err)
	}
	if got := q.Get(); len(got.Tracks) != 3 {
		t.Errorf("suspended, queue.json keeps %d tracks, want 3", len(got.Tracks))
	}
	if windows != 1 {
		t.Errorf("suspended, the windows' savers ran %d times, want once", windows)
	}
	if stopped != 0 {
		t.Error("suspended, MixMusic stopped following settings.json")
	}
	if got := backupsIn(t, a.opts.BackupsDir); len(got) != 0 {
		t.Errorf("suspended, a quit's backup was made: %q", got)
	}

	a.flush()
	if stopped != 1 {
		t.Errorf("quitting stopped following settings.json %d times, want once", stopped)
	}
	if got := backupsIn(t, a.opts.BackupsDir); len(got) != 1 {
		t.Errorf("quitting made the backups %q, want one", got)
	}
}
