package youtube

// Writing many videos to a playlist (#640). One write carries at most
// playlistBatch videos: a new playlist takes its first ones with the call
// that makes it, and the rest go in edits after it, each of up to as many.
// 200 videos are 4 writes, retries aside. YouTube turns down edits of a
// playlist made a moment ago, so the edits of a new one wait, and a write
// that fails is tried again, up to batchTries times.

import (
	"context"
	"errors"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// playlistBatch is how many videos one write to a playlist carries at
// most: the call that makes it, or an edit.
const playlistBatch = 50

// batchTries is how many times a write of videos is tried, at most.
const batchTries = 3

// freshWait is how long the first edit of a playlist made a moment ago
// waits, and batchWaits how long a write that failed waits before its
// next try, the second and the third. Tests shorten them.
var (
	freshWait  = 2 * time.Second
	batchWaits = []time.Duration{3 * time.Second, 8 * time.Second}
)

// Added tells what a write of videos to a playlist came to.
type Added struct {
	// Added is how many of the videos went in.
	Added int
	// Held are the videos the playlist held already, which YouTube
	// refused, and which stayed out.
	Held []string
}

// AddOptions say how AddVideos adds. Its zero value adds the videos the
// playlist doesn't hold, to a playlist that was there before.
type AddOptions struct {
	// Anyway adds the videos the playlist holds already too, a second
	// time, as YouTube Music's Add anyway does.
	Anyway bool
	// Fresh is set for a playlist made a moment ago: its first edit waits
	// for YouTube to take the playlist in.
	Fresh bool
}

// CreatePlaylistOf is CreatePlaylistAs, which tells how many of the videos
// went in too: the first playlistBatch with the playlist itself, the rest
// in edits after it. An edit that still fails after its tries leaves the
// playlist made, with what went in before it, and err says why the rest
// didn't; id is "" only when the playlist wasn't made.
func (c *Client) CreatePlaylistOf(ctx context.Context, title string, videoIDs []string, privacy media.Privacy) (id string, added Added, err error) {
	ids := uniqueIDs(videoIDs)
	first := ids[:min(len(ids), playlistBatch)]
	if id, err = c.createPlaylist(ctx, title, first, privacy); err != nil {
		return "", Added{}, err
	}
	added, err = c.AddVideos(ctx, id, ids[len(first):], AddOptions{Fresh: true})
	added.Added += len(first)
	return id, added, err
}

// AddVideos adds videos to a playlist of the user, in their order, a video
// given twice once, playlistBatch to an edit. Those the playlist holds
// already YouTube refuses, unless o says to add them anyway: they stay
// out, and Held lists them. An edit that still fails after batchTries
// tries stops the add, which returns what went in before it.
func (c *Client) AddVideos(ctx context.Context, playlistID string, videoIDs []string, o AddOptions) (Added, error) {
	var out Added
	ids := uniqueIDs(videoIDs)
	for i := 0; i < len(ids); i += playlistBatch {
		batch := ids[i:min(i+playlistBatch, len(ids))]
		if o.Fresh && i == 0 {
			if err := pause(ctx, freshWait); err != nil {
				return out, err
			}
		}
		n, held, err := c.addBatch(ctx, playlistID, batch, o.Anyway)
		out.Added += n
		out.Held = append(out.Held, held...)
		if err != nil {
			return out, err
		}
	}
	return out, nil
}

// addBatch adds the videos of batch in one edit, tried up to batchTries
// times. YouTube refuses an edit that adds a video the playlist holds
// already: the videos then go one by one, and those it holds stay out.
func (c *Client) addBatch(ctx context.Context, playlistID string, batch []string, anyway bool) (added int, held []string, err error) {
	actions := make([]any, len(batch))
	for i, id := range batch {
		a := map[string]any{"action": "ACTION_ADD_VIDEO", "addedVideoId": id}
		if anyway {
			a["dedupeOption"] = dedupeSkip
		}
		actions[i] = a
	}
	for try := 1; ; try++ {
		_, err = c.editActions(ctx, playlistID, actions, errors.New("YouTube Music did not add them"), errNotYours)
		switch {
		case err == nil:
			return len(batch), nil, nil
		case errors.Is(err, ErrAlreadyInPlaylist) && !anyway:
			return c.addEach(ctx, playlistID, batch)
		case try >= batchTries || !tryAgain(ctx, err):
			return 0, nil, err
		}
		if err := pause(ctx, batchWaits[min(try, len(batchWaits))-1]); err != nil {
			return 0, nil, err
		}
	}
}

// addEach adds the videos of batch one at a time, those the playlist holds
// already left out, and returned.
func (c *Client) addEach(ctx context.Context, playlistID string, batch []string) (added int, held []string, err error) {
	for _, id := range batch {
		switch err := c.AddToPlaylist(ctx, playlistID, id); {
		case errors.Is(err, ErrAlreadyInPlaylist):
			held = append(held, id)
		case err != nil:
			return added, held, err
		default:
			added++
		}
	}
	return added, held, nil
}

// tryAgain reports whether a write that failed with err may work when
// tried again: not once the user is signed out, YouTube ended the
// session, or the write was given up.
func tryAgain(ctx context.Context, err error) bool {
	return ctx.Err() == nil && !errors.Is(err, ErrSignedOut) && !errors.Is(err, ErrSessionRejected)
}

// pause waits for d, or until ctx ends.
func pause(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
