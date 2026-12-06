package spotify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

// playlistWrites is a fake Spotify that makes playlists and takes adds to
// them, failing an add of a batch whose first item fails names, as many
// times as it says, with status; it records each request's method, path
// and body.
type playlistWrites struct {
	mu       sync.Mutex
	fails    map[string]int
	status   int
	requests []playlistWrite
}

type playlistWrite struct {
	method, path string
	body         map[string]any
}

func (p *playlistWrites) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	json.NewDecoder(r.Body).Decode(&body)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.requests = append(p.requests, playlistWrite{r.Method, r.URL.Path, body})
	if r.URL.Path == "/me/playlists" {
		fmt.Fprint(w, `{"id": "pNew", "external_urls": {"spotify": "https://open.spotify.com/playlist/pNew"}}`)
		return
	}
	uris, _ := body["uris"].([]any)
	if first, _ := uris[0].(string); p.fails[first] > 0 {
		p.fails[first]--
		w.WriteHeader(p.status)
		fmt.Fprintf(w, `{"error": {"status": %d, "message": "No"}}`, p.status)
		return
	}
	fmt.Fprint(w, `{"snapshot_id": "s1"}`)
}

func (p *playlistWrites) asked() []playlistWrite {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]playlistWrite(nil), p.requests...)
}

// trackURIs are n made-up track URIs.
func trackURIs(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("spotify:track:t%03d", i)
	}
	return out
}

// noAddWaits makes the adds that failed wait for nothing, for the test.
func noAddWaits(t *testing.T) {
	t.Helper()
	was := addWaits
	addWaits = []time.Duration{0, 0}
	t.Cleanup(func() { addWaits = was })
}

// TestCreatePlaylist makes a private playlist by Create Playlist's route.
func TestCreatePlaylist(t *testing.T) {
	api := &playlistWrites{}
	srv := httptest.NewServer(api)
	t.Cleanup(srv.Close)
	c := testClient(t, srv)
	if _, _, err := c.CreatePlaylist(context.Background(), "  "); err == nil {
		t.Error("made a playlist without a name")
	}
	id, link, err := c.CreatePlaylist(context.Background(), " Queue, 13 November ")
	if err != nil || id != "pNew" || link != "https://open.spotify.com/playlist/pNew" {
		t.Fatalf("CreatePlaylist = %q, %q, %v", id, link, err)
	}
	got := api.asked()
	if len(got) != 1 || got[0].method != http.MethodPost || got[0].path != "/me/playlists" ||
		got[0].body["name"] != "Queue, 13 November" || got[0].body["public"] != false {
		t.Errorf("asked %+v", got)
	}
}

// TestAddItemsBatches adds 250 tracks in 3 requests of at most 100, in
// their order.
func TestAddItemsBatches(t *testing.T) {
	api := &playlistWrites{}
	srv := httptest.NewServer(api)
	t.Cleanup(srv.Close)
	added, err := testClient(t, srv).AddItems(context.Background(), "p1", trackURIs(250))
	if err != nil || added != 250 {
		t.Fatalf("AddItems = %d, %v", added, err)
	}
	got := api.asked()
	if len(got) != 3 {
		t.Fatalf("%d requests, want 3", len(got))
	}
	for i, want := range []struct {
		n     int
		first string
	}{{100, "spotify:track:t000"}, {100, "spotify:track:t100"}, {50, "spotify:track:t200"}} {
		uris, _ := got[i].body["uris"].([]any)
		if got[i].path != "/playlists/p1/items" || len(uris) != want.n || uris[0] != want.first {
			t.Errorf("request %d: %s with %d, the first %v", i, got[i].path, len(uris), uris[0])
		}
	}
}

// TestAddItemsTriesAgain tries an add Spotify failed again, up to 3 times,
// and stops at a batch that still fails, with how many went in before; an
// add Spotify refuses isn't tried again.
func TestAddItemsTriesAgain(t *testing.T) {
	noAddWaits(t)
	api := &playlistWrites{fails: map[string]int{"spotify:track:t000": 2, "spotify:track:t100": 3}, status: http.StatusBadGateway}
	srv := httptest.NewServer(api)
	t.Cleanup(srv.Close)
	c := testClient(t, srv)
	added, err := c.AddItems(context.Background(), "p1", trackURIs(150))
	if err == nil || added != 100 {
		t.Fatalf("AddItems = %d, %v; want 100 and an error", added, err)
	}
	if n := len(api.asked()); n != 6 {
		t.Errorf("%d requests, want 3 of each batch", n)
	}

	api = &playlistWrites{fails: map[string]int{"spotify:track:t000": 3}, status: http.StatusForbidden}
	srv2 := httptest.NewServer(api)
	t.Cleanup(srv2.Close)
	if _, err := testClient(t, srv2).AddItems(context.Background(), "p1", trackURIs(2)); !errors.Is(err, ErrPlaylistRefused) || len(api.asked()) != 1 {
		t.Errorf("refused: %v, after %d requests", err, len(api.asked()))
	}
}
