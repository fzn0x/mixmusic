package stream

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

// awayWriter is an answer whose first write has the card go, as one
// ejected while a song plays from the cache on it.
type awayWriter struct {
	header http.Header
	body   bytes.Buffer
	first  func()
}

func (w *awayWriter) Header() http.Header { return w.header }
func (w *awayWriter) WriteHeader(int)     {}
func (w *awayWriter) Write(p []byte) (int, error) {
	if w.first != nil {
		w.first()
		w.first = nil
	}
	return w.body.Write(p)
}

// TestCacheAway closes the files the cache serves and writes on a card
// that goes, keeps nothing there while it's away, and serves its tracks
// again once it's back (#1440).
func TestCacheAway(t *testing.T) {
	card := t.TempDir()
	c := NewCache(filepath.Join(card, "downloads", "audio"), Unlimited)
	audio := bytes.Repeat([]byte("a"), 100_000)
	if !c.Put("w3XzgjlKFjc", "audio/webm", audio) {
		t.Fatal("the cache took nothing")
	}
	// Writing another as the card goes drops it.
	w := c.Begin("aaaaaaaaaaa", "audio/webm", 10)
	if w == nil {
		t.Fatal("the cache keeps nothing")
	}
	w.Write([]byte("12345"))

	served := &awayWriter{header: http.Header{}}
	served.first = func() { c.SetAway(card, true) }
	c.Serve(served, httptest.NewRequest("GET", "/yt/w3XzgjlKFjc", nil), "w3XzgjlKFjc")
	if served.body.Len() >= len(audio) {
		t.Errorf("served %d bytes of %d after the card went", served.body.Len(), len(audio))
	}
	w.Write([]byte("67890"))
	w.Commit()
	c.mu.Lock()
	open := len(c.open)
	c.mu.Unlock()
	if open != 0 {
		t.Errorf("%d files stay open", open)
	}
	if c.Has("w3XzgjlKFjc") || c.Serve(httptest.NewRecorder(), httptest.NewRequest("GET", "/yt/w3XzgjlKFjc", nil), "w3XzgjlKFjc") {
		t.Error("served from a card that's away")
	}
	if c.Begin("bbbbbbbbbbb", "audio/webm", 10) != nil {
		t.Error("kept audio on a card that's away")
	}

	c.SetAway(card, false)
	if !c.Has("w3XzgjlKFjc") {
		t.Error("back, the track is gone")
	}
	if c.Has("aaaaaaaaaaa") {
		t.Error("kept a track whose writing the card's going cut")
	}
	rec := httptest.NewRecorder()
	if !c.Serve(rec, httptest.NewRequest("GET", "/yt/w3XzgjlKFjc", nil), "w3XzgjlKFjc") || !bytes.Equal(rec.Body.Bytes(), audio) {
		t.Errorf("back, served %d bytes", rec.Body.Len())
	}
}
