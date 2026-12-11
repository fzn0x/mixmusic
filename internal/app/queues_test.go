package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/builtin"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/store"
)

// TestQueuesAreKept keeps the queue left in queues.json and the active
// one in queue.json, and keeps nothing while the player follows a host:
// the queues are then the user's own, held aside.
func TestQueuesAreKept(t *testing.T) {
	dir := t.TempDir()
	data := filepath.Join(dir, "data")
	a, err := New(Options{DataDir: data, CacheDir: filepath.Join(dir, "cache"), Builtin: builtin.FS, Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	st := a.settings.Get()
	st.DiscordPresence, st.Notifications = false, false
	if err := a.settings.Set(st); err != nil {
		t.Fatal(err)
	}
	if a.queue, err = store.Open(filepath.Join(data, "queue.json"), player.Saved{}); err != nil {
		t.Fatal(err)
	}
	if a.queues, err = store.Open(filepath.Join(data, "queues.json"), player.SavedQueues{}); err != nil {
		t.Fatal(err)
	}
	stream := &quietStream{}
	p := player.New(offlineServices{playerServices{a}}, stream, connectDevice{a}, player.Saved{})
	stream.p.Store(p)
	a.goPlayer.Store(p)
	t.Cleanup(p.Close)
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
	p.PlayAllAs("Album", []media.Track{track("a"), track("b")}, false)
	until("a playing", func(s player.State) bool { return s.Playing })
	p.NewQueue()
	until("two queues", func(s player.State) bool { return len(s.Queues) == 2 && len(s.Queue) == 0 })
	p.PlayTracks([]media.Track{track("c")}, 0)
	until("c playing", func(s player.State) bool { return s.Playing })
	a.flush()

	var set player.SavedQueues
	q, err := store.Open(filepath.Join(data, "queues.json"), set)
	if err != nil {
		t.Fatal(err)
	}
	set = q.Get()
	if len(set.Queues) != 2 || set.Queues[0].Name != "Album" || set.Queues[0].Saved == nil || len(set.Queues[0].Saved.Tracks) != 2 || set.Queues[1].Saved != nil {
		t.Errorf("queues.json keeps %+v", set)
	}
	active, err := store.Open(filepath.Join(data, "queue.json"), player.Saved{})
	if err != nil {
		t.Fatal(err)
	}
	if got := active.Get(); got.ID != set.Queues[1].ID || len(got.Tracks) != 1 {
		t.Errorf("queue.json keeps %+v", got)
	}

	// Following a host: the queues stay, and nothing is written.
	a.room.following.Store(true)
	if !(playerServices{a}).QueuesLocked() {
		t.Error("the queues aren't locked while following a host")
	}
	p.NewQueue()
	p.Await()
	if n := len(p.State().Queues); n != 2 {
		t.Errorf("a queue was made while following a host: %d", n)
	}
	(playerServices{a}).SaveQueues(player.SavedQueues{})
	if n := len(a.queues.Get().Queues); n != 2 {
		t.Errorf("queues.json was written while following a host: %d queues", n)
	}
}
