// Package musicbrainz asks MusicBrainz's web service
// (https://musicbrainz.org/doc/MusicBrainz_API) for the genres of artists,
// for the stats (#544): free, with no key nor account. It keeps to what
// MusicBrainz asks of every application: one request at a time, at most
// one a second, shared with the other requests of MixMusic to
// musicbrainz.org (internal/mbgate), and a User-Agent that names the
// application, its version and where to reach its makers.
package musicbrainz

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

	"github.com/fzn0x/mixmusic/internal/mbgate"
)

// apiURL is the web service's root.
const apiURL = "https://musicbrainz.org/ws/2/"

// every is how often the client asks at most: once a second, as
// MusicBrainz's rate limiting has it.
const every = time.Second

// ErrBusy is why a request failed that MusicBrainz turned away for now, as
// when it is asked more than it answers (503): it is worth asking again
// later.
var ErrBusy = errors.New("musicbrainz: busy, try again later")

// Client asks MusicBrainz. Its methods are safe for concurrent use, and
// take turns.
type Client struct {
	// HTTP sends the requests; when nil, a client with a 20-second
	// timeout does.
	HTTP *http.Client
	// BaseURL is the web service's root, replaced in tests; when empty,
	// https://musicbrainz.org/ws/2/.
	BaseURL string
	// UserAgent names the application, as "MixMusic/0.5.14
	// (https://github.com/fzn0x/mixmusic)".
	UserAgent string
	// Gate keeps the requests to MusicBrainz's limits; when nil, the one
	// every client of musicbrainz.org shares (mbgate.MusicBrainz), so that
	// all of MixMusic's requests stay at one a second and a 429 or 503
	// holds them all back.
	Gate *mbgate.Gate

	mu sync.Mutex
}

// defaultHTTP sends the requests of clients that have no HTTP client.
var defaultHTTP = &http.Client{Timeout: 20 * time.Second}

// Genre is a genre of an artist, as MusicBrainz names it, and the votes
// for it.
type Genre struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// ArtistGenres returns the genres of the artist of mbid, the most voted
// first: a lookup with inc=genres.
func (c *Client) ArtistGenres(ctx context.Context, mbid string) ([]Genre, error) {
	var answer struct {
		Genres []Genre `json:"genres"`
	}
	if err := c.get(ctx, "artist/"+url.PathEscape(mbid), url.Values{"inc": {"genres"}}, &answer); err != nil {
		return nil, err
	}
	g := answer.Genres
	slices.SortStableFunc(g, func(a, b Genre) int { return cmp.Or(b.Count-a.Count, cmp.Compare(a.Name, b.Name)) })
	return g, nil
}

// FindArtist returns the MusicBrainz ID of the artist named name, when a
// search finds one with confidence: the one artist it scores 100, or else
// the one named name exactly. It returns "" when it finds none, or more
// than one alike.
func (c *Client) FindArtist(ctx context.Context, name string) (string, error) {
	var answer struct {
		Artists []struct {
			ID    string `json:"id"`
			Name  string `json:"name"`
			Score score  `json:"score"`
		} `json:"artists"`
	}
	q := url.Values{"query": {`artist:"` + phrase(name) + `"`}, "limit": {"10"}}
	if err := c.get(ctx, "artist", q, &answer); err != nil {
		return "", err
	}
	var top, exact []string
	for _, a := range answer.Artists {
		if a.Score == 100 {
			top = append(top, a.ID)
		}
		if strings.EqualFold(strings.TrimSpace(a.Name), strings.TrimSpace(name)) {
			exact = append(exact, a.ID)
		}
	}
	switch {
	case len(top) == 1:
		return top[0], nil
	case len(exact) == 1:
		return exact[0], nil
	}
	return "", nil
}

// phrase escapes s for a phrase of Lucene's syntax, between quotes.
func phrase(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s)
}

// score is a search's score of a result: a number, which older answers
// wrote as a string.
type score int

func (s *score) UnmarshalJSON(b []byte) error {
	n, err := strconv.Atoi(strings.Trim(string(b), `"`))
	if err != nil {
		return fmt.Errorf("musicbrainz: a score of %s", b)
	}
	*s = score(n)
	return nil
}

// get asks for path with query in JSON, after the last request by Every
// at least, and decodes the answer into out.
func (c *Client) get(ctx context.Context, path string, query url.Values, out any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	g := cmp.Or(c.Gate, mbgate.MusicBrainz)
	if err := g.Turn(ctx); err != nil {
		if errors.Is(err, mbgate.ErrHeld) {
			return ErrBusy
		}
		return err
	}
	query.Set("fmt", "json")
	base := cmp.Or(c.BaseURL, apiURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path+"?"+query.Encode(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", cmp.Or(c.UserAgent, "MixMusic (https://github.com/fzn0x/mixmusic)"))
	req.Header.Set("Accept", "application/json")
	hc := c.HTTP
	if hc == nil {
		hc = defaultHTTP
	}
	res, err := hc.Do(req)
	if err != nil {
		return fmt.Errorf("musicbrainz: %w", err)
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusServiceUnavailable || res.StatusCode == http.StatusTooManyRequests:
		g.Limited(0)
		return ErrBusy
	case res.StatusCode == http.StatusNotFound:
		return nil // an artist gone: no genres
	case res.StatusCode >= 300:
		return fmt.Errorf("musicbrainz: %s answered %s", path, res.Status)
	}
	g.Recovered()
	data, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return fmt.Errorf("musicbrainz: %w", err)
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("musicbrainz: decoding %s: %w", path, err)
	}
	return nil
}
