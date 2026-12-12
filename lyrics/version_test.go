package lyrics

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"
)

// versionServer answers /get with not found and /search with the records
// of testdata/lrclib-search-lalalostyou.json (what LRCLIB answered for
// NIKI's La La Lost You, 2026-12-12: its lyrics trimmed to two lines)
// whose IDs are in ids.
func versionServer(t *testing.T, ids ...string) *Client {
	t.Helper()
	body, err := os.ReadFile("testdata/lrclib-search-lalalostyou.json")
	if err != nil {
		t.Fatal(err)
	}
	var all []map[string]any
	if err := json.Unmarshal(body, &all); err != nil {
		t.Fatal(err)
	}
	var kept []map[string]any
	for _, r := range all {
		if slices.Contains(ids, strconv.Itoa(int(r["id"].(float64)))) {
			kept = append(kept, r)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/get" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		out, _ := json.Marshal(kept)
		w.Write(out)
	}))
	t.Cleanup(srv.Close)
	c := New("test")
	c.BaseURL = srv.URL
	return c
}

var acoustic = Query{Title: "La La Lost You (Acoustic Version)", Artist: "NIKI", Duration: 209 * time.Second}

// The acoustic version is 209 s: the original's synced lyrics (200 s, 9 s
// off) were taken for it, as LRCLIB's search had them within 12 s.
func TestGetTakesTheVersionOfTheRightLength(t *testing.T) {
	c := versionServer(t, "8842189", "27974698")
	l, err := c.Get(context.Background(), acoustic)
	if err != nil || !l.Synced || l.OtherVersion {
		t.Fatalf("lyrics = %+v, %v; want the 209 s record, synced", l, err)
	}
}

func TestGetShowsAnotherVersionWithoutItsTimes(t *testing.T) {
	c := versionServer(t, "8842189")
	l, err := c.Get(context.Background(), acoustic)
	if err != nil || l.Synced || !l.OtherVersion || len(l.Lines) == 0 {
		t.Fatalf("lyrics = %+v, %v; want the original's words, not synced", l, err)
	}
}

func TestGetKeepsLyricsOfTheSameRecordingSynced(t *testing.T) {
	c := versionServer(t, "8842189")
	q := acoustic
	q.Duration = 202 * time.Second
	l, err := c.Get(context.Background(), q)
	if err != nil || !l.Synced || l.OtherVersion {
		t.Fatalf("lyrics = %+v, %v; want synced within the slack", l, err)
	}
}

func TestSearchRanksTheRightLengthFirst(t *testing.T) {
	c := versionServer(t, "8842189", "35467514", "27974698")
	got, err := c.Search(context.Background(), acoustic)
	if err != nil || len(got) != 3 || got[0].ID != "27974698" {
		t.Fatalf("candidates = %+v, %v; want 27974698 first", got, err)
	}
}

func TestFitEnd(t *testing.T) {
	l := Timed([]Line{{TimeMs: 1000, Text: "a"}, {TimeMs: 230000, Text: "b"}}, "x")
	if got := l.FitEnd(200 * time.Second); got.Synced || !got.OtherVersion {
		t.Errorf("a line at 230 s of a 200 s track: %+v", got)
	}
	if got := l.FitEnd(228 * time.Second); !got.Synced || got.OtherVersion {
		t.Errorf("a line at 230 s of a 228 s track: %+v", got)
	}
	if got := l.FitEnd(0); !got.Synced {
		t.Errorf("a track of no length: %+v", got)
	}
}
