// Package discover finds songs beyond YouTube Music's radios through
// MusicBrainz and ListenBrainz (#669), two open services that need no key
// and no account for it: MusicBrainz finds an artist by its name, tells
// the genres of an artist and what a recording is, and ListenBrainz's LB
// Radio gives recordings of artists similar to one, or of genres.
//
// What a pass sends is the names of the artists it is given, which the
// app takes from the two the user plays most, and the MusicBrainz IDs and
// genres MusicBrainz answered with: never the history, never an account.
// Each service gets one request a second at most, as MusicBrainz's rate
// limiting asks (https://musicbrainz.org/doc/MusicBrainz_API/Rate_Limiting),
// with a User-Agent that names MixMusic, its version and its public
// address, holds back after an HTTP 429 or 503, and has its answers kept:
// a day, empty ones 10 minutes, failures a minute.
package discover

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The services' own APIs.
const (
	MusicBrainzURL  = "https://musicbrainz.org/ws/2/"
	ListenBrainzURL = "https://api.listenbrainz.org/1/"
)

// These bound a pass; tests shorten some.
var (
	// timeout bounds a request, its answer read, and passTimeout the
	// whole pass.
	timeout     = 8 * time.Second
	passTimeout = 18 * time.Second
	// maxAnswer is the most of an answer read.
	maxAnswer int64 = 1 << 20
	// every is the least time from one request to a service to the next:
	// the one a second MusicBrainz asks of every application.
	every = time.Second
	// foundFor is how long an answer is kept, emptyFor one with nothing in
	// it and failedFor a failure.
	foundFor  = 24 * time.Hour
	emptyFor  = 10 * time.Minute
	failedFor = time.Minute
	// backoff is how long a service is asked nothing after HTTP 429 or 503
	// without a wait of its own, doubled at each one that follows, up to
	// maxBackoff.
	backoff    = time.Minute
	maxBackoff = time.Hour
	// keptAnswers is the most answers kept in memory.
	keptAnswers = 500
)

// What a pass asks for, and takes.
const (
	// minScore is the least score of MusicBrainz's search that finds an
	// artist, and only when the name is the same.
	minScore = 95
	// maxArtists are the most artists a pass starts from.
	maxArtists = 2
	// similarArtists and perArtist are how many artists similar to one LB
	// Radio gives recordings of, and how many each.
	similarArtists = 2
	perArtist      = 2
	// maxGenres are the most genres asked of LB Radio when no artist gave
	// recordings, and tagRecordings how many recordings it gives for them.
	maxGenres     = 2
	tagRecordings = 4
	// maxLookups are the most recordings a pass has MusicBrainz tell.
	maxLookups = 6
)

var (
	// ErrBusy is returned while a service turned the client away (HTTP
	// 429 or 503): nothing is asked of it until the wait is over.
	ErrBusy = errors.New("discover: the service is busy")
	// ErrBadAnswer is returned for an answer that is not what the API
	// documents, such as a web page, or one that is too large.
	ErrBadAnswer = errors.New("discover: not an answer of the API")
)

// Recording is a recording MusicBrainz knows, with what matching it on
// YouTube Music needs.
type Recording struct {
	MBID     string
	Title    string
	Artists  []string
	LengthMs int
}

// Client asks the services. Its methods are safe for concurrent use.
type Client struct {
	// HTTP makes the requests, MusicBrainz and ListenBrainz are the APIs'
	// addresses and UserAgent names MixMusic, its version and its public
	// address.
	HTTP          *http.Client
	MusicBrainz   string
	ListenBrainz  string
	UserAgent     string
	now           func() time.Time
	wait          func(ctx context.Context, d time.Duration) error
	mb, lb        gate
	mu            sync.Mutex
	answers       map[string]answer
	answersOldest []string
}

// New returns a client that introduces itself as userAgent.
func New(userAgent string) *Client {
	c := &Client{HTTP: &http.Client{Timeout: timeout}, MusicBrainz: MusicBrainzURL, ListenBrainz: ListenBrainzURL,
		UserAgent: userAgent, answers: map[string]answer{}}
	return c
}

func (c *Client) clock() func() time.Time {
	if c.now != nil {
		return c.now
	}
	return time.Now
}

func (c *Client) sleeper() func(context.Context, time.Duration) error {
	if c.wait != nil {
		return c.wait
	}
	return sleep
}

