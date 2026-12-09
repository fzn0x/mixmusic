// Package dislikes asks Return YouTube Dislike, the service that estimates
// how many dislikes a YouTube video has, for Track info (#664). YouTube
// made the count private in late 2021, so the number is an estimate, drawn
// from the counts it scraped before and from the users of its browser
// extension, and the service isn't YouTube.
//
// Its usage rights (returnyoutubedislike.com/docs/usage-rights) allow third
// party use of the open API when the project is clearly attributed, with a
// link to returnyoutubedislike.com, and set the limits of 100 requests a
// minute and 10,000 a day for each client, past which it answers with
// HTTP 429. This client keeps well under them, backs off when it is
// answered 429, and sends nothing but the video's ID: no cookie, no
// account, no key.
package dislikes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"
)

// ServerURL is the service's own API.
const ServerURL = "https://returnyoutubedislikeapi.com"

// Name and Site are how the service credits itself: what the row of Track
// info names, and the address it links to, as its usage rights ask.
const (
	Name = "Return YouTube Dislike"
	Site = "https://returnyoutubedislike.com/"
)

// These bound the use of the service; tests shorten some.
var (
	// timeout bounds a lookup, its answer read.
	timeout = 8 * time.Second
	// maxAnswer is the most of an answer read: it is a few hundred bytes.
	maxAnswer int64 = 64 << 10
	// foundFor is how long the count found of a video is taken as it is,
	// and missingFor that the service has no count of it.
	foundFor   = 24 * time.Hour
	missingFor = 6 * time.Hour
	// perMinute and perDay are how many requests this client makes at most,
	// half of what the service allows each client.
	perMinute = 50
	perDay    = 5000
	// backoff is how long the client asks nothing after HTTP 429 without a
	// Retry-After, doubled at each one that follows, up to maxBackoff.
	backoff    = time.Minute
	maxBackoff = time.Hour
)

var (
	// ErrBadID is returned for what isn't a YouTube video's ID: nothing is
	// asked then.
	ErrBadID = errors.New("dislikes: not a YouTube video ID")
	// ErrNotFound is returned when the service has no count of the video.
	ErrNotFound = errors.New("dislikes: no count of the video")
	// ErrLimited is returned while the client holds back, for its own
	// limits or after the service answered HTTP 429: nothing is asked then.
	ErrLimited = errors.New("dislikes: limit reached")
)

// Client asks the service. Its methods are safe for concurrent use.
type Client struct {
	// HTTP makes the requests, and Server is the API's address.
	HTTP      *http.Client
	Server    string
	UserAgent string
	now       func() time.Time

	mu       sync.Mutex
	known    map[string]kept
	recent   []time.Time
	day      []time.Time
	holdTill time.Time
	hold     time.Duration
}

// kept is a count found, or the service's answer that it has none.
type kept struct {
	dislikes int64
	missing  bool
	at       time.Time
}

// New returns a client that introduces itself as userAgent.
func New(userAgent string) *Client {
	return &Client{HTTP: &http.Client{Timeout: timeout}, Server: ServerURL, UserAgent: userAgent,
		now: time.Now, known: map[string]kept{}}
}

// ValidID reports whether id is a YouTube video's ID: 11 letters, digits,
// hyphens and underscores.
func ValidID(id string) bool {
	if len(id) != 11 {
		return false
	}
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
		default:
			return false
		}
	}
	return true
}

// Dislikes returns the estimate of the dislikes of a video, from memory
// when it was asked in the last day, else from the service. It returns
// ErrNotFound when the service has no count of it, and ErrLimited while the
// client holds back.
func (c *Client) Dislikes(ctx context.Context, videoID string) (int64, error) {
	if !ValidID(videoID) {
		return 0, ErrBadID
	}
	if k, ok := c.recall(videoID); ok {
		if k.missing {
			return 0, ErrNotFound
		}
		return k.dislikes, nil
	}
	if err := c.allow(); err != nil {
		return 0, err
	}
	n, err := c.ask(ctx, videoID)
	switch {
	case errors.Is(err, ErrNotFound):
		c.remember(videoID, kept{missing: true})
	case err == nil:
		c.remember(videoID, kept{dislikes: n})
	}
	return n, err
}

func (c *Client) recall(videoID string) (kept, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	k, ok := c.known[videoID]
	if !ok {
		return kept{}, false
	}
	life := foundFor
	if k.missing {
		life = missingFor
	}
	if c.now().Sub(k.at) >= life {
		delete(c.known, videoID)
		return kept{}, false
	}
	return k, true
}

func (c *Client) remember(videoID string, k kept) {
	c.mu.Lock()
	defer c.mu.Unlock()
	k.at = c.now()
	if len(c.known) >= 2000 {
		clear(c.known)
	}
	c.known[videoID] = k
	c.hold = 0
}

// allow counts a request against the client's limits, or says it can't be
// made now.
func (c *Client) allow() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	if now.Before(c.holdTill) {
		return ErrLimited
	}
	c.recent = keepSince(c.recent, now.Add(-time.Minute))
	c.day = keepSince(c.day, now.Add(-24*time.Hour))
	if len(c.recent) >= perMinute || len(c.day) >= perDay {
		return ErrLimited
	}
	c.recent, c.day = append(c.recent, now), append(c.day, now)
	return nil
}

// keepSince returns the times at or after from, which are in order.
func keepSince(times []time.Time, from time.Time) []time.Time {
	i := 0
	for i < len(times) && times[i].Before(from) {
		i++
	}
	return times[i:]
}

// limited holds the client back after HTTP 429, for the Retry-After the
// service gave, else for a minute, doubled for each answer that follows,
// to an hour.
func (c *Client) limited(retryAfter string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	wait := c.hold * 2
	if wait < backoff {
		wait = backoff
	}
	if s, err := strconv.Atoi(retryAfter); err == nil && s > 0 {
		wait = time.Duration(s) * time.Second
	}
	wait = min(wait, maxBackoff)
	c.hold = wait
	c.holdTill = c.now().Add(wait)
}

// ask makes one request: a GET of the votes of the video.
func (c *Client) ask(ctx context.Context, videoID string) (int64, error) {
	address := c.Server + "/votes?videoId=" + url.QueryEscape(videoID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Accept", "application/json")
	if c.UserAgent != "" {
		req.Header.Set("User-Agent", c.UserAgent)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return 0, ErrNotFound
	case http.StatusTooManyRequests:
		c.limited(resp.Header.Get("Retry-After"))
		return 0, ErrLimited
	default:
		return 0, fmt.Errorf("dislikes: HTTP %d", resp.StatusCode)
	}
	var v struct {
		Dislikes *int64 `json:"dislikes"`
		Deleted  bool   `json:"deleted"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(&v); err != nil {
		return 0, fmt.Errorf("dislikes: reading the answer: %w", err)
	}
	if v.Dislikes == nil || *v.Dislikes < 0 || v.Deleted {
		return 0, ErrNotFound
	}
	return *v.Dislikes, nil
}
