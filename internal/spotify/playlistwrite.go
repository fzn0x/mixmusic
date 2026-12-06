package spotify

// Making a playlist and filling it (#640). Create Playlist makes it, by
// POST /me/playlists, the route a Client ID made since February 2026 has.
// Add Items to Playlist takes at most addBatch items to a request: more go
// in several, in their order, each tried up to addTries times.

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// addBatch is how many items one add to a playlist carries at most, the
// most Spotify takes.
const addBatch = 100

// addTries is how many times an add of a batch is tried, at most.
const addTries = 3

// addWaits are how long an add that failed waits before its second try
// and its third. Tests shorten them.
var addWaits = []time.Duration{2 * time.Second, 5 * time.Second}

// CreatePlaylist makes a playlist on Spotify named name, private to the
// account, with nothing in it yet, and returns its ID and its link.
func (c *Client) CreatePlaylist(ctx context.Context, name string) (id, link string, err error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", "", errors.New("spotify: a playlist needs a name")
	}
	var made struct {
		ID           string `json:"id"`
		ExternalURLs struct {
			Spotify string `json:"spotify"`
		} `json:"external_urls"`
	}
	body := map[string]any{"name": name, "public": false, "description": ""}
	if err := refusedChange(c.do(ctx, http.MethodPost, "/me/playlists", nil, body, &made)); err != nil {
		return "", "", err
	}
	if made.ID == "" {
		return "", "", errors.New("spotify: Spotify made no playlist")
	}
	link = made.ExternalURLs.Spotify
	if link == "" {
		link = "https://open.spotify.com/playlist/" + made.ID
	}
	return made.ID, link, nil
}

// AddItems appends items to a playlist the user may change, by their
// URIs, in their order, addBatch to a request, and returns how many went
// in: a request that still fails after addTries tries stops it.
func (c *Client) AddItems(ctx context.Context, playlistID string, uris []string) (int, error) {
	added := 0
	for i := 0; i < len(uris); i += addBatch {
		batch := uris[i:min(i+addBatch, len(uris))]
		if err := c.addTrying(ctx, playlistID, batch); err != nil {
			return added, err
		}
		added += len(batch)
	}
	return added, nil
}

// addTrying adds the items of batch, trying again what may work then.
func (c *Client) addTrying(ctx context.Context, playlistID string, batch []string) error {
	for try := 1; ; try++ {
		err := c.addOnce(ctx, playlistID, batch)
		if err == nil || try >= addTries || !addAgain(ctx, err) {
			return err
		}
		t := time.NewTimer(addWaits[min(try, len(addWaits))-1])
		select {
		case <-ctx.Done():
			t.Stop()
			return err
		case <-t.C:
		}
	}
}

// addOnce adds the items of batch in one request.
func (c *Client) addOnce(ctx context.Context, playlistID string, batch []string) error {
	if c.IsWebSession() {
		return c.gqlAddToPlaylist(ctx, playlistID, batch...)
	}
	return refusedChange(c.do(ctx, http.MethodPost, "/playlists/"+url.PathEscape(playlistID)+"/items", nil, map[string]any{"uris": batch}, nil))
}

// addAgain reports whether an add that failed with err may work when
// tried again: not one Spotify refused, as a playlist of another's or a
// sign-in it no longer takes, nor once the add was given up.
func addAgain(ctx context.Context, err error) bool {
	if ctx.Err() != nil || errors.Is(err, ErrNotSignedIn) || errors.Is(err, ErrSignInExpired) {
		return false
	}
	var api *APIError
	return !errors.As(err, &api) || api.Status >= 500 || api.Status == http.StatusTooManyRequests
}
