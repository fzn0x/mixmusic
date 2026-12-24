package spotify

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// TestPlaycounts reads how many times a track played where the website's
// API says it, as a string, and none where it says nothing it can read.
func TestPlaycounts(t *testing.T) {
	c, _ := newWebFake(t, func(op string, _ gqlReq, w http.ResponseWriter, _ *http.Request) {
		if op != "queryArtistOverview" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var items []string
		for i, count := range []string{`"playcount":"521824596",`, `"playcount":7,`, `"playcount":"",`, `"playcount":null,`, ``} {
			items = append(items, fmt.Sprintf(`{"track":{%s"uri":"spotify:track:t%d","name":"Kite %d"}}`, count, i, i))
		}
		fmt.Fprintf(w, `{"data":{"artistUnion":{"uri":"spotify:artist:a1","profile":{"name":"The Kites"},"discography":{"topTracks":{"items":[%s]}}}}}`, strings.Join(items, ","))
	})
	a, err := c.Artist(context.Background(), "a1")
	if err != nil {
		t.Fatal(err)
	}
	var got []int64
	for _, tr := range a.TopTracks {
		got = append(got, tr.Plays)
	}
	if fmt.Sprint(got) != "[521824596 7 0 0 0]" {
		t.Errorf("the top tracks played %v", got)
	}
}

// TestTrackPlaysTakesNewHashes gets every count after Spotify changed the
// query's hash, which the first track asked for takes from the registry:
// asked for together, one would stop the other as it does.
func TestTrackPlaysTakesNewHashes(t *testing.T) {
	c, _ := newWebFake(t, func(_ string, req gqlReq, w http.ResponseWriter, _ *http.Request) {
		if req.Extensions.PersistedQuery.SHA256Hash != "new" {
			w.WriteHeader(http.StatusPreconditionFailed)
			return
		}
		fmt.Fprintf(w, `{"data":{"trackUnion":{"__typename":"Track","uri":%q,"name":"Kite","playcount":"77"}}}`, req.Variables["uri"])
	})
	registry := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(50 * time.Millisecond)
		fmt.Fprint(w, `{"operations":{"getTrack":{"hash":"new","status":"verified"}}}`)
	}))
	defer registry.Close()
	c.HashesURL = registry.URL
	if got := c.TrackPlays(context.Background(), []string{"a", "b", "c", "d"}); len(got) != 4 || got["d"] != 77 {
		t.Errorf("after the hash changed, the counts are %v", got)
	}
}

// TestTrackPlays asks for the counts of a search's tracks one by one,
// passes over one that is gone or fails, and stops asking as Spotify refuses, with
// what came (#1579).
func TestTrackPlays(t *testing.T) {
	var asked atomic.Int32
	c, _ := newWebFake(t, func(op string, req gqlReq, w http.ResponseWriter, _ *http.Request) {
		id := strings.TrimPrefix(req.Variables["uri"].(string), "spotify:track:")
		switch asked.Add(1); id {
		case "gone":
			fmt.Fprint(w, `{"data":{"trackUnion":{"__typename":"NotFound"}}}`)
		case "error":
			fmt.Fprint(w, `{"data":null,"errors":[{"message":"no such track"}]}`)
		case "broken":
			w.WriteHeader(http.StatusBadGateway)
		case "refused":
			w.WriteHeader(http.StatusForbidden)
		default:
			fmt.Fprintf(w, `{"data":{"trackUnion":{"__typename":"Track","uri":"spotify:track:%s","name":"Kite","playcount":"%d"}}}`, id, 1000+len(id))
		}
	})
	ctx := context.Background()
	if got, want := c.TrackPlays(ctx, []string{"error", "broken", "a", "gone", "bb"}), (map[string]int64{"a": 1001, "bb": 1002}); !maps.Equal(got, want) {
		t.Errorf("counts %v, want %v", got, want)
	}
	asked.Store(0)
	ids := []string{"refused"}
	for i := range 40 {
		ids = append(ids, fmt.Sprintf("t%d", i))
	}
	c.TrackPlays(ctx, ids)
	if n := asked.Load(); n == 0 || n > 20 {
		t.Errorf("%d tracks asked for past a refusal", n)
	}
	// An app's Client ID has no counts to ask for.
	asked.Store(0)
	c.SetToken(Token{AccessToken: "APP"})
	if got := c.TrackPlays(ctx, []string{"a"}); len(got) != 0 || asked.Load() != 0 {
		t.Errorf("the Web API's counts are %v, asked %d times", got, asked.Load())
	}
}
