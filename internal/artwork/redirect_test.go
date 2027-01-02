package artwork

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// TestKeepTokens takes a Plex server's token off the store's redirect to
// another host, as a proxy's sign-in page, and keeps it to the same host.
func TestKeepTokens(t *testing.T) {
	var mu sync.Mutex
	var got []string
	heard := func(r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		got = append(got, r.Header.Get("X-Plex-Token"))
	}
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { heard(r) }))
	defer other.Close()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/away":
			http.Redirect(w, r, other.URL+"/signin", http.StatusFound)
		case "/here":
			http.Redirect(w, r, srv.URL+"/landed", http.StatusFound)
		default:
			heard(r)
		}
	}))
	defer srv.Close()
	client := NewStore(t.TempDir(), 1<<20).HTTP
	for _, path := range []string{"/away", "/here"} {
		req, _ := http.NewRequest(http.MethodGet, srv.URL+path, nil)
		req.Header.Set("X-Plex-Token", "secret")
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 2 || got[0] != "" || got[1] != "secret" {
		t.Errorf("the tokens the redirects reached: %q", got)
	}
}
