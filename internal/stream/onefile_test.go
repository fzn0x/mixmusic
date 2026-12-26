package stream

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

// part asks the proxy for a part of the song from from, as a device that h
// holds does, and returns what it answers.
func (q *qualities) part(t *testing.T, h *Held, from int) *http.Response {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, Path(testID), nil)
	r.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", from, from+999))
	rec := httptest.NewRecorder()
	rec.Header().Set("transferMode.dlna.org", "Streaming")
	within(t, "a part", func() error { q.ServeHTTP(h.Writer(rec), r); return nil })
	return rec.Result()
}

// againStore is a store of downloads made again, which has the files before
// them too.
type againStore struct {
	keptStore
	before keptStore
}

func (k againStore) ServeReplaced(w http.ResponseWriter, r *http.Request, videoID string, size int64) bool {
	return int64(len(k.before[videoID])) == size && k.before.Serve(w, r, videoID)
}

// TestHeldKeepsItsFile has each part a cast device asks for come from the file
// its first came from, though the quality changed or a download was made
// meanwhile, and fail once that file is gone, rather than give parts of two
// (#1662).
func TestHeldKeepsItsFile(t *testing.T) {
	want := func(t *testing.T, res *http.Response, file []byte, from int) {
		t.Helper()
		var got bytes.Buffer
		got.ReadFrom(res.Body)
		told := fmt.Sprintf("bytes %d-%d/%d", from, from+999, len(file))
		if res.StatusCode != http.StatusPartialContent || res.Header.Get("Content-Range") != told || !bytes.Equal(got.Bytes(), file[from:from+1000]) {
			t.Errorf("from %d it answers %d, %q, the file's bytes: %v", from, res.StatusCode, res.Header.Get("Content-Range"), bytes.Equal(got.Bytes(), file[from:from+1000]))
		}
		if res.Header.Get("transferMode.dlna.org") != "Streaming" {
			t.Errorf("the device's own headers are gone: %v", res.Header)
		}
	}
	t.Run("another quality", func(t *testing.T) {
		q, h := twoQualities(t), NewHeld()
		want(t, q.part(t, h, 0), q.best, 0)
		q.Resolver.SetQuality(QualitySaver)
		want(t, q.part(t, h, farAhead), q.best, farAhead)
		want(t, q.part(t, NewHeld(), farAhead), q.saver, farAhead)
	})
	t.Run("a download of another quality", func(t *testing.T) {
		q, kept, h := twoQualities(t), keptStore{}, NewHeld()
		q.Kept = kept
		want(t, q.part(t, h, 0), q.best, 0)
		kept[testID] = string(q.saver)
		want(t, q.part(t, h, farAhead), q.best, farAhead)
		want(t, q.part(t, NewHeld(), farAhead), q.saver, farAhead)
	})
	t.Run("a download of the same file", func(t *testing.T) {
		q, kept, h := twoQualities(t), keptStore{}, NewHeld()
		q.Kept = kept
		want(t, q.part(t, h, 0), q.best, 0)
		kept[testID] = string(q.best)
		q.down.Store(true)
		want(t, q.part(t, h, farAhead), q.best, farAhead)
	})
	t.Run("a download gone", func(t *testing.T) {
		q, kept, h := twoQualities(t), keptStore{testID: "a song downloaded" + string(make([]byte, 2000))}, NewHeld()
		q.Kept = kept
		if res := q.part(t, h, 0); res.StatusCode != http.StatusPartialContent {
			t.Fatalf("the download answers %d", res.StatusCode)
		}
		if res := q.part(t, h, 5000); res.StatusCode != http.StatusRequestedRangeNotSatisfiable || q.runs.Load() != 0 {
			t.Errorf("past the download's end it answers %d, after %d searches", res.StatusCode, q.runs.Load())
		}
		delete(kept, testID)
		if res := q.part(t, h, 1000); res.StatusCode != http.StatusBadGateway {
			t.Errorf("a file of another size goes on: %d", res.StatusCode)
		}
	})
	t.Run("a download made again", func(t *testing.T) {
		q, kept, h := twoQualities(t), againStore{keptStore{}, keptStore{}}, NewHeld()
		streams := NewHeld()
		q.Kept = kept
		want(t, q.part(t, streams, 0), q.best, 0)
		kept.keptStore[testID] = string(q.saver)
		want(t, q.part(t, h, 0), q.saver, 0)
		// The new one is of the size of neither's file.
		again := q.best[:len(q.best)-1000]
		kept.before[testID], kept.keptStore[testID] = string(q.saver), string(again)
		want(t, q.part(t, h, farAhead), q.saver, farAhead)
		want(t, q.part(t, NewHeld(), farAhead), again, farAhead)
		want(t, q.part(t, streams, farAhead), q.best, farAhead)
		// With the new one removed, a song that starts then isn't given the
		// one before.
		delete(kept.keptStore, testID)
		want(t, q.part(t, NewHeld(), 0), q.best, 0)
		want(t, q.part(t, h, farAhead), q.saver, farAhead)
	})
	t.Run("its stream refused, another file found", func(t *testing.T) {
		q, h := twoQualities(t), NewHeld()
		want(t, q.part(t, h, 0), q.best, 0)
		q.Resolver.SetQuality(QualitySaver)
		q.refused.Store(1)
		for range 3 { // asked again too, as a device may
			if res := q.part(t, h, farAhead); res.StatusCode != http.StatusBadGateway {
				t.Errorf("the song goes on past its stream: %d, %q", res.StatusCode, res.Header.Get("Content-Range"))
			}
		}
		if n := q.runs.Load(); n != 2 {
			t.Errorf("it searched %d times, not once more for all", n)
		}
		q.Resolver.SetQuality(QualityBest)
		want(t, q.part(t, h, farAhead), q.best, farAhead)
	})
	t.Run("two first parts at once", func(t *testing.T) {
		q, h, first := twoQualities(t), NewHeld(), httptest.NewRecorder()
		q.asked, q.gate = make(chan struct{}, 8), make(chan struct{})
		r := httptest.NewRequest(http.MethodGet, Path(testID), nil)
		r.Header.Set("Range", "bytes=0-999")
		done := make(chan struct{})
		go func() {
			defer close(done)
			q.ServeHTTP(h.Writer(first), r)
		}()
		within(t, "the first request", func() error { <-q.asked; return nil })
		q.Resolver.SetQuality(QualitySaver)
		want(t, q.part(t, h, farAhead), q.saver, farAhead)
		close(q.gate)
		within(t, "the first answer", func() error { <-done; return nil })
		if first.Code != http.StatusBadGateway {
			t.Errorf("the other request gets another file: %d, %d bytes", first.Code, first.Body.Len())
		}
	})
}
