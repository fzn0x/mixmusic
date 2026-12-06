package app

import (
	"context"
	"errors"

	"github.com/fzn0x/mixmusic/internal/media"
)

// YouTubeShelfMore returns the shelves of the page the More button of a
// shelf of YouTube Music opens, by the shelf's MoreID and MoreParams: one
// grid of all the shelf holds, or the shelves of an artist's or a mood's
// page. Home shows them in the shelf's place.
func (c *Catalog) YouTubeShelfMore(ctx context.Context, browseID, params string) ([]media.Shelf, error) {
	if browseID == "" {
		return nil, errors.New("no page to open for the shelf")
	}
	return c.a.youtube.BrowseShelfMore(ctx, browseID, params)
}

// RecentTracks returns the tracks the user played last, each once, at most
// limit: more of them than the Recently played shelf of LocalShelves
// holds, which Home shows in the shelf's place.
func (c *Catalog) RecentTracks(limit int) []media.Track {
	return c.a.library.RecentTracks(limit)
}
