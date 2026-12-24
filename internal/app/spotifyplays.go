package app

import (
	"context"

	"github.com/fzn0x/mixmusic/internal/media"
)

// SpotifyPlays returns how many times Spotify says each of its tracks among
// tracks played, by their IDs, for a search's, which come without
// (#1579): none for an app's Client ID, and those that came where some
// fail.
func (c *Catalog) SpotifyPlays(ctx context.Context, tracks []media.Track) map[string]int64 {
	var ids []string
	for _, t := range tracks {
		if source, id, err := media.ParseID(t.ID); err == nil && source == media.SourceSpotify {
			ids = append(ids, id)
		}
	}
	out := map[string]int64{}
	for id, n := range c.a.spotify.TrackPlays(ctx, ids) {
		out[media.ID(media.SourceSpotify, id)] = n
	}
	return out
}
