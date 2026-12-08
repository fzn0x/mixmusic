package scrobble

import (
	"context"
	"testing"
	"time"
)

// TestScrobblerPrivateKeepsPlays checks that a play that counts while a
// private session is on joins no queue, not even once the session ends
// before the track does, and that one whose session ended before it
// counted does (#662).
func TestScrobblerPrivateKeepsPlays(t *testing.T) {
	s := New(&fakeAPI{}, "SK", Options{})
	p := newPlayer(s)
	a := song("A", 3*time.Minute)
	s.SetPrivate(true)
	p.load("a", a)
	p.run(90 * time.Second)
	s.SetPrivate(false)
	p.run(90 * time.Second)
	wantQueue(t, s) // counted while private: never

	b := song("B", 3*time.Minute)
	s.SetPrivate(true)
	p.load("b", b)
	start := p.now
	p.run(60 * time.Second)
	s.SetPrivate(false)
	p.run(30 * time.Second)
	wantQueue(t, s, Play{b, start}) // counted after the session ended
	p.run(60 * time.Second)
	wantQueue(t, s, Play{b, start}) // once

	c := song("C", 3*time.Minute)
	p.load("c", c)
	p.run(60 * time.Second)
	s.SetPrivate(true)
	p.run(60 * time.Second)
	wantQueue(t, s, Play{b, start}) // counted once the session started
}

// TestScrobblerPrivateSendsNoNowPlaying checks that no now-playing update
// goes while a private session is on, the one waiting to go neither, and
// that the plays queued before it still go.
func TestScrobblerPrivateSendsNoNowPlaying(t *testing.T) {
	api := &fakeAPI{}
	s := New(api, "SK", Options{})
	s.SetQueue([]Play{{Track: song("Before", 3*time.Minute), Start: t0.Add(-time.Hour)}})
	p := newPlayer(s)
	p.load("a", song("A", 3*time.Minute))
	s.SetPrivate(true)
	p.load("b", song("B", 3*time.Minute))
	p.run(5 * time.Second)
	if err := s.Send(context.Background()); err != nil {
		t.Fatal(err)
	}
	api.wantCalls(t, "scrobble SK 1")
	// The session ends partway through B: its now playing goes, as a
	// track that starts then.
	s.SetPrivate(false)
	p.run(time.Second)
	if err := s.Send(context.Background()); err != nil {
		t.Fatal(err)
	}
	api.wantCalls(t, "scrobble SK 1", "nowPlaying SK B")
}
