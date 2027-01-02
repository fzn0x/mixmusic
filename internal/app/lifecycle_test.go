package app

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/cast/casttest"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/remote"
	"github.com/fzn0x/mixmusic/internal/remote/remotetest"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/store"
)

// TestSaveAsSuspended saves what waits to be saved as the system suspends
// MixMusic, as a phone's app goes to the background (#886): the queue, and
// what the windows hold back. MixMusic goes on, so it still follows
// settings.json, makes no backup of a quit, and ends nothing that runs; the
// quit then does all three.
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
	ended := 0
	defer a.OnQuit(func() { ended += 10*windows + 1 })()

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

	a.Save()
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
	if ended != 0 {
		t.Error("suspended, MixMusic ended what runs")
	}
	if got := backupsIn(t, a.opts.BackupsDir); len(got) != 0 {
		t.Errorf("suspended, a quit's backup was made: %q", got)
	}

	a.flush()
	if stopped != 1 {
		t.Errorf("quitting stopped following settings.json %d times, want once", stopped)
	}
	// The windows' savers ran once before, and not yet again.
	if ended != 11 {
		t.Errorf("quitting ended what runs %d, want 11: once, before anything is saved", ended)
	}
	if got := backupsIn(t, a.opts.BackupsDir); len(got) != 1 {
		t.Errorf("quitting made the backups %q, want one", got)
	}
}

// TestSuspendEndsNothing suspends a computer that remote control, AI
// assistants and a cast run on, as its sleep does, and a phone that casts, as
// its app goes to the background: all run on, until MixMusic quits.
func TestSuspendEndsNothing(t *testing.T) {
	was := onPhone
	t.Cleanup(func() { onPhone = was })
	for _, phone := range []bool{false, true} {
		onPhone = phone
		dev := casttest.New(t)
		a, p, _ := newCastApp(t, casttest.NewResponder(t, dev.Entry()))
		if !phone {
			id, err := remote.NewIdentity()
			if err != nil {
				t.Fatal(err)
			}
			a.opts.Remote = &RemoteOptions{Discovery: remotetest.New(), Listen: remotetest.Listen, Identity: id, Name: "Desk", Timing: fastRemote}
			t.Cleanup(a.closeRemote)
			t.Cleanup(a.stopAssistants)
			if err := (&Remote{a}).SetOn(true); err != nil {
				t.Fatal(err)
			}
			if _, err := (&Preferences{a}).Update(func(s *settings.Settings) { s.AssistantControl = true }); err != nil {
				t.Fatal(err)
			}
		}
		a.browseCast()
		p.PlayTracks([]media.Track{castTrack("aaaaaaaaaaa")}, 0)
		waitPlayer(t, p, "a on this device", func(s player.State) bool { return s.Playing && !s.Loading })
		svc := &Player{a}
		if err := svc.Cast(context.Background(), dev.ID); err != nil {
			t.Fatal(err)
		}
		runs := func(when string, want bool) {
			t.Helper()
			if _, casts := svc.CastingTo(); casts != want {
				t.Errorf("phone %v, %s: casting: %v, want %v", phone, when, casts, want)
			}
			if phone {
				return
			}
			a.remote.mu.Lock()
			controlled := a.remote.server != nil
			a.remote.mu.Unlock()
			if controlled != want {
				t.Errorf("%s: remote control runs: %v, want %v", when, controlled, want)
			}
			if st := (&System{a}).AssistantStatus(); st.On != want {
				t.Errorf("%s: AI assistants may connect: %v, want %v", when, st.On, want)
			}
		}
		a.suspended()
		a.Save()
		runs("suspended", true)
		a.flush()
		runs("quit", false)
	}
}
