package spotify

import (
	"context"
	"errors"
	"net/http"
	"sync"
)

// playsAtOnce is how many tracks TrackPlays asks for at once, one request
// each, as releasesAtOnce.
const playsAtOnce = 3

// TrackPlays returns how many times each of the tracks of ids played, by
// their IDs, as the website's API says of a track by itself: a search's
// tracks come without (#1579). The Web API, of an app's Client ID, has no
// such count, and returns none. It passes over a track that is gone or
// that the API fails on, and any other error, as Spotify asking to slow
// down, ends it with the counts that came.
//
// It asks for the first track alone: with a query hash Spotify changed,
// that one takes the new hashes (syncRemote), which the others asking
// beside it would find being taken, fail, and stop.
func (c *Client) TrackPlays(ctx context.Context, ids []string) map[string]int64 {
	out := map[string]int64{}
	if !c.IsWebSession() || len(ids) == 0 {
		return out
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		mu sync.Mutex
		wg sync.WaitGroup
	)
	ask := func(id string) {
		t, err := c.gqlTrack(ctx, id)
		var refused *APIError
		switch {
		case errors.Is(err, errNotATrack):
		// An answer with an error in place of the track is a bad request (gql).
		case errors.As(err, &refused) && (refused.Status == http.StatusBadRequest || refused.Status >= http.StatusInternalServerError):
		case err != nil:
			cancel()
		case t.Plays > 0:
			mu.Lock()
			out[id] = t.Plays
			mu.Unlock()
		}
	}
	ask(ids[0])
	slots := make(chan struct{}, playsAtOnce)
	for _, id := range ids[1:] {
		slots <- struct{}{}
		if ctx.Err() != nil {
			break
		}
		wg.Go(func() {
			defer func() { <-slots }()
			ask(id)
		})
	}
	wg.Wait()
	return out
}
