package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"sync"
	"testing"

	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/youtube"
)

// TestYouTubeShelfMore asks YouTube Music for the page a shelf's More
// button opens, by its ID and parameters, and gives its shelves; a shelf
// that opens no page asks for nothing.
func TestYouTubeShelfMore(t *testing.T) {
	var (
		mu    sync.Mutex
		asked []map[string]any
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		asked = append(asked, body)
		mu.Unlock()
		if r.URL.Path != "/youtubei/v1/browse" {
			http.NotFound(w, r)
			return
		}
		w.Write(recorded(t, "explore"))
	}))
	defer srv.Close()
	yt := youtube.New()
	yt.BaseURL = srv.URL
	c := &Catalog{&App{youtube: yt}}
	ctx := context.Background()

	shelves, err := c.YouTubeShelfMore(ctx, "FEmusic_moods_and_genres_category", "ggMPOg1uX1JOQWZFeDByc2Jm")
	if err != nil {
		t.Fatal(err)
	}
	if len(shelves) == 0 {
		t.Fatal("the page gave no shelves")
	}
	for _, sh := range shelves {
		if sh.Source != media.SourceYouTube || len(sh.Items) == 0 {
			t.Errorf("shelf %q of %s has %d items", sh.Title, sh.Source, len(sh.Items))
		}
	}
	mu.Lock()
	gotAsked := append([]map[string]any{}, asked...)
	mu.Unlock()
	if len(gotAsked) != 1 {
		t.Fatalf("asked YouTube Music %d times, want 1", len(gotAsked))
	}
	if gotAsked[0]["browseId"] != "FEmusic_moods_and_genres_category" || gotAsked[0]["params"] != "ggMPOg1uX1JOQWZFeDByc2Jm" {
		t.Errorf("asked for %v with params %v", gotAsked[0]["browseId"], gotAsked[0]["params"])
	}

	if shelves, err := c.YouTubeShelfMore(ctx, "", "ggMPOg1uX1JOQWZFeDByc2Jm"); err == nil {
		t.Errorf("a shelf that opens no page gave %d shelves and no error", len(shelves))
	}
	mu.Lock()
	nAsked := len(asked)
	mu.Unlock()
	if nAsked != 1 {
		t.Errorf("asked YouTube Music %d times, once for no page", nAsked)
	}
}

// TestRecentTracks gives the tracks played last, each once, as many as
// asked for: more than the 16 the Recently played shelf holds.
func TestRecentTracks(t *testing.T) {
	lib, err := library.Open(filepath.Join(t.TempDir(), "library.json"))
	if err != nil {
		t.Fatal(err)
	}
	c := &Catalog{&App{library: lib, settings: testSettings(t)}}
	if got := c.RecentTracks(80); len(got) != 0 {
		t.Fatalf("a new library played %d tracks", len(got))
	}
	for i := range 20 {
		n := strconv.Itoa(i)
		if err := lib.RecordPlay(media.Track{ID: "yt:" + n, Source: media.SourceYouTube, Title: "Song " + n}); err != nil {
			t.Fatal(err)
		}
	}
	// One played again counts once, and comes first.
	if err := lib.RecordPlay(media.Track{ID: "yt:3", Source: media.SourceYouTube, Title: "Song 3"}); err != nil {
		t.Fatal(err)
	}
	shelf := c.LocalShelves()
	if len(shelf) == 0 || shelf[0].Key != "recent" || len(shelf[0].Items) == 0 {
		t.Fatalf("the Recently played shelf: %+v", shelf)
	}
	all := c.RecentTracks(120)
	if len(all) <= len(shelf[0].Items) {
		t.Errorf("RecentTracks(120) = %d, want more than shelf's %d", len(all), len(shelf[0].Items))
	}
	if len(all) != 20 || all[0].ID != "yt:3" || all[1].ID != "yt:19" || all[19].ID != "yt:0" {
		t.Errorf("RecentTracks(120) = %d tracks, from %q, want the 20 played, yt:3 first", len(all), shelfTrackIDs(all))
	}
	if got := c.RecentTracks(17); len(got) != 17 || got[16].ID != all[16].ID {
		t.Errorf("RecentTracks(17) = %d tracks, want 17, the same as the first of all", len(got))
	}
}

// shelfTrackIDs are the IDs of tracks, in order.
func shelfTrackIDs(tracks []media.Track) []string {
	out := make([]string, len(tracks))
	for i, t := range tracks {
		out[i] = t.ID
	}
	return out
}
