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

// qualities is a proxy whose yt-dlp finds another file of a video for each
// quality, the best one longer than the data saver's. Neither goes past its
// first chunk until it's asked for a range beyond it, so that a read far
// ahead starts a download of its own.
type qualities struct {
	*Proxy
	best, saver []byte
	// runs counts yt-dlp's runs: YouTube refuses the best one's URLs of up
	// to the run refused, and down has it answer nothing.
	runs, refused atomic.Int32
	down          atomic.Bool
	// With a gate, a request of the best one tells asked, and waits for it.
	asked, gate chan struct{}
}

func twoQualities(t *testing.T) *qualities {
	t.Helper()
	q := &qualities{best: make([]byte, 3*chunkSize+5000), saver: make([]byte, 3*chunkSize-7000)}
	for i := range q.best {
		q.best[i] = byte(i*7) | 1
	}
	for i := range q.saver {
		q.saver[i] = byte(i*7) &^ 1
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data := q.saver
		if r.URL.Path == "/best" {
			data = q.best
			if q.gate != nil {
				q.asked <- struct{}{}
				<-q.gate
			}
			var run int32
			fmt.Sscan(r.URL.Query().Get("run"), &run)
			if run <= q.refused.Load() {
				w.WriteHeader(http.StatusForbidden)
				return
			}
		}
		if q.down.Load() || strings.HasPrefix(r.Header.Get("Range"), fmt.Sprintf("bytes=%d-", chunkSize)) {
			<-r.Context().Done()
			return
		}
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
	}))
	t.Cleanup(srv.Close)
	r := NewResolver(nil, "")
	r.Run = func(context.Context, ...string) ([]byte, error) {
		name, itag, size := "best", 774, len(q.best)
		if r.Quality() != QualityBest {
			name, itag, size = "saver", 249, len(q.saver)
		}
		return fmt.Appendf(nil, `{"url": "%s/%s?itag=%d&clen=%d&lmt=17&run=%d&expire=%d", "ext": "webm", "acodec": "opus", "filesize": %d}`,
			srv.URL, name, itag, size, q.runs.Add(1), time.Now().Add(6*time.Hour).Unix(), size), nil
	}
	q.Proxy = NewProxy(r)
	return q
}

