package player

import (
	"context"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// oneAtATime is MixMusic's own Spotify device while it plays one track at a
// time, as on Spotify Soloist.
type oneAtATime struct{ aheadDevice }

func (*oneAtATime) PlaysAhead() bool { return false }

// TestSpotifyOneAtATime gives a device that plays one track at a time no
// tracks after the one it plays, and moves on at once as it ends it, without
// waiting for it to go on by itself.
func TestSpotifyOneAtATime(t *testing.T) {
	connectTick, connectAskEvery, connectSettle, connectGoOn = time.Hour, time.Hour, 0, time.Hour
	t.Cleanup(func() {
		connectTick, connectAskEvery, connectSettle, connectGoOn = time.Second, 3*time.Second, 5*time.Second, 2*time.Second
	})
	h := newHarness(t, Saved{}, func(f *fakeServices) { f.prepare = here })
	own := &oneAtATime{}
	h.p.SpotifyHere(own)
	sp1, sp2 := spotifyTrack("1"), spotifyTrack("2")
	h.p.PlayTracks([]media.Track{sp1, sp2}, 0)
	h.wait("1 playing", func(p *Player) bool { return current(p.s) == "spotify:1" && p.connect.active() && p.s.Playing })
	if !own.has("play spotify:1 0s") || len(own.with("play spotify:1 0s then")) != 0 {
		t.Errorf("the device was told %v", own.calls)
	}
	tells(h, &own.aheadDevice, &DeviceState{Playing: true, Progress: 197 * time.Second, Track: &sp1})
	tells(h, &own.aheadDevice, nil)
	h.wait("2 playing", func(p *Player) bool { return current(p.s) == "spotify:2" && p.connect.active() && p.s.Playing })
	if !own.has("play spotify:2 0s") {
		t.Errorf("the device was told %v", own.calls)
	}
}

// slowFirst is a device that takes its time to play spotify:1, until hold
// closes, and keeps the context it was told to play it under.
type slowFirst struct {
	fakeDevice
	hold    chan struct{}
	firstAt chan context.Context
}

func (d *slowFirst) Play(ctx context.Context, t media.Track, at time.Duration) error {
	if t.ID != "spotify:1" {
		return d.fakeDevice.Play(ctx, t, at)
	}
	d.record("play %s %v", t.ID, at)
	d.firstAt <- ctx
	<-d.hold
	return nil
}

// TestSpotifyOvertaken plays a Spotify track on MixMusic's own device while
// the one before still starts there: the one before is no longer waited for,
// and once it returns, it neither pauses nor hushes the one that plays.
func TestSpotifyOvertaken(t *testing.T) {
	connectTick, connectAskEvery, connectSettle = time.Hour, time.Hour, 0
	t.Cleanup(func() { connectTick, connectAskEvery, connectSettle = time.Second, 3*time.Second, 5*time.Second })
	h := newHarness(t, Saved{}, func(f *fakeServices) { f.prepare = here })
	own := &slowFirst{hold: make(chan struct{}), firstAt: make(chan context.Context, 1)}
	h.p.SpotifyHere(own)
	h.p.PlayTracks([]media.Track{spotifyTrack("1"), spotifyTrack("2")}, 0)
	first := <-own.firstAt
	h.p.Next()
	h.wait("2 playing", func(p *Player) bool { return current(p.s) == "spotify:2" && p.connect.active() && p.s.Playing })
	select {
	case <-first.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the play of 1 is still waited for")
	}
	close(own.hold)
	// What 1's play tells comes in on the player's goroutine: once a command
	// after it went through there, it did.
	time.Sleep(50 * time.Millisecond)
	h.p.Pause()
	h.wait("paused", func(p *Player) bool { return !p.s.Playing })
	if pauses := own.with("pause"); len(pauses) != 1 {
		t.Errorf("the device was told %v", own.calls)
	}
}