// sleep waits for d, or until ctx ends.
func sleep(ctx context.Context, d time.Duration) error {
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

// gate keeps to a service's limits: its requests a second apart at least,
// and none while it asked to be left alone.
type gate struct {
	mu       sync.Mutex
	next     time.Time
	holdTill time.Time
	hold     time.Duration
}

// turn waits until a request may start, or returns ErrBusy at once while
// the service holds the client back.
func (g *gate) turn(ctx context.Context, now func() time.Time, wait func(context.Context, time.Duration) error) error {
	g.mu.Lock()
	t := now()
	if t.Before(g.holdTill) {
		g.mu.Unlock()
		return ErrBusy
	}
	at := t
	if g.next.After(at) {
		at = g.next
	}
	g.next = at.Add(every)
	g.mu.Unlock()
	return wait(ctx, at.Sub(t))
}

// limited holds the client back after HTTP 429 or 503, for the wait the
// service gave, else for a minute, doubled for each answer that follows,
// to an hour.
func (g *gate) limited(now time.Time, given time.Duration) {
	g.mu.Lock()
	defer g.mu.Unlock()
	d := max(g.hold*2, backoff)
	if given > 0 {
		d = given
	}
	d = min(d, maxBackoff)
	g.hold = d
	g.holdTill = now.Add(d)
}

// recovered ends the doubling of the waits, as a request succeeded.
func (g *gate) recovered() {
	g.mu.Lock()
	g.hold = 0
	g.mu.Unlock()
}

// retryAfter reads how long a service asked to wait: Retry-After, or
// ListenBrainz's X-RateLimit-Reset-In, in seconds.
func retryAfter(h http.Header) time.Duration {
	for _, k := range []string{"Retry-After", "X-RateLimit-Reset-In"} {
		if s, err := strconv.Atoi(strings.TrimSpace(h.Get(k))); err == nil && s > 0 {
			return time.Duration(s) * time.Second
		}
	}
	return 0
}

// answer is what a request got, kept: its body, or why it failed.
type answer struct {
	body []byte
	err  error
	at   time.Time
	life time.Duration
}

func (c *Client) recall(key string) (answer, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	a, ok := c.answers[key]
	if !ok {
		return answer{}, false
	}
	if c.clock()().Sub(a.at) >= a.life {
		delete(c.answers, key)
		return answer{}, false
	}
	return a, true
}

func (c *Client) keep(key string, a answer) {
	c.mu.Lock()
	defer c.mu.Unlock()
	a.at = c.clock()()
	if _, ok := c.answers[key]; !ok {
		c.answersOldest = append(c.answersOldest, key)
		if len(c.answersOldest) > keptAnswers {
			delete(c.answers, c.answersOldest[0])
			c.answersOldest = c.answersOldest[1:]
		}
	}
	c.answers[key] = a
}

// get asks for address of the service of g, from memory when it was asked
// lately, and decodes the JSON answer into a T. empty says whether the
// answer holds nothing, which is kept for less time.
func get[T any](ctx context.Context, c *Client, g *gate, address string, empty func(T) bool) (T, error) {
	var zero T
	decode := func(body []byte) (T, error) {
		var v T
		if err := json.Unmarshal(body, &v); err != nil {
			return zero, fmt.Errorf("%w: %v", ErrBadAnswer, err)
		}
		return v, nil
	}
	if a, ok := c.recall(address); ok {
		if a.err != nil {
			return zero, a.err
		}
		return decode(a.body)
	}
	body, err := c.send(ctx, g, address)
	if err != nil {
		return zero, err
	}
	v, err := decode(body)
	if err != nil {
		c.keep(address, answer{err: err, life: failedFor})
		return zero, err
	}
	life := foundFor
	if empty != nil && empty(v) {
		life = emptyFor
	}
	c.keep(address, answer{body: body, life: life})
	return v, nil
}

// send makes one request, a GET of address in JSON, after the service's
// turn. Failures other than the service holding the client back, and the
// pass's own end, are kept for a minute, so that they are not asked again
// at once.
func (c *Client) send(ctx context.Context, g *gate, address string) ([]byte, error) {
	now := c.clock()
	if err := g.turn(ctx, now, c.sleeper()); err != nil {
		return nil, err
	}
	rctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	fail := func(err error) ([]byte, error) {
		if ctx.Err() == nil {
			c.keep(address, answer{err: err, life: failedFor})
		}
		return nil, err
	}
	req, err := http.NewRequestWithContext(rctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.UserAgent)
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: timeout}
	}
	res, err := hc.Do(req)
	if err != nil {
		return fail(fmt.Errorf("discover: %w", err))
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusTooManyRequests || res.StatusCode == http.StatusServiceUnavailable:
		g.limited(now(), retryAfter(res.Header))
		return nil, ErrBusy
	case res.StatusCode == http.StatusNotFound:
		c.keep(address, answer{body: []byte("null"), life: emptyFor})
		return []byte("null"), nil
	case res.StatusCode != http.StatusOK:
		return fail(fmt.Errorf("discover: HTTP %d", res.StatusCode))
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer+1))
	switch {
	case err != nil:
		return fail(fmt.Errorf("discover: %w", err))
	case int64(len(body)) > maxAnswer:
		return fail(fmt.Errorf("%w: more than %d bytes", ErrBadAnswer, maxAnswer))
	}
	g.recovered()
	return body, nil
}

