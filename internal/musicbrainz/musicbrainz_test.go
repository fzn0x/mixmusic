package musicbrainz

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fake is a web service that answers paths with bodies, and keeps what it
// was asked.
func fake(t *testing.T, answers map[string]string) (*Client, *[]*http.Request, *sync.Mutex) {
	t.Helper()
	var mu sync.Mutex
	var asked []*http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r)
		mu.Unlock()
		key := r.URL.Path
		if q := r.URL.Query().Get("query"); q != "" {
			key += "?" + q
		}
		body, ok := answers[key]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if body == "503" {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return &Client{BaseURL: srv.URL + "/ws/2/", UserAgent: "MixMusic/test (https://github.com/fzn0x/mixmusic)", Every: 20 * time.Millisecond},
		&asked, &mu
}

// TestArtistGenres looks an artist up with its genres, in JSON, the most
// voted first, naming MixMusic.
func TestArtistGenres(t *testing.T) {
	c, asked, mu := fake(t, map[string]string{
		"/ws/2/artist/mbid-1": `{"id": "mbid-1", "name": "North Pier", "genres": [
			{"name": "dream pop", "count": 2, "id": "g1", "disambiguation": ""},
			{"name": "shoegaze", "count": 5, "id": "g2", "disambiguation": ""}]}`,
	})
	got, err := c.ArtistGenres(context.Background(), "mbid-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Name != "shoegaze" || got[1].Name != "dream pop" {
		t.Errorf("genres %+v", got)
	}
	mu.Lock()
	defer mu.Unlock()
	r := (*asked)[0]
	if q := r.URL.Query(); q.Get("inc") != "genres" || q.Get("fmt") != "json" || r.Header.Get("User-Agent") != "MixMusic/test (https://github.com/fzn0x/mixmusic)" {
		t.Errorf("asked %s with %q", r.URL, r.Header.Get("User-Agent"))
	}
}

// TestFindArtist takes the one artist a search scores 100, or else the
// one named exactly so, and none of two alike.
func TestFindArtist(t *testing.T) {
	c, asked, mu := fake(t, map[string]string{
		`/ws/2/artist?artist:"Beyonce"`:    `{"artists": [{"id": "b1", "name": "Beyoncé", "score": 100}, {"id": "b2", "name": "Beyonce Tribute", "score": 60}]}`,
		`/ws/2/artist?artist:"Low"`:        `{"artists": [{"id": "l1", "name": "Low", "score": "100"}, {"id": "l2", "name": "Low", "score": "100"}]}`,
		`/ws/2/artist?artist:"Kites"`:      `{"artists": [{"id": "k1", "name": "The Kites", "score": 90}, {"id": "k2", "name": "kites", "score": 88}]}`,
		`/ws/2/artist?artist:"Say \"Hi\""`: `{"artists": []}`,
	})
	for name, want := range map[string]string{"Beyonce": "b1", "Low": "", "Kites": "k2", `Say "Hi"`: ""} {
		got, err := c.FindArtist(context.Background(), name)
		if err != nil || got != want {
			t.Errorf("%s: found %q, %v, want %q", name, got, err, want)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(*asked) != 4 {
		t.Errorf("asked %d times", len(*asked))
	}
}

// TestOneRequestASecond waits between requests, and tells a turned away
// one apart.
func TestOneRequestASecond(t *testing.T) {
	c, _, _ := fake(t, map[string]string{"/ws/2/artist/busy": "503", "/ws/2/artist/ok": `{"genres": []}`})
	c.Every = 200 * time.Millisecond
	start := time.Now()
	if _, err := c.ArtistGenres(context.Background(), "busy"); err != ErrBusy {
		t.Errorf("a 503 is %v", err)
	}
	if _, err := c.ArtistGenres(context.Background(), "ok"); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took < 200*time.Millisecond {
		t.Errorf("two requests in %v", took)
	}
	if g, err := c.ArtistGenres(context.Background(), "gone"); err != nil || len(g) != 0 {
		t.Errorf("an artist gone: %v, %v", g, err)
	}
	if !strings.HasPrefix(apiURL, "https://musicbrainz.org/ws/2/") {
		t.Errorf("the web service is at %s", apiURL)
	}
}
