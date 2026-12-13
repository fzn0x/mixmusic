package youtube

import (
	"context"
	"strings"

	"github.com/fzn0x/mixmusic/internal/media"
)

// Related returns the shelves YouTube Music relates to a track: songs you
// might also like, playlists, other performances and similar artists. Signed
// out, each call uses a fresh visitor ID across its next and browse pair;
// signed in, it keeps the session's persistent visitor ID.
func (c *Client) Related(ctx context.Context, videoID string) ([]media.Shelf, error) {
	visitor := ""
	opts := c.feedOptions(&visitor)
	n, err := c.callWith(ctx, musicClient, "next", map[string]any{"videoId": videoID, "isAudioOnly": true}, nil, opts)
	if err != nil {
		return nil, err
	}
	if opts.visitor != nil {
		visitor = n.get("responseContext", "visitorData").str()
	}
	browseID := relatedBrowseID(n)
	if browseID == "" {
		return []media.Shelf{}, nil
	}
	page, err := c.callWith(ctx, musicClient, "browse", map[string]any{"browseId": browseID}, nil, opts)
	if err != nil {
		return nil, err
	}
	return sectionShelves(page.get("contents", "sectionListRenderer", "contents")), nil
}

// relatedBrowseID returns the browse ID of a track's or an episode's related
// tab. The tab is found by its page type, since an episode's ID does not
// start with MPTRt; that prefix still finds a tab that names no page type.
func relatedBrowseID(n node) string {
	for _, tab := range watchNextTabs(n) {
		e := tab.get("tabRenderer", "endpoint")
		id := e.get("browseEndpoint", "browseId").str()
		switch pageType(e) {
		case "MUSIC_PAGE_TYPE_TRACK_RELATED", "MUSIC_PAGE_TYPE_NON_MUSIC_AUDIO_RELATED":
			if id != "" {
				return id
			}
		}
		if strings.HasPrefix(id, "MPTRt") {
			return id
		}
	}
	return ""
}
