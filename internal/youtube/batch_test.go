package youtube

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// noBatchWaits makes the writes of batches wait for nothing, for the test.
func noBatchWaits(t *testing.T) {
	t.Helper()
	fresh, waits := freshWait, batchWaits
	freshWait, batchWaits = 0, []time.Duration{0, 0}
	t.Cleanup(func() { freshWait, batchWaits = fresh, waits })
}

// batchYouTube is a YouTube Music that answers each write with answer, of
// its endpoint and body, and records the writes.
func batchYouTube(t *testing.T, answer func(endpoint string, body map[string]any) (int, any)) (*Client, func() []recorded) {
	t.Helper()
	var (
		mu  sync.Mutex
		got []recorded
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		var body map[string]any
		json.Unmarshal(data, &body)
		mu.Lock()
		got = append(got, recorded{path: r.URL.Path, body: body})
		mu.Unlock()
		status, v := answer(r.URL.Path[len("/youtubei/v1/"):], body)
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(v)
	}))
	t.Cleanup(srv.Close)
	c := New()
	c.BaseURL = srv.URL
	c.SetCookies(session)
	return c, func() []recorded {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(got)
	}
}

// videos are n made-up video IDs.
func videos(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("v%03d", i)
	}
	return out
}

// addedIn are the videos an edit added, in its order, and whether each
// was added anyway.
func addedIn(body map[string]any) (ids []string, anyway []bool) {
	actions, _ := body["actions"].([]any)
	for _, a := range actions {
		m, _ := a.(map[string]any)
		id, _ := m["addedVideoId"].(string)
		ids = append(ids, id)
		anyway = append(anyway, m["dedupeOption"] == dedupeSkip)
	}
	return ids, anyway
}

// TestCreatePlaylistBatches makes a playlist of 120 videos, one given
// twice, in 3 writes: the first 50 with the playlist itself, then edits
// of 50 and of the 19 left.
func TestCreatePlaylistBatches(t *testing.T) {
	noBatchWaits(t)
	c, writes := batchYouTube(t, func(endpoint string, _ map[string]any) (int, any) {
		if endpoint == "playlist/create" {
			return http.StatusOK, map[string]any{"playlistId": "PLnew"}
		}
		return http.StatusOK, map[string]any{"status": "STATUS_SUCCEEDED"}
	})
	ids := append(videos(119), "v007")
	id, added, err := c.CreatePlaylistOf(context.Background(), "Long drive", ids, media.Private)
	if err != nil || id != "PLnew" || added.Added != 119 || len(added.Held) != 0 {
		t.Fatalf("CreatePlaylistOf = %q, %+v, %v", id, added, err)
	}
	got := writes()
	if len(got) != 3 {
		t.Fatalf("%d writes, want 3", len(got))
	}
	if made, _ := got[0].body["videoIds"].([]any); got[0].path != "/youtubei/v1/playlist/create" || len(made) != 50 || made[0] != "v000" || made[49] != "v049" {
		t.Errorf("made the playlist with %v", got[0].body["videoIds"])
	}
	for i, want := range [][2]string{{"v050", "v099"}, {"v100", "v118"}} {
		w := got[i+1]
		ids, _ := addedIn(w.body)
		if w.path != "/youtubei/v1/browse/edit_playlist" || w.body["playlistId"] != "PLnew" || ids[0] != want[0] || ids[len(ids)-1] != want[1] {
			t.Errorf("edit %d added %v to %v", i+1, ids, w.body["playlistId"])
		}
	}
}

// TestAddVideosTriesAgain tries an edit YouTube turns down again, up to 3
// times: the add goes on once one works, and stops once all 3 fail, with
// what went in before.
func TestAddVideosTriesAgain(t *testing.T) {
	noBatchWaits(t)
	var mu sync.Mutex
	fails := map[string]int{"v000": 2, "v050": 3}
	c, writes := batchYouTube(t, func(_ string, body map[string]any) (int, any) {
		ids, _ := addedIn(body)
		mu.Lock()
		defer mu.Unlock()
		if fails[ids[0]] > 0 {
			fails[ids[0]]--
			return http.StatusInternalServerError, map[string]any{"error": map[string]any{"code": 500}}
		}
		return http.StatusOK, map[string]any{"status": "STATUS_SUCCEEDED"}
	})
	added, err := c.AddVideos(context.Background(), "PLx", videos(120), AddOptions{})
	if err == nil || added.Added != 50 {
		t.Fatalf("AddVideos = %+v, %v; want the first 50 and an error", added, err)
	}
	if n := len(writes()); n != 6 {
		t.Errorf("%d writes, want 3 of the first batch and 3 of the second", n)
	}

	// Signed out, nothing is tried again.
	c.SetCookies(nil)
	before := len(writes())
	if _, err := c.AddVideos(context.Background(), "PLx", videos(3), AddOptions{}); !errors.Is(err, ErrSignedOut) || len(writes()) != before {
		t.Errorf("signed out: %v, %d writes", err, len(writes())-before)
	}
}

// TestAddVideosHeld adds the videos of a batch YouTube refuses for one
// the playlist holds already one by one, leaving that one out, and adds
// them all anyway, in one edit, when asked to.
func TestAddVideosHeld(t *testing.T) {
	noBatchWaits(t)
	dup := fixture(t, "edit-playlist-duplicate").v
	c, writes := batchYouTube(t, func(_ string, body map[string]any) (int, any) {
		ids, anyway := addedIn(body)
		if slices.Contains(ids, "v001") && !anyway[slices.Index(ids, "v001")] {
			return http.StatusOK, dup
		}
		return http.StatusOK, map[string]any{"status": "STATUS_SUCCEEDED"}
	})
	added, err := c.AddVideos(context.Background(), "PLx", videos(3), AddOptions{})
	if err != nil || added.Added != 2 || !slices.Equal(added.Held, []string{"v001"}) {
		t.Fatalf("AddVideos = %+v, %v", added, err)
	}
	if n := len(writes()); n != 4 {
		t.Errorf("%d writes, want the batch, then 3 of one", n)
	}

	before := len(writes())
	added, err = c.AddVideos(context.Background(), "PLx", videos(3), AddOptions{Anyway: true})
	if err != nil || added.Added != 3 || len(added.Held) != 0 {
		t.Fatalf("anyway: %+v, %v", added, err)
	}
	got := writes()[before:]
	if _, anyway := addedIn(got[0].body); len(got) != 1 || !slices.Equal(anyway, []bool{true, true, true}) {
		t.Errorf("anyway: %d writes, the first adding anyway %v", len(got), anyway)
	}
}