// openIt opens the audio of the video.
func (q *qualities) openIt(t *testing.T) *Source {
	t.Helper()
	s, err := q.Open(context.Background(), testID, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// farAhead is where readFar reads: past what a download brings by itself.
const farAhead = 2*chunkSize + 100

func readFar(t *testing.T, s *Source) (got []byte, err error) {
	t.Helper()
	if _, err := s.Seek(farAhead, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	got = make([]byte, 1000)
	within(t, "the read far ahead", func() error { _, err = io.ReadFull(s, got); return nil })
	return got, err
}

// TestSourceKeepsItsStream reads far ahead in a song whose other quality,
// or a download, came to be meanwhile, as a phone that leaves the Wi-Fi with
// Data saver on mobile data on changes the quality: the song goes on in the
// file it started with, and never joins the two (#1593).
func TestSourceKeepsItsStream(t *testing.T) {
	is := func(got, file []byte) bool { return bytes.Equal(got, file[farAhead:farAhead+1000]) }
	t.Run("another quality", func(t *testing.T) {
		q := twoQualities(t)
		s := q.openIt(t)
		q.Resolver.SetQuality(QualitySaver)
		if got, err := readFar(t, s); err != nil || !is(got, q.best) {
			t.Errorf("the song goes on in other bytes, of the other quality: %v, %v", is(got, q.saver), err)
		}
		if got, err := readFar(t, q.openIt(t)); err != nil || !is(got, q.saver) {
			t.Errorf("the song played again isn't of the new quality: %v", err)
		}
	})
	t.Run("a download of another quality", func(t *testing.T) {
		q, kept := twoQualities(t), keptStore{}
		q.Kept = kept
		s := q.openIt(t)
		kept[testID] = string(q.saver)
		if got, err := readFar(t, s); err != nil || !is(got, q.best) {
			t.Errorf("the song goes on in other bytes, of the download: %v, %v", is(got, q.saver), err)
		}
		if s.Local() {
			t.Error("the song that goes on from YouTube is told as the download")
		}
	})
	t.Run("a download of the same file", func(t *testing.T) {
		// It serves the song once YouTube doesn't answer.
		q, kept := twoQualities(t), keptStore{}
		q.Kept = kept
		s := q.openIt(t)
		kept[testID] = string(q.best)
		q.down.Store(true)
		if got, err := readFar(t, s); err != nil || !is(got, q.best) || !s.Local() {
			t.Errorf("the song doesn't go on from the download: %v, local %v", err, s.Local())
		}
	})
	t.Run("a download gone", func(t *testing.T) {
		q, kept := twoQualities(t), keptStore{}
		q.Kept = kept
		kept[testID] = string(q.saver[:chunkSize])
		s := q.openIt(t)
		if _, err := io.ReadAll(s); err != nil {
			t.Fatal(err)
		}
		delete(kept, testID)
		// As where the source lets go of what it read of long audio.
		s.mu.Lock()
		s.spans = nil
		s.mu.Unlock()
		if _, err := s.Seek(0, io.SeekStart); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Read(make([]byte, 10)); !errors.Is(err, errChanged) {
			t.Errorf("a file of another size goes on: %v", err)
		}
	})
	t.Run("its stream refused, another file found", func(t *testing.T) {
		q := twoQualities(t)
		s := q.openIt(t)
		q.Resolver.SetQuality(QualitySaver)
		q.refused.Store(1)
		if got, err := readFar(t, s); !errors.Is(err, errChanged) {
			t.Errorf("the song goes on past its stream: %v, of the other quality: %v", err, is(got, q.saver))
		}
		// The player starts the song again where it was.
		if got, err := readFar(t, q.openIt(t)); err != nil || !is(got, q.saver) {
			t.Errorf("the song doesn't start again: %v", err)
		}
	})
	t.Run("its stream refused, the same file found", func(t *testing.T) {
		q := twoQualities(t)
		s := q.openIt(t)
		q.refused.Store(1)
		if got, err := readFar(t, s); err != nil || !is(got, q.best) || q.runs.Load() < 2 {
			t.Errorf("the song doesn't go on in its file's new URL: %v, %d runs", err, q.runs.Load())
		}
	})
	t.Run("its stream about to expire", func(t *testing.T) {
		q := twoQualities(t)
		s := q.openIt(t)
		s.mu.Lock()
		s.stream.Expires = time.Now().Add(expiryMargin / 2)
		s.mu.Unlock()
		q.Resolver.Forget(testID)
		if got, err := readFar(t, s); err != nil || !is(got, q.best) || q.runs.Load() != 2 {
			t.Errorf("the song goes on in a URL about to expire: %v, %d runs", err, q.runs.Load())
		}
	})
}

// TestRangesKeepTheirFile fails the reads of a song's parts once another
// quality is another file, rather than give parts of both (#1593).
func TestRangesKeepTheirFile(t *testing.T) {
	q := twoQualities(t)
	r, err := q.OpenRanges(context.Background(), testID)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	read := func(at int64) ([]byte, error) {
		got := make([]byte, 1000)
		if _, err := r.Seek(at, io.SeekStart); err != nil {
			return nil, err
		}
		_, err := io.ReadFull(r, got)
		return got, err
	}
	if got, err := read(100); err != nil || !bytes.Equal(got, q.best[100:1100]) {
		t.Fatalf("reading its start: %v", err)
	}
	q.Resolver.SetQuality(QualitySaver)
	if _, err := read(farAhead); !errors.Is(err, errChanged) {
		t.Errorf("reading on after the quality changed: %v", err)
	}
}

// TestSourceOpensInAnotherFile opens a song whose stream YouTube refuses,
// and that is found again as another file, longer or shorter: it's read to
// its own end, and far ahead (#1593).
func TestSourceOpensInAnotherFile(t *testing.T) {
	for _, c := range []struct {
		name        string
		first, then int
	}{{"shorter", 3*chunkSize + 5000, 3*chunkSize - 7000}, {"longer", 3*chunkSize - 7000, 3*chunkSize + 5000}} {
		t.Run(c.name, func(t *testing.T) {
			data := make([]byte, c.then)
			for i := range data {
				data[i] = byte(i * 7)
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/first" {
					w.WriteHeader(http.StatusForbidden)
					return
				}
				http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
			}))
			t.Cleanup(srv.Close)
			var runs atomic.Int32
			r := NewResolver(nil, "")
			r.Run = func(context.Context, ...string) ([]byte, error) {
				name, size := "first", c.first
				if runs.Add(1) > 1 {
					name, size = "then", c.then
				}
				return fmt.Appendf(nil, `{"url": "%s/%s?expire=%d", "ext": "webm", "acodec": "opus", "filesize": %d}`,
					srv.URL, name, time.Now().Add(6*time.Hour).Unix(), size), nil
			}
			p := NewProxy(r)
			open := func() *Source {
				s, err := p.Open(context.Background(), testID, nil)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { s.Close() })
				return s
			}
			s := open()
			if got, err := readFar(t, s); err != nil || !bytes.Equal(got, data[farAhead:farAhead+1000]) {
				t.Errorf("reading far ahead: %v", err)
			}
			if _, err := s.Seek(0, io.SeekStart); err != nil {
				t.Fatal(err)
			}
			if got, err := io.ReadAll(s); err != nil || !bytes.Equal(got, data) {
				t.Errorf("%d bytes of %d, %v", len(got), len(data), err)
			}
		})
	}
}
