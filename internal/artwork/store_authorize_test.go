package artwork

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestStoreAuthorizes adds the sign-in to the request of a cover that
// asks for one: the host hears it, and what the store keeps on disk names
// the address alone.
func TestStoreAuthorizes(t *testing.T) {
	h := newHost(t)
	dir := t.TempDir()
	s, _, _ := testStore(t, dir, 1<<20, h.srv)
	s.Authorize = func(req *http.Request) {
		q := req.URL.Query()
		q.Set("t", "secret-token")
		req.URL.RawQuery = q.Encode()
	}
	var heard string
	h.set(func(w http.ResponseWriter, r *http.Request) {
		heard = r.URL.Query().Get("t")
		w.Header().Set("Content-Type", "image/png")
		w.Write(blue)
	})
	if got := mustBytes(t, s, h.srv.URL+"/rest/getCoverArt?id=al1&size=600"); !bytes.Equal(got, blue) {
		t.Fatalf("got %d bytes", len(got))
	}
	if heard != "secret-token" {
		t.Errorf("the host heard t=%q", heard)
	}
	s.Close()
	filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if b, _ := os.ReadFile(path); bytes.Contains(b, []byte("secret-token")) {
				t.Errorf("%s keeps the sign-in", strings.TrimPrefix(path, dir))
			}
		}
		return nil
	})
}
