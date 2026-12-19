package spotify

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// TestSavedTracksSayWhenTheyWereSaved is #1249: the songs the Web API
// gives as liked carry the time Spotify says the user saved them, and one
// whose time is missing or isn't one has none.
func TestSavedTracksSayWhenTheyWereSaved(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"total":3,"items":[
			{"added_at":"2026-12-01T10:30:00Z","track":{"id":"a","name":"A","type":"track"}},
			{"added_at":"","track":{"id":"b","name":"B","type":"track"}},
			{"added_at":"later","track":{"id":"c","name":"C","type":"track"}}]}`))
	}))
	defer srv.Close()
	c := testClient(t, srv)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	got, total, err := c.SavedTracks(ctx, 0)
	if err != nil || total != 3 || len(got) != 3 {
		t.Fatalf("SavedTracks = %v, %d, %v", got, total, err)
	}
	want := time.Date(2026, 12, 1, 10, 30, 0, 0, time.UTC).UnixMilli()
	if got[0].Added != want || got[1].Added != 0 || got[2].Added != 0 {
		t.Errorf("times %d, %d, %d; want %d, 0, 0", got[0].Added, got[1].Added, got[2].Added, want)
	}
}