// FindArtist returns the MusicBrainz ID of the artist named name: the one
// artist of MusicBrainz's search that is named so, letter for letter bar
// the case, and scores minScore or more. It returns "" when there is none,
// or two named so score alike.
func (c *Client) FindArtist(ctx context.Context, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", nil
	}
	q := url.Values{"query": {`artist:"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(name) + `"`},
		"limit": {"10"}, "fmt": {"json"}}
	type found struct {
		Artists []struct {
			ID    string `json:"id"`
			Name  string `json:"name"`
			Score score  `json:"score"`
		} `json:"artists"`
	}
	v, err := get(ctx, c, &c.mb, c.MusicBrainz+"artist?"+q.Encode(), func(f found) bool { return len(f.Artists) == 0 })
	if err != nil {
		return "", err
	}
	best, bestScore, tied := "", 0, false
	for _, a := range v.Artists {
		if int(a.Score) < minScore || !strings.EqualFold(strings.TrimSpace(a.Name), name) || a.ID == "" {
			continue
		}
		switch {
		case int(a.Score) > bestScore:
			best, bestScore, tied = a.ID, int(a.Score), false
		case int(a.Score) == bestScore:
			tied = true
		}
	}
	if tied {
		return "", nil
	}
	return best, nil
}

// score is a search's score of a result: a number, which older answers
// wrote as a string.
type score int

func (s *score) UnmarshalJSON(b []byte) error {
	n, err := strconv.Atoi(strings.Trim(string(b), `"`))
	if err != nil {
		return fmt.Errorf("%w: a score of %s", ErrBadAnswer, b)
	}
	*s = score(n)
	return nil
}

// Genres returns the genres MusicBrainz gives the artist of mbid, the most
// voted first.
func (c *Client) Genres(ctx context.Context, mbid string) ([]string, error) {
	type genre struct {
		Name  string `json:"name"`
		Count int    `json:"count"`
	}
	type genres struct {
		Genres []genre `json:"genres"`
	}
	q := url.Values{"inc": {"genres"}, "fmt": {"json"}}
	v, err := get(ctx, c, &c.mb, c.MusicBrainz+"artist/"+url.PathEscape(mbid)+"?"+q.Encode(), func(g genres) bool { return len(g.Genres) == 0 })
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(v.Genres, func(a, b genre) int {
		return cmp.Or(b.Count-a.Count, cmp.Compare(a.Name, b.Name))
	})
	var out []string
	for _, g := range v.Genres {
		if g.Name != "" {
			out = append(out, g.Name)
		}
	}
	return out, nil
}

// SimilarRecordings returns the MusicBrainz IDs of recordings of artists
// similar to the artist of mbid, from LB Radio in easy mode: of 2 similar
// artists, 2 each. The artist's own are left out.
func (c *Client) SimilarRecordings(ctx context.Context, mbid string) ([]string, error) {
	q := url.Values{"mode": {"easy"}, "max_similar_artists": {strconv.Itoa(similarArtists)},
		"max_recordings_per_artist": {strconv.Itoa(perArtist)}, "pop_begin": {"0"}, "pop_end": {"100"}}
	type recording struct {
		ID string `json:"recording_mbid"`
	}
	v, err := get(ctx, c, &c.lb, c.ListenBrainz+"lb-radio/artist/"+url.PathEscape(mbid)+"?"+q.Encode(),
		func(m map[string][]recording) bool { return len(m) == 0 })
	if err != nil {
		return nil, err
	}
	similar := make([]string, 0, len(v))
	for id := range v {
		if !strings.EqualFold(id, mbid) {
			similar = append(similar, id)
		}
	}
	slices.Sort(similar)
	var out []string
	for _, id := range similar[:min(len(similar), similarArtists)] {
		for _, r := range v[id][:min(len(v[id]), perArtist)] {
			if r.ID != "" {
				out = append(out, r.ID)
			}
		}
	}
	return out, nil
}

// TagRecordings returns the MusicBrainz IDs of recordings that have any of
// the genres, from LB Radio's tags: at most tagRecordings of them.
func (c *Client) TagRecordings(ctx context.Context, genres []string) ([]string, error) {
	if len(genres) == 0 {
		return nil, nil
	}
	q := url.Values{"tag": genres[:min(len(genres), maxGenres)], "operator": {"OR"}, "pop_begin": {"0"},
		"pop_end": {"100"}, "count": {strconv.Itoa(tagRecordings)}}
	type recording struct {
		ID string `json:"recording_mbid"`
	}
	v, err := get(ctx, c, &c.lb, c.ListenBrainz+"lb-radio/tags?"+q.Encode(), func(r []recording) bool { return len(r) == 0 })
	if err != nil {
		return nil, err
	}
	var out []string
	for _, r := range v[:min(len(v), tagRecordings)] {
		if r.ID != "" {
			out = append(out, r.ID)
		}
	}
	return out, nil
}

