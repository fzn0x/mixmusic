package player

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// answers counts, on the channel returned, each answer of a device to a play
// the engine took in.
func answers(t *testing.T) <-chan struct{} {
	t.Helper()
	heard := make(chan struct{}, 16)
	playAnswered = func() { heard <- struct{}{} }
	t.Cleanup(func() { playAnswered = nil })
	return heard
}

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
	heard := answers(t)
	h := newHarness(t, Saved{}, func(f *fakeServices) { f.prepare = here })
	own := &slowFirst{hold: make(chan struct{}), firstAt: make(chan context.Context, 1)}
	h.p.SpotifyHere(own)
	h.p.PlayTracks([]media.Track{spotifyTrack("1"), spotifyTrack("2")}, 0)
	first := <-own.firstAt
	h.p.Next()
	h.wait("2 playing", func(p *Player) bool { return current(p.s) == "spotify:2" && p.connect.active() && p.s.Playing })
	<-heard // 2's
	select {
	case <-first.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the play of 1 is still waited for")
	}
	close(own.hold)
	<-heard // 1's
	h.p.Pause()
	h.wait("paused", func(p *Player) bool { return !p.s.Playing })
	if pauses := own.with("pause"); len(pauses) != 1 {
		t.Errorf("the device was told %v", own.calls)
	}
}

// slowRemote is a Spotify Connect device that takes its time to play
// spotify:1, until hold closes, which it then plays, and to fail to play
// spotify:2, until fail closes.
type slowRemote struct {
	fakeDevice
	hold, fail  chan struct{}
	asked, next chan struct{}
}

func (d *slowRemote) Play(ctx context.Context, t media.Track, at time.Duration) error {
	d.record("play %s %v", t.ID, at)
	switch t.ID {
	case "spotify:1":
		d.asked <- struct{}{}
		<-d.hold
		return nil
	case "spotify:2":
		d.next <- struct{}{}
		<-d.fail
		return errors.New("the device refused it")
	}
	return d.fakeDevice.Play(ctx, t, at)
}

// TestConnectOvertakenFails pauses a Spotify Connect device that took a track
// the one after it overtook, as that one fails there and plays from YouTube
// Music: whichever answered first, the device doesn't play on under it.
func TestConnectOvertakenFails(t *testing.T) {
	connectTick, connectAskEvery, connectSettle = time.Hour, time.Hour, 0
	t.Cleanup(func() { connectTick, connectAskEvery, connectSettle = time.Second, 3*time.Second, 5*time.Second })
	for _, firstAnswersFirst := range []bool{true, false} {
		heard := answers(t)
		h := &harness{t: t, svc: newServices(), stream: &fakeStream{}, device: &fakeDevice{}}
		h.svc.prepare = func(t media.Track) (Source, error) {
			if t.Source == media.SourceSpotify {
				return Source{Mode: ModeConnect, Track: t}, nil
			}
			return streamOf(t), nil
		}
		remote := &slowRemote{hold: make(chan struct{}), fail: make(chan struct{}), asked: make(chan struct{}, 1), next: make(chan struct{}, 1)}
		h.p = New(h.svc, h.stream, remote, Saved{})
		h.stream.p = h.p
		h.p.PlayTracks([]media.Track{spotifyTrack("1"), spotifyTrack("2")}, 0)
		<-remote.asked
		h.p.Next()
		<-remote.next
		first, second := remote.hold, remote.fail
		if !firstAnswersFirst {
			first, second = second, first
		}
		close(first)
		<-heard
		close(second)
		<-heard
		h.wait("2 from YouTube Music", func(p *Player) bool { return h.stream.lastLoad() == "load url:spotify:2 0s true" })
		// The engine sends the pause beside its goroutine.
		for deadline := time.Now().Add(5 * time.Second); len(remote.with("pause")) == 0 && time.Now().Before(deadline); {
			time.Sleep(5 * time.Millisecond)
		}
		if pauses := remote.with("pause"); len(pauses) == 0 {
			t.Errorf("1 answered first %v: the device plays on, told %v", firstAnswersFirst, remote.calls)
		}
		h.p.Close()
	}
}

// overtakenFirst is MixMusic's own device, whose first play of spotify:1
// waits until hold closes, then says another took it, as Soloist does once
// MixMusic lets go of it.
type overtakenFirst struct {
	fakeDevice
	hold  chan struct{}
	asked chan struct{}
	n     int
}

func (d *overtakenFirst) Play(ctx context.Context, t media.Track, at time.Duration) error {
	d.mu.Lock()
	d.n++
	first := d.n == 1
	d.mu.Unlock()
	if !first {
		return d.fakeDevice.Play(ctx, t, at)
	}
	d.record("play %s %v", t.ID, at)
	d.asked <- struct{}{}
	<-d.hold
	return errors.New("another track took it")
}

// TestSpotifyWayChangesAsItStarts loads a Spotify track still starting on
// MixMusic's own device again as the way Spotify tracks play changes: the
// way let go of says nothing, and the track plays the new way.
func TestSpotifyWayChangesAsItStarts(t *testing.T) {
	connectTick, connectAskEvery, connectSettle = time.Hour, time.Hour, 0
	t.Cleanup(func() { connectTick, connectAskEvery, connectSettle = time.Second, 3*time.Second, 5*time.Second })
	heard := answers(t)
	h := newHarness(t, Saved{}, func(f *fakeServices) { f.prepare = here })
	own := &overtakenFirst{hold: make(chan struct{}), asked: make(chan struct{}, 1)}
	h.p.SpotifyHere(own)
	way := func(mode settings.SpotifyPlayback) settings.Settings {
		return settings.Settings{Accounts: settings.Accounts{SpotifyOn: true}, Playback: settings.Playback{SpotifyPlayback: mode}}
	}
	h.p.SettingsChanged(way(settings.SpotifyPlaybackSoloist))
	h.p.PlayTracks([]media.Track{spotifyTrack("1")}, 0)
	<-own.asked
	h.p.SettingsChanged(way(settings.SpotifyPlaybackHere))
	h.wait("1 playing the new way", func(p *Player) bool { return p.connect.active() && p.s.Playing && len(own.with("play spotify:1")) == 2 })
	close(own.hold)
	<-heard
	<-heard
	h.p.Await()
	if n := h.notices(); len(n) != 0 {
		t.Errorf("notices %+v", n)
	}
	if h.stream.lastLoad() != "" {
		t.Errorf("it played from YouTube Music: %q", h.stream.copy())
	}
}
