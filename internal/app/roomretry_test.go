package app

import (
	"net"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/room/roomtest"
)

// TestRoomGuestTriesForAQuarterHour drops a guest off a room whose host
// went, on a clock a thousand times faster: it tries to come back for
// about 15 minutes, as long as the host keeps its place, then the room
// ended for it.
func TestRoomGuestTriesForAQuarterHour(t *testing.T) {
	was, wasMost := roomRetry, roomRetryMost
	roomRetry, roomRetryMost = time.Millisecond, 32*time.Millisecond
	t.Cleanup(func() { roomRetry, roomRetryMost = was, wasMost })
	n := roomtest.New()
	desk := newRoomApp(t, n, "Desk")
	lap := newRoomApp(t, n, "Lap")
	if err := desk.Rooms().Start(); err != nil {
		t.Fatal(err)
	}
	joinRoom(t, lap, desk)
	// The host goes, as a computer that sleeps: no one answers where it
	// was.
	desk.ln.Close()
	desk.ln.kill()
	untilGuest(t, lap.App, "away", func(v GuestView) bool { return v.Step == RoomAway })
	start := time.Now()
	for deadline := start.Add(20 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if v, _ := lap.Rooms().Guest(); v.Step == RoomEnded {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("still coming back")
		}
	}
	// 1, 2, 4, 8 and 16, then 32 for each try left: 15 minutes, a
	// thousand times faster, and the tries' own time.
	if d := time.Since(start); d < 850*time.Millisecond {
		t.Fatalf("the guest gave up after %v: %v at the speed of the room", d, d*1000)
	}
}

// TestRoomGuestFindsAMovedHost drops a phone in the background off a room
// whose host has another address since the phone found it: it looks for the
// host anew, though nothing else looks for rooms there (lookEvery), and is
// back in the room (#1776).
func TestRoomGuestFindsAMovedHost(t *testing.T) {
	was, wasPhone := roomRetry, onPhone
	roomRetry, onPhone = 20*time.Millisecond, true
	t.Cleanup(func() { roomRetry, onPhone = was, wasPhone })
	n := roomtest.New()
	desk := newRoomApp(t, n, "Desk")
	lap := newRoomApp(t, n, "Lap")
	if err := desk.Rooms().Start(); err != nil {
		t.Fatal(err)
	}
	joinRoom(t, lap, desk)
	lap.suspended()
	// Where the phone found the host, no one answers any more.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	old := ln.Addr().String()
	ln.Close()
	id := desk.opts.Remote.Identity.Fingerprint().ID()
	lap.room.mu.Lock()
	f, ok := lap.room.found[id]
	f.found.Addr, f.found.Others = old, nil
	lap.room.found[id] = f
	lap.room.mu.Unlock()
	if !ok {
		t.Fatal("the phone never found the host")
	}
	desk.ln.kill()
	untilGuest(t, lap.App, "away", func(v GuestView) bool { return v.Step == RoomAway })
	untilGuest(t, lap.App, "back in the room", func(v GuestView) bool { return v.Step == RoomIn })
}
