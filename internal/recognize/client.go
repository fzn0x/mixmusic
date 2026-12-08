package recognize

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/netdial"
)

// Service is a service of music recognition, with the listener's key.
type Service interface {
	// Name names the service to the listener, as AudD.
	Name() string
	// Key tells the key apart from another, without telling it: what the
	// answers kept are kept by.
	Key() string
	// Identify sends clip, a WAV file, and returns the song the service
	// names, or an *Error.
	Identify(ctx context.Context, clip []byte) (Song, error)
}

const (
	// gap is the least time from one request to the next.
	gap = time.Second
	// tries is how many times a request goes when the service answers
	// 429, waiting firstWait, then twice as long.
	tries     = 3
	firstWait = 2 * time.Second
	// keep is how long an answer is kept.
	keep = 5 * time.Minute
	// connectTimeout bounds connecting to the service, and totalTimeout a
	// request, its answer read.
	connectTimeout = 8 * time.Second
	totalTimeout   = 20 * time.Second
)

// Client sends a service the clips of takes, taking care of it, as the
// package's comment tells.
type Client struct {
	svc Service

	// mu holds a request at a time; last is when the one before ended,
	// and kept the answers, by the key and the clip.
	mu   sync.Mutex
	last time.Time
	kept map[[32]byte]answer

	now   func() time.Time
	sleep func(context.Context, time.Duration) error
}

// answer is a service's answer kept: a song, or that it knows none.
type answer struct {
	song    Song
	noMatch bool
	at      time.Time
}

// NewClient returns a client of svc.
func NewClient(svc Service) *Client {
	return &Client{svc: svc, kept: map[[32]byte]answer{}, now: time.Now, sleep: sleepCtx}
}

// Service returns the client's service.
func (c *Client) Service() Service { return c.svc }

// NewHTTP returns the HTTP client a service sends with: through the
// proxy of MixMusic's other requests, as http.DefaultTransport has it,
// and its dialer's version of IP, connecting within 8 seconds, and
// answered within 20.
func NewHTTP() *http.Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	d := &netdial.Dialer{Timeout: connectTimeout, KeepAlive: 30 * time.Second}
	t.DialContext = d.DialContext
	t.TLSHandshakeTimeout = connectTimeout
	t.ResponseHeaderTimeout = totalTimeout
	return &http.Client{Timeout: totalTimeout, Transport: t}
}

// Identify names the song of samples, 16 kHz mono: an *Error of Silence
// when they are quieter than SilentLevel, which it doesn't send.
func (c *Client) Identify(ctx context.Context, samples []float32) (Song, error) {
	if level(samples) < SilentLevel {
		return Song{}, &Error{Kind: Silence}
	}
	clip := wav(samples)
	if err := checkClip(clip); err != nil {
		return Song{}, err
	}
	return c.send(ctx, clip)
}

// send sends clip, unless its answer is kept.
func (c *Client) send(ctx context.Context, clip []byte) (Song, error) {
	key := sha256.Sum256(append([]byte(c.svc.Name()+"\x00"+c.svc.Key()+"\x00"), clip...))
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	for k, a := range c.kept {
		if now.Sub(a.at) >= keep {
			delete(c.kept, k)
		}
	}
	if a, ok := c.kept[key]; ok {
		if a.noMatch {
			return Song{}, &Error{Kind: NoMatch, Service: c.svc.Name()}
		}
		return a.song, nil
	}
	wait := firstWait
	for try := 1; ; try++ {
		if d := c.last.Add(gap).Sub(c.now()); d > 0 {
			if err := c.sleep(ctx, d); err != nil {
				return Song{}, err
			}
		}
		song, err := c.svc.Identify(ctx, clip)
		c.last = c.now()
		var e *Error
		switch {
		case err == nil:
			song = song.cleaned()
			song.Service = c.svc.Name()
			c.kept[key] = answer{song: song, at: c.now()}
			return song, nil
		case ctx.Err() != nil:
			return Song{}, ctx.Err()
		case !errors.As(err, &e):
			return Song{}, err
		case e.Kind == NoMatch:
			c.kept[key] = answer{noMatch: true, at: c.now()}
			return Song{}, err
		case e.status == http.StatusTooManyRequests && try < tries:
			if err := c.sleep(ctx, wait); err != nil {
				return Song{}, err
			}
			wait *= 2
			continue
		}
		return Song{}, err
	}
}

// sleepCtx waits d, or until ctx ends.
func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// netFailure returns the *Error of a request of service that got no
// answer, ctx's error when ctx ended.
func netFailure(ctx context.Context, service string, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	return &Error{Kind: Offline, Service: service, Err: err}
}

// statusFailure returns the *Error of an answer of HTTP status that
// isn't 200 and that the service's body doesn't explain.
func statusFailure(service string, status int) error {
	kind := Unreadable
	switch {
	case status == http.StatusTooManyRequests, status >= 500:
		kind = Busy
	case status == http.StatusUnauthorized, status == http.StatusForbidden:
		kind = Refused
	}
	return &Error{Kind: kind, Service: service, Message: http.StatusText(status), status: status}
}
