package scrobble

import (
	"bytes"
	"context"
	"log"
	"os"
	"strings"
	"testing"
	"time"
)

// TestScrobblerDropsOldPlays checks that plays older than MaxAge are
// dropped before they are sent, and counted in the log (#682).
func TestScrobblerDropsOldPlays(t *testing.T) {
	var logged bytes.Buffer
	log.SetOutput(&logged)
	defer log.SetOutput(os.Stderr)
	api := &fakeAPI{}
	s := New(api, "SK", Options{MaxAge: 13 * 24 * time.Hour})
	s.now = func() time.Time { return t0 }
	fresh := Play{Track: song("Fresh", 3*time.Minute), Start: t0.Add(-12 * 24 * time.Hour)}
	s.SetQueue([]Play{
		{Track: song("Old", 3*time.Minute), Start: t0.Add(-14 * 24 * time.Hour)},
		fresh,
		{Track: song("Older", 3*time.Minute), Start: t0.Add(-30 * 24 * time.Hour)},
	})
	if err := s.Send(context.Background()); err != nil {
		t.Fatal(err)
	}
	api.wantCalls(t, "scrobble SK 1")
	if len(api.scrobbled) != 1 || api.scrobbled[0][0].Title != "Fresh" {
		t.Errorf("scrobbled = %v", api.scrobbled)
	}
	if !strings.Contains(logged.String(), "dropped 2 scrobbles older than 13 days") {
		t.Errorf("log = %q", logged.String())
	}
}

// TestScrobblerKeepsOldPlaysWithoutMaxAge checks that a service of no limit
// gets every play.
func TestScrobblerKeepsOldPlaysWithoutMaxAge(t *testing.T) {
	api := &fakeAPI{}
	s := New(api, "SK", Options{})
	s.SetQueue([]Play{{Track: song("Old", 3*time.Minute), Start: t0.Add(-400 * 24 * time.Hour)}})
	if err := s.Send(context.Background()); err != nil {
		t.Fatal(err)
	}
	api.wantCalls(t, "scrobble SK 1")
}

// TestScrobblerNowPlayingOff checks that, with now playing off, no update
// goes, the scrobbles still do, and that turning it on announces the track
// that plays.
func TestScrobblerNowPlayingOff(t *testing.T) {
	api := &fakeAPI{}
	s := New(api, "SK", Options{})
	s.SetNowPlaying(false)
	p := newPlayer(s)
	p.load("a", song("A", 3*time.Minute))
	p.run(100 * time.Second)
	if err := s.Send(context.Background()); err != nil {
		t.Fatal(err)
	}
	api.wantCalls(t, "scrobble SK 1")
	s.SetNowPlaying(true)
	p.load("b", song("B", 3*time.Minute))
	if err := s.Send(context.Background()); err != nil {
		t.Fatal(err)
	}
	api.wantCalls(t, "scrobble SK 1", "nowPlaying SK B")
}
