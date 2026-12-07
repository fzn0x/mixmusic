package youtube

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// TestLiveRegions reads YouTube Music's charts, Explore and home as
// another country sees them, signed out, and lists what they hold: the
// charts of each differ, and none of their shelves fails to read. Explore
// stays that of the country the network is in, whatever the region. It
// lists the playlists whose ID starts with "SS" too, YouTube Music's
// playlists of Shorts (#650). It runs with MIXMUSIC_LIVE=1, and
// MIXMUSIC_REGIONS as "US ID JP", else those:
//
//	MIXMUSIC_LIVE=1 go test ./internal/youtube -run TestLiveRegions -v
func TestLiveRegions(t *testing.T) {
	if os.Getenv("MIXMUSIC_LIVE") == "" {
		t.Skip("set MIXMUSIC_LIVE=1 to read YouTube Music's pages of other countries")
	}
	regions := strings.Fields(os.Getenv("MIXMUSIC_REGIONS"))
	if len(regions) == 0 {
		regions = []string{"US", "ID", "JP"}
	}
	firsts := map[string]string{}
	for _, region := range regions {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		c := New()
		c.SetRegion(region)
		for _, page := range []struct {
			name string
			read func(context.Context) ([]media.Shelf, error)
		}{{"charts", c.Charts}, {"explore", c.Explore}, {"home", c.Home}} {
			shelves, err := page.read(ctx)
			if err != nil || len(shelves) == 0 {
				t.Errorf("%s of %s: %d shelves, %v", page.name, region, len(shelves), err)
				continue
			}
			for _, sh := range shelves {
				first := ""
				if len(sh.Items) > 0 {
					first = itemName(sh.Items[0])
				}
				t.Logf("%s %s: %q (%s), %d items, first %q", region, page.name, sh.Title, sh.Key, len(sh.Items), first)
				if page.name == "charts" && firsts[region] == "" {
					firsts[region] = first
				}
				for _, it := range sh.Items {
					if p := it.Playlist; p != nil && strings.HasPrefix(p.ID, media.ID(media.SourceYouTube, "SS")) {
						t.Logf("%s %s: Shorts playlist %s %q", region, page.name, p.ID, p.Title)
					}
				}
			}
		}
		cancel()
	}
	seen := map[string]string{}
	for region, first := range firsts {
		if other, ok := seen[first]; ok {
			t.Errorf("the charts of %s and %s start alike, with %q", region, other, first)
		}
		seen[first] = region
	}
}

// itemName is what an item of a shelf is called.
func itemName(it media.Item) string {
	switch {
	case it.Track != nil:
		return it.Track.Title
	case it.Album != nil:
		return it.Album.Title
	case it.Artist != nil:
		return it.Artist.Name
	case it.Playlist != nil:
		return it.Playlist.Title
	}
	return string(it.Kind)
}
