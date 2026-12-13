package youtube

import (
	"context"
	"log"

	"github.com/fzn0x/mixmusic/internal/media"
)

// maxHomePages bounds how many pages of shelves of home are read: YouTube
// sends its home a few shelves at a time.
const maxHomePages = 6

// Home returns the shelves of YouTube Music's home page: quick picks,
// mixes, albums and playlists. Signed in, they are the user's own, keeping
// the session's persistent X-Goog-Visitor-Id so recommendations stay aligned
// with the account. Signed out, each call omits the cached visitor ID on the
// first page and carries the response's visitorData across continuations.
func (c *Client) Home(ctx context.Context) ([]media.Shelf, error) {
	visitor := ""
	opts := c.feedOptions(&visitor)
	n, err := c.callWith(ctx, musicClient, "browse", map[string]any{"browseId": "FEmusic_home"}, nil, opts)
	if err != nil {
		return nil, err
	}
	if opts.visitor != nil {
		visitor = n.get("responseContext", "visitorData").str()
	}
	shelves := parseShelves(n)
	list := n.get("contents", "singleColumnBrowseResultsRenderer", "tabs", 0, "tabRenderer", "content", "sectionListRenderer")
	token := homeContinuation(list)
	for page := 1; token != "" && page < maxHomePages; page++ {
		more, err := c.callWith(ctx, musicClient, "browse", map[string]any{"continuation": token}, nil, opts)
		if err != nil {
			break // keep the shelves read so far
		}
		if opts.visitor != nil {
			if v := more.get("responseContext", "visitorData").str(); v != "" {
				visitor = v
			}
		}
		next := more.get("continuationContents", "sectionListContinuation")
		shelves = append(shelves, sectionShelves(next.get("contents"))...)
		token = homeContinuation(next)
	}
	return shelves, nil
}

// homeContinuation returns the next-page continuation token of a home
// sectionListRenderer or sectionListContinuation.
func homeContinuation(list node) string {
	for _, c := range list.get("continuations").list() {
		if t := c.get("nextContinuationData", "continuation").str(); t != "" {
			return t
		}
	}
	return ""
}

// parseShelves reads the carousels and grids of a browse page.
func parseShelves(n node) []media.Shelf {
	return sectionShelves(n.get("contents", "singleColumnBrowseResultsRenderer", "tabs", 0, "tabRenderer", "content", "sectionListRenderer", "contents"))
}

// sectionShelves reads the shelves among the sections of a page: its
// carousels, and its grids of cards. Sections of other kinds, and shelves
// with no item MixMusic can show, are left out, as is a shelf that fails
// to read: the page of another country than those read before may hold
// one unlike them (#650), and the rest of the page still shows.
func sectionShelves(sections node) []media.Shelf {
	shelves := []media.Shelf{}
	for _, s := range sections.list() {
		if inner := s.get("itemSectionRenderer", "contents"); inner.exists() {
			shelves = append(shelves, sectionShelves(inner)...)
			continue
		}
		if sh, ok := readShelf(s); ok {
			shelves = append(shelves, sh)
		}
	}
	return shelves
}

// shelfItems reads the items of a shelf's contents: parseItems, which a
// test replaces with one that fails.
var shelfItems = parseItems

// readShelf reads the section s as a shelf: false for a section of
// another kind, one of no item MixMusic can show, or one that failed to
// read.
func readShelf(s node) (sh media.Shelf, ok bool) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("mixmusic: a shelf of YouTube Music didn't read, and is left out: %v", r)
			sh, ok = media.Shelf{}, false
		}
	}()
	var (
		title, subtitle, key string
		contents             []node
	)
	if carousel := s.get("musicCarouselShelfRenderer"); carousel.exists() {
		header := carousel.get("header", "musicCarouselShelfBasicHeaderRenderer")
		title, subtitle, key = header.get("title").text(), header.get("strapline").text(), shelfKey(header)
		contents = carousel.get("contents").list()
	} else if grid := s.get("gridRenderer"); grid.exists() {
		header := grid.get("header", "gridHeaderRenderer")
		title, key = header.get("title").text(), shelfKey(header)
		contents = grid.get("items").list()
	} else if list := s.get("musicShelfRenderer"); list.exists() {
		title, key = list.get("title").text(), shelfKey(list)
		contents = list.get("contents").list()
	} else {
		return media.Shelf{}, false
	}
	items := shelfItems(contents)
	if len(items) == 0 {
		return media.Shelf{}, false
	}
	return media.Shelf{Title: title, Subtitle: subtitle, Source: media.SourceYouTube, Items: items, Key: key}, true
}
