// Package mbgate keeps MixMusic's requests to a web service within its
// limits: one request a second at most, and none while the service asked
// to be left alone after an HTTP 429 or 503. MusicBrainz limits by the
// address a request comes from (https://musicbrainz.org/doc/MusicBrainz_API/Rate_Limiting),
// so everything MixMusic asks musicbrainz.org shares one Gate, MusicBrainz:
// the genres of the stats (internal/musicbrainz) and the songs found for
// autoplay (internal/discover) together stay at one request a second, and
// one answer of 429 or 503 holds both back.
package mbgate

import (
	"context"
	"errors"
	"sync"
	"time"
)

// These bound a gate; tests shorten some.
var (
	// Every is the least time from one request to the next: the one a
	// second MusicBrainz asks of every application.
	Every = time.Second
	// Backoff is how long a gate holds requests back after HTTP 429 or 503
	// without a wait of the service's own, doubled at each one that
	// follows, up to MaxBackoff.
	Backoff    = time.Minute
	MaxBackoff = time.Hour
)

// ErrHeld is returned by Turn while the service asked to be left alone:
// nothing is to be asked of it then.
var ErrHeld = errors.New("mbgate: the service holds requests back")

// MusicBrainz is the gate of musicbrainz.org, shared by every client of it.
var MusicBrainz = &Gate{}

// Gate spaces requests to one service, and holds them back while it asks.
// Its zero value is ready, with the real clock. It is safe for concurrent
// use.
type Gate struct {
	// Now and Wait are the clock and the wait, replaced in tests; when
	// nil, time.Now and a wait that ends with its context.
	Now  func() time.Time
	Wait func(ctx context.Context, d time.Duration) error

	mu       sync.Mutex
	next     time.Time
	holdTill time.Time
	hold     time.Duration
}

func (g *Gate) now() time.Time {
	if g.Now != nil {
		return g.Now()
	}
	return time.Now()
}

func (g *Gate) wait(ctx context.Context, d time.Duration) error {
	if g.Wait != nil {
		return g.Wait(ctx, d)
	}
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Turn waits until a request may start, a second after the one before
// began at least, or returns ErrHeld at once while the service holds the
// client back.
func (g *Gate) Turn(ctx context.Context) error {
	g.mu.Lock()
	t := g.now()
	if t.Before(g.holdTill) {
		g.mu.Unlock()
		return ErrHeld
	}
	at := t
	if g.next.After(at) {
		at = g.next
	}
	g.next = at.Add(Every)
	g.mu.Unlock()
	return g.wait(ctx, at.Sub(t))
}

// Limited holds requests back after HTTP 429 or 503, for the wait the
// service gave, else for a minute, doubled for each answer that follows,
// to an hour.
func (g *Gate) Limited(given time.Duration) {
	g.mu.Lock()
	defer g.mu.Unlock()
	d := max(g.hold*2, Backoff)
	if given > 0 {
		d = given
	}
	d = min(d, MaxBackoff)
	g.hold = d
	g.holdTill = g.now().Add(d)
}

// Recovered ends the doubling of the waits, as a request succeeded.
func (g *Gate) Recovered() {
	g.mu.Lock()
	g.hold = 0
	g.mu.Unlock()
}
