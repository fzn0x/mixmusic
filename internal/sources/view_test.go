package sources

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestViews reads a transcode from two places at once, beside the reader:
// each waits for the bytes it hasn't, its size is known once it came whole,
// and a wait ends with its context.
func TestViews(t *testing.T) {
	data := audio(200 << 10)
	rest := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Write(data[:100<<10])
		w.(http.Flusher).Flush()
		<-rest
		w.Write(data[100<<10:])
	}))
	defer srv.Close()
	r := open(t, Stream{URL: srv.URL}, Options{})

	short, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := r.Size(short); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("the size of what is still made: %v", err)
	}
	late := r.View(short)
	late.Seek(150<<10, io.SeekStart)
	if n, err := late.Read(make([]byte, 10)); n != 0 || !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a read past what came = %d, %v", n, err)
	}
	head := make([]byte, 1000)
	if _, err := io.ReadFull(r.View(t.Context()), head); err != nil || !bytes.Equal(head, data[:1000]) {
		t.Errorf("the head, as it comes: %v", err)
	}
	var wg sync.WaitGroup
	for _, from := range []int64{0, 150 << 10} {
		wg.Go(func() {
			v := r.View(t.Context())
			v.Seek(from, io.SeekStart)
			if got, err := io.ReadAll(v); err != nil || !bytes.Equal(got, data[from:]) {
				t.Errorf("a view from %d read %d bytes, %v", from, len(got), err)
			}
		})
	}
	close(rest)
	wg.Wait()
	if size, err := r.Size(t.Context()); size != int64(len(data)) || err != nil || r.Err() != nil {
		t.Errorf("the size = %d, %v, %v", size, err, r.Err())
	}
	v := r.View(t.Context())
	if at, err := v.Seek(-4, io.SeekEnd); at != int64(len(data)-4) || err != nil {
		t.Errorf("Seek(-4, end) = %d, %v", at, err)
	}
	if pos, _ := r.Seek(0, io.SeekCurrent); pos != 0 {
		t.Errorf("the views moved the reader to %d", pos)
	}
	r.Close()
	if _, err := v.Read(head); err == nil {
		t.Error("a view read a closed reader")
	}
}

// TestViewsOnce has views far apart read what is downloaded once, though the
// source answers byte ranges: neither takes the download from the other.
func TestViewsOnce(t *testing.T) {
	data := audio(3 << 20)
	f := &fileServer{data: data}
	srv := httptest.NewServer(f)
	defer srv.Close()
	r := open(t, Stream{URL: srv.URL}, Options{Once: true})
	var wg sync.WaitGroup
	for _, from := range []int64{2 << 20, 0} {
		wg.Go(func() {
			v := r.View(t.Context())
			v.Seek(from, io.SeekStart)
			if got, err := io.ReadAll(v); err != nil || !bytes.Equal(got, data[from:]) {
				t.Errorf("a view from %d read %d bytes, %v", from, len(got), err)
			}
		})
	}
	wg.Wait()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.ranges) != 0 {
		t.Errorf("asked for %q, beside the whole", f.ranges)
	}
}

// TestRanged reads the parts of a file asked for, signed in, and nothing of
// the rest, and asks again for one whose connection was lost.
func TestRanged(t *testing.T) {
	data := audio(4 << 20)
	f := &fileServer{data: data}
	var lose atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if lose.Add(-1) == 0 {
			panic(http.ErrAbortHandler)
		}
		f.ServeHTTP(w, r)
	}))
	defer srv.Close()
	s := Stream{URL: srv.URL + "/song", Original: true, Authorize: func(r *http.Request) { r.Header.Set("Authorization", "secret") }}
	r := Ranged(t.Context(), http.DefaultClient, s, -1)
	defer r.Close()
	if size, err := r.Seek(0, io.SeekEnd); size != int64(len(data)) || err != nil {
		t.Fatalf("the size = %d, %v", size, err)
	}
	lose.Store(1)
	r.Seek(3<<20, io.SeekStart)
	got := make([]byte, 300<<10)
	if _, err := io.ReadFull(r, got); err != nil || !bytes.Equal(got, data[3<<20:3<<20+300<<10]) {
		t.Errorf("the part asked for: %v", err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.ranges) == 0 || len(f.ranges) > 4 || f.ranges[0] != "bytes=0-262143" || !strings.HasPrefix(f.ranges[1], "bytes=3145728-") {
		t.Errorf("asked for %v", f.ranges)
	}
	if f.header.Get("Authorization") != "secret" {
		t.Error("a part was asked for without the sign-in")
	}
}

// TestRangedCutShort asks again for the start of a file whose connection was
// lost after the source answered.
func TestRangedCutShort(t *testing.T) {
	data := audio(1 << 20)
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if asked.Add(1) == 1 {
			w.Header().Set("Content-Range", "bytes 0-262143/1048576")
			w.Header().Set("Content-Length", "262144")
			w.WriteHeader(http.StatusPartialContent)
			w.Write(data[:1000])
			w.(http.Flusher).Flush()
			panic(http.ErrAbortHandler)
		}
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
	}))
	defer srv.Close()
	r := Ranged(t.Context(), http.DefaultClient, Stream{URL: srv.URL, Original: true}, -1)
	defer r.Close()
	if size, err := r.Seek(0, io.SeekEnd); size != int64(len(data)) || err != nil || asked.Load() != 2 {
		t.Errorf("the size = %d, %v, asked %d times", size, err, asked.Load())
	}
}

// TestRangedRefused tells apart a source without byte ranges, one that
// refuses, whose answer it gives, and one that doesn't answer, whose error
// doesn't tell the sign-in an address carries.
func TestRangedRefused(t *testing.T) {
	data := audio(1 << 20)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/whole":
			w.Write(data)
		case "/small":
			w.Header().Set("Content-Length", "100")
			w.Write(data[:100])
		default:
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	defer srv.Close()
	size := func(path string) (int64, error) {
		s := Stream{URL: srv.URL + path, Original: true, Authorize: func(r *http.Request) { r.URL.RawQuery = "t=secret" }}
		r := Ranged(t.Context(), http.DefaultClient, s, -1)
		defer r.Close()
		return r.Seek(0, io.SeekEnd)
	}
	if _, err := size("/whole"); !errors.Is(err, ErrNoRanges) {
		t.Errorf("a source without ranges: %v", err)
	}
	if n, err := size("/small"); n != 100 || err != nil {
		t.Errorf("a file smaller than a part = %d, %v", n, err)
	}
	var refused *StatusError
	if _, err := size("/refused"); !errors.As(err, &refused) || refused.Status != http.StatusUnauthorized {
		t.Errorf("a refusal: %v", err)
	}
	srv.Close()
	if _, err := size("/gone"); err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("a source that doesn't answer: %v", err)
	}
}
