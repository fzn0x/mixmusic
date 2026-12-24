package stream

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// twoQualities is a proxy whose yt-dlp finds another file of a video for
// each quality, the best one longer than the data saver's. Neither goes
// past its first chunk until it's asked for a range beyond it, so that a
// read far ahead starts a download of its own; refused, once set, has
// YouTube refuse the best one's URL.
func twoQualities(t *testing.T) (p *Proxy, best, saver []byte, refused *atomic.Bool) {
	t.Helper()
	best, saver = make([]byte, 3*chunkSize+5000), make([]byte, 3*chunkSize-7000)
	for i := range best {
		best[i] = byte(i*7) | 1
	}
	for i := range saver {
		saver[i] = byte(i*7) &^ 1
	}
	refused = new(atomic.Bool)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data := saver
		if r.URL.Path == "/best" {
			data = best
			if refused.Load() {
				w.WriteHeader(http.StatusForbidden)
				return
			}
		}
		if strings.HasPrefix(r.Header.Get("Range"), fmt.Sprintf("bytes=%d-", chunkSize)) {
			<-r.Context().Done()
			return
		}
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
	}))
	t.Cleanup(srv.Close)
	r := NewResolver(nil, "")
	r.Run = func(context.Context, ...string) ([]byte, error) {
		name, size := "best", len(best)
		if r.Quality() != QualityBest {
			name, size = "saver", len(saver)
		}
		return fmt.Appendf(nil, `{"url": "%s/%s?expire=%d", "ext": "webm", "acodec": "opus", "filesize": %d}`,
			srv.URL, name, time.Now().Add(6*time.Hour).Unix(), size), nil
	}
	return NewProxy(r), best, saver, refused
}

// TestSourceKeepsItsStream reads far ahead in a song whose other quality,
// or a download, came to be meanwhile, as a phone that leaves the Wi-Fi with
// Data saver on mobile data on changes the quality: the song goes on in the
// file it started with, and never joins the two (#1593).
func TestSourceKeepsItsStream(t *testing.T) {
	const at = 2*chunkSize + 100
	open := func(t *testing.T, p *Proxy) *Source {
		t.Helper()
		s, err := p.Open(context.Background(), testID, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		return s
	}
	read := func(t *testing.T, s *Source) (got []byte, err error) {
		t.Helper()
		if _, err := s.Seek(at, io.SeekStart); err != nil {
			t.Fatal(err)
		}
		got = make([]byte, 1000)
		within(t, "the read far ahead", func() error { _, err = io.ReadFull(s, got); return nil })
		return got, err
	}
	t.Run("another quality", func(t *testing.T) {
		p, best, saver, _ := twoQualities(t)
		s := open(t, p)
		p.Resolver.SetQuality(QualitySaver)
		if got, err := read(t, s); err != nil || !bytes.Equal(got, best[at:at+1000]) {
			t.Errorf("the song goes on in other bytes, of the other quality: %v, %v", bytes.Equal(got, saver[at:at+1000]), err)
		}
		if got, err := read(t, open(t, p)); err != nil || !bytes.Equal(got, saver[at:at+1000]) {
			t.Errorf("the song played again isn't of the new quality: %v", err)
		}
	})
	t.Run("a download", func(t *testing.T) {
		p, best, saver, _ := twoQualities(t)
		kept := keptStore{}
		p.Kept = kept
		s := open(t, p)
		kept[testID] = string(saver)
		if got, err := read(t, s); err != nil || !bytes.Equal(got, best[at:at+1000]) {
			t.Errorf("the song goes on in other bytes, of the download: %v, %v", bytes.Equal(got, saver[at:at+1000]), err)
		}
	})
	t.Run("its stream refused", func(t *testing.T) {
		p, _, saver, refused := twoQualities(t)
		s := open(t, p)
		p.Resolver.SetQuality(QualitySaver)
		refused.Store(true)
		// The player starts the song again where it was.
		if got, err := read(t, s); !errors.Is(err, ErrLoad) {
			t.Errorf("the song goes on past its stream: %v, of the other quality: %v", err, bytes.Equal(got, saver[at:at+1000]))
		}
		if got, err := read(t, open(t, p)); err != nil || !bytes.Equal(got, saver[at:at+1000]) {
			t.Errorf("the song doesn't start again: %v", err)
		}
	})
	t.Run("a download gone", func(t *testing.T) {
		// What it started with was on this computer, and is no more.
		p, best, _, _ := twoQualities(t)
		s := open(t, p)
		s.mu.Lock()
		s.stream, s.size = nil, s.size-1
		s.mu.Unlock()
		if got, err := read(t, s); !errors.Is(err, ErrLoad) {
			t.Errorf("a file of another size goes on: %v, %v", err, bytes.Equal(got, best[at:at+1000]))
		}
	})
}