// Recording asks MusicBrainz for the title, artists and length of the
// recording of mbid. It returns ok false for one that has no title or no
// artist.
func (c *Client) Recording(ctx context.Context, mbid string) (Recording, bool, error) {
	type recording struct {
		Title  string `json:"title"`
		Length *int   `json:"length"`
		Credit []struct {
			Name   string `json:"name"`
			Artist struct {
				Name string `json:"name"`
			} `json:"artist"`
		} `json:"artist-credit"`
	}
	q := url.Values{"inc": {"artists"}, "fmt": {"json"}}
	v, err := get(ctx, c, &c.mb, c.MusicBrainz+"recording/"+url.PathEscape(mbid)+"?"+q.Encode(), func(r recording) bool { return r.Title == "" })
	if err != nil {
		return Recording{}, false, err
	}
	r := Recording{MBID: mbid, Title: strings.TrimSpace(v.Title)}
	if v.Length != nil && *v.Length > 0 {
		r.LengthMs = *v.Length
	}
	for _, a := range v.Credit {
		if n := strings.TrimSpace(cmp.Or(a.Name, a.Artist.Name)); n != "" {
			r.Artists = append(r.Artists, n)
		}
	}
	return r, r.Title != "" && len(r.Artists) > 0, nil
}

// Find runs a pass for the artists named: it finds each in MusicBrainz,
// takes from LB Radio recordings of artists similar to it, or when it
// gives none of any, of up to 2 of the artists' genres, and has MusicBrainz
// tell what they are. It returns the recordings, at most maxLookups, and
// stops at once with ErrBusy while a service holds the client back, or with
// the context's error. Other failures of a request leave that part out.
func (c *Client) Find(ctx context.Context, names []string) ([]Recording, error) {
	ctx, cancel := context.WithTimeout(ctx, passTimeout)
	defer cancel()
	stop := func(err error) bool { return errors.Is(err, ErrBusy) || ctx.Err() != nil }
	var mbids []string
	for _, n := range names {
		if len(mbids) == maxArtists {
			break
		}
		id, err := c.FindArtist(ctx, n)
		if stop(err) {
			return nil, cmp.Or(ctx.Err(), err)
		}
		if err == nil && id != "" && !slices.Contains(mbids, id) {
			mbids = append(mbids, id)
		}
	}
	var ids [][]string
	for _, id := range mbids {
		found, err := c.SimilarRecordings(ctx, id)
		if stop(err) {
			return nil, cmp.Or(ctx.Err(), err)
		}
		ids = append(ids, found)
	}
	picked := interleave(ids)
	if len(picked) == 0 && len(mbids) > 0 {
		genres, err := c.topGenres(ctx, mbids)
		if stop(err) {
			return nil, cmp.Or(ctx.Err(), err)
		}
		picked, err = c.TagRecordings(ctx, genres)
		if stop(err) {
			return nil, cmp.Or(ctx.Err(), err)
		}
	}
	var out []Recording
	for _, id := range picked[:min(len(picked), maxLookups)] {
		r, ok, err := c.Recording(ctx, id)
		if stop(err) {
			return out, cmp.Or(ctx.Err(), err)
		}
		if err == nil && ok {
			out = append(out, r)
		}
	}
	return out, nil
}

// topGenres returns up to maxGenres genres of the artists, one of each
// before a second of either.
func (c *Client) topGenres(ctx context.Context, mbids []string) ([]string, error) {
	var lists [][]string
	for _, id := range mbids {
		g, err := c.Genres(ctx, id)
		if errors.Is(err, ErrBusy) || ctx.Err() != nil {
			return nil, cmp.Or(ctx.Err(), err)
		}
		lists = append(lists, g)
	}
	var out []string
	for _, g := range interleave(lists) {
		if !slices.Contains(out, g) {
			out = append(out, g)
		}
	}
	return out[:min(len(out), maxGenres)], nil
}

// interleave takes one of each list in turn, without repeats.
func interleave(lists [][]string) []string {
	var out []string
	for i := 0; ; i++ {
		more := false
		for _, l := range lists {
			if i < len(l) {
				more = true
				if !slices.Contains(out, l[i]) {
					out = append(out, l[i])
				}
			}
		}
		if !more {
			return out
		}
	}
}
