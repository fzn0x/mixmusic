package app

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/room"
	"github.com/fzn0x/mixmusic/internal/room/roomtest"
)

// joinUnwatched has guest knock at host's room and join it, as Join does,
// but not take in that it joined (entered), which the caller does: what
// the host asks meanwhile, no watcher of the app's is told of. told is
// closed once the host asked what kind is of.
func joinUnwatched(t *testing.T, guest, host *roomApp, kind room.EventKind) (g *guestRoom, s *room.Session, told <-chan struct{}) {
	t.Helper()
	hosted, _ := host.Rooms().Hosted()
	guest.browseRooms()
	guest.Rooms().Knock(host.opts.Remote.Identity.Fingerprint().ID(), hosted.Code)
	untilGuest(t, guest.App, "the preview", func(v GuestView) bool { return v.Step == RoomPreview })
	guest.room.mu.Lock()
	g = guest.room.guest
	s = g.session
	guest.room.mu.Unlock()
	ch := make(chan struct{})
	var once sync.Once
	t.Cleanup(s.Watch(func(e room.Event) {
		if e.Kind == kind {
			once.Do(func() { close(ch) })
		}
	}))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := s.Join(ctx); err != nil {
		t.Fatal(err)
	}
	return g, s, ch
}

// waitTold waits for told to close.
func waitTold(t *testing.T, what string, told <-chan struct{}) {
	t.Helper()
	select {
	case <-told:
	case <-time.After(10 * time.Second):
		t.Fatalf("%s didn't happen", what)
	}
}

// TestRoomMakeHostAsItJoins asks a guest to host the room as it joins,
// before it watches what its host asks: its user is asked all the same,
// and the host hears the answer. The ask was lost then, and the host
// waited for an answer that never came.
func TestRoomMakeHostAsItJoins(t *testing.T) {
	n := roomtest.New()
	desk := newRoomApp(t, n, "Desk")
	lap := newRoomApp(t, n, "Lap")
	deskNotes := roomNotes(t, desk.App)
	desk.GoPlayer().PlayTracks(tracksOf("a"), 0)
	if err := desk.Rooms().Start(); err != nil {
		t.Fatal(err)
	}
	g, s, asked := joinUnwatched(t, lap, desk, room.HostAsked)
	if err := desk.Rooms().MakeHost(lap.opts.Remote.Identity.Fingerprint().String()); err != nil {
		t.Fatal(err)
	}
	waitTold(t, "the host's ask", asked)
	lap.entered(g, s, true)
	answerHost(t, lap, false)
	toldNote(t, deskNotes, "The room stays here: Lap doesn't host the room")
}

// TestRoomMoveReachAsItJoins moves the room as a guest joins, which the
// host asks to reach the room it moves to before the guest watches what
// it asks: it tries it all the same, and the room moves. The ask was lost
// then, and the room stayed, as not everyone reached the new one.
func TestRoomMoveReachAsItJoins(t *testing.T) {
	n := roomtest.New()
	desk := newRoomApp(t, n, "Desk")
	lap := newRoomApp(t, n, "Lap")
	tab := newRoomApp(t, n, "Tab")
	lapNotes := roomNotes(t, lap.App)
	desk.GoPlayer().PlayTracks(tracksOf("a"), 0)
	if err := desk.Rooms().Start(); err != nil {
		t.Fatal(err)
	}
	joinRoom(t, lap, desk)
	g, s, reach := joinUnwatched(t, tab, desk, room.Reach)
	if err := desk.Rooms().MakeHost(lap.opts.Remote.Identity.Fingerprint().String()); err != nil {
		t.Fatal(err)
	}
	answerHost(t, lap, true)
	waitTold(t, "the host's ask to reach Lap's room", reach)
	tab.entered(g, s, true)
	toldNote(t, lapNotes, "You host the room now")
}
