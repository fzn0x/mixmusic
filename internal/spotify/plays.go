package spotify

import (
	"context"
	"errors"
	"sync"
)

// playsAtOnce is how many tracks TrackPlays asks for at once, one request
// each, as releasesAtOnce.
const playsAtOnce = 3

// TrackPlays returns how many times each of the tracks of ids played, by
// their IDs, as the website's API says of a track by itself: a search's
// tracks come without (#1579). The Web API, of an app's Client ID, has no
// such count, and returns none. An error, as Spotify asking to slow down,
// ends it with the counts that came.
func (c *Client) TrackPlays(ctx context.Context, ids []string) map[string]int64 {
	out := map[string]int64{}
	if !c.IsWebSession() {
		return out
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		mu sync.Mutex
		wg sync.WaitGroup
	)
	slots := make(chan struct{}, playsAtOnce)
	for _, id := range ids {
		slots <- struct{}{}
		if ctx.Err() != nil {
			break
		}
		wg.Go(func() {
			defer func() { <-slots }()
			t, err := c.gqlTrack(ctx, id)
			switch {
			case errors.Is(err, errNotATrack):
			case err != nil:
				cancel()
			case t.Plays > 0:
				mu.Lock()
				out[id] = t.Plays
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	return out
}
