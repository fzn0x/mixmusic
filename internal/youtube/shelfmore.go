package youtube

import (
	"context"

	"github.com/fzn0x/mixmusic/internal/media"
)

// maxMorePages bounds how many pages of a shelf's page are read after its
// first: YouTube sends a long grid, or a page of many shelves, in parts.
const maxMorePages = 2

// shelfMore returns the page a shelf's header opens: its browse ID, the
// parameters that pick its part, and the kind of page it is. It checks the
// header's More button first, falling back to a browse endpoint on the
// shelf title itself (as artist highlight shelves carry when they have no
// separate More button). Headers with only a watch endpoint (as Quick
// picks' "Play all") open no page.
func shelfMore(header node) (id, params, pt string) {
	button := header.get("moreContentButton", "buttonRenderer")
	end := button.get("navigationEndpoint")
	nav := end.get("browseEndpoint")
	if id = nav.get("browseId").str(); id != "" {
		return id, nav.get("params").str(), pageType(end)
	}
	for _, run := range header.get("title", "runs").list() {
		end = run.get("navigationEndpoint")
		nav = end.get("browseEndpoint")
		if id = nav.get("browseId").str(); id != "" {
			return id, nav.get("params").str(), pageType(end)
		}
	}
	return "", "", ""
}

// BrowseShelfMore returns the shelves of the page the More button of a
// shelf opens (shelfMore): one grid of all the shelf holds, as Listen
// again's, or the shelves of an artist's or a mood's page. A page that
// comes in parts is read for maxMorePages more, and one of those that
// fails keeps what the others gave.
func (c *Client) BrowseShelfMore(ctx context.Context, browseID, params string) ([]media.Shelf, error) {
	body := map[string]any{"browseId": browseID}
	if params != "" {
		body["params"] = params
	}
	n, err := c.call(ctx, "browse", body, nil)
	if err != nil {
		return nil, err
	}
	shelves := parseShelves(n)
	sections := moreSectionsToken(n.get("contents", "singleColumnBrowseResultsRenderer", "tabs", 0, "tabRenderer", "content", "sectionListRenderer"))
	// The grid of a page of one shelf goes on in that shelf.
	grid := ""
	if len(shelves) == 1 {
		grid = listToken(n)
	}
	seen := map[string]bool{}
	for page := 0; page < maxMorePages; page++ {
		switch {
		case grid != "":
			if seen[grid] {
				return shelves, nil
			}
			seen[grid] = true
			more, err := c.call(ctx, "browse", map[string]any{"continuation": grid}, nil)
			if err != nil {
				return shelves, nil
			}
			var items []node
			items, grid = listContinuation(more)
			shelves[0].Items = append(shelves[0].Items, parseItems(items)...)
		case sections != "":
			if seen[sections] {
				return shelves, nil
			}
			seen[sections] = true
			more, err := c.call(ctx, "browse", map[string]any{"continuation": sections}, nil)
			if err != nil {
				return shelves, nil
			}
			next := more.get("continuationContents", "sectionListContinuation")
			shelves = append(shelves, sectionShelves(next.get("contents"))...)
			sections = moreSectionsToken(next)
		default:
			return shelves, nil
		}
	}
	return shelves, nil
}

// moreSectionsToken returns the token of the next sections of a
// sectionListRenderer or a sectionListContinuation, if it has more.
func moreSectionsToken(list node) string {
	for _, c := range list.get("continuations").list() {
		if t := c.get("nextContinuationData", "continuation").str(); t != "" {
			return t
		}
	}
	return ""
}
