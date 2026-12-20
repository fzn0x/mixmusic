package sources

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// audio is n bytes that start as a FLAC file does, each telling its place.
func audio(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i * 7)
	}
	copy(b, "fLaC")
	return b
}

// fileServer serves data as a server serves a file: whole, or the range
// asked, and it counts the ranges asked for and keeps the header of the
// last request. With hold, an answer of the whole brings its first 64 KiB
// and holds back the rest until hold closes, or the request ends.
type fileServer struct {
	data   []byte
	hold   chan struct{}
	mu     sync.Mutex
	ranges []string
	header http.Header
}

func (f *fileServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	if rg := r.Header.Get("Range"); rg != "" {
		f.ranges = append(f.ranges, rg)
	}
	f.header = r.Header.Clone()
	f.mu.Unlock()
	w.Header().Set("Content-Type", "audio/flac")
	if f.hold != nil && r.Header.Get("Range") == "" {
		w.Header().Set("Accept-Ranges", "bytes")
		w.Header().Set("Content-Length", strconv.Itoa(len(f.data)))
		w.Write(f.data[:min(len(f.data), 64<<10)])
		w.(http.Flusher).Flush()
		select {
		case <-f.hold:
		case <-r.Context().Done():
		}
		return
	}
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(f.data))
}

func open(t *testing.T, s Stream, o Options) *Reader {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	r, err := Open(ctx, http.DefaultClient, s, o)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { r.Close() })
	return r
}

// TestReaderOriginal reads an original file whole, seeks back and on, and
// hands what came to Keep once it came whole, with the type its first
// bytes tell. Each request is authorized as the Stream says.
func TestReaderOriginal(t *testing.T) {
	data := audio(300 << 10)
	f := &fileServer{data: data}
	srv := httptest.NewServer(f)
	defer srv.Close()
	kept := make(chan string, 1)
	var got []byte
	r := open(t, Stream{URL: srv.URL, Authorize: func(req *http.Request) { req.Header.Set("Authorization", "MediaBrowser Token=\"x\"") }, Original: true},
		Options{Keep: func(b []byte, mime string) { got = b; kept <- mime }})
	all, err := io.ReadAll(r)
	if err != nil || !bytes.Equal(all, data) {
		t.Fatalf("ReadAll = %d bytes, %v; want %d", len(all), err, len(data))
	}
	if n, err := r.Seek(-10, io.SeekEnd); err != nil || n != int64(len(data)-10) {
		t.Fatalf("Seek(-10, end) = %d, %v", n, err)
	}
	if _, err := r.Seek(1000, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 4)
	if _, err := io.ReadFull(r, b); err != nil || !bytes.Equal(b, data[1000:1004]) {
		t.Fatalf("read at 1000 = %x, %v", b, err)
	}
	select {
	case mime := <-kept:
		if mime != "audio/flac" || !bytes.Equal(got, data) {
			t.Errorf("Keep got %d bytes of %q", len(got), mime)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Keep wasn't given the audio")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.header.Get("Authorization") != "MediaBrowser Token=\"x\"" {
		t.Errorf("the header went as %v", f.header)
	}
}

// roundTrip is an http.RoundTripper of a function.
type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

// heldBody gives r's bytes, then holds back the end of its answer until
// release closes.
type heldBody struct {
	r       io.Reader
	release chan struct{}
}

func (b *heldBody) Read(p []byte) (int, error) {
	n, err := b.r.Read(p)
	if err == io.EOF {
		<-b.release
	}
	return n, err
}

func (b *heldBody) Close() error { return nil }

// TestReaderKeepsOnceWhole reads an original to its end and closes the
// reader while the connection that brought it hasn't ended yet: the audio
// came whole, so Keep is given it all the same. internal/app's
// TestServerPlays, which closes the reader once it read the end, saw its
// track miss the offline cache now and then.
func TestReaderKeepsOnceWhole(t *testing.T) {
	data := audio(100 << 10)
	release := make(chan struct{})
	defer close(release)
	client := &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode:    http.StatusOK,
			Header:        http.Header{"Content-Type": {"audio/flac"}, "Accept-Ranges": {"bytes"}},
			ContentLength: int64(len(data)),
			Body:          &heldBody{r: bytes.NewReader(data), release: release},
			Request:       req,
		}, nil
	})}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	kept := make(chan []byte, 1)
	r, err := Open(ctx, client, Stream{URL: "http://music.test/song", Original: true},
		Options{Keep: func(b []byte, _ string) { kept <- b }})
	if err != nil {
		t.Fatal(err)
	}
	all, err := io.ReadAll(r)
	r.Close()
	if err != nil || !bytes.Equal(all, data) {
		t.Fatalf("ReadAll = %d bytes, %v", len(all), err)
	}
	select {
	case b := <-kept:
		if !bytes.Equal(b, data) {
			t.Errorf("Keep got %d bytes", len(b))
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Keep wasn't given the audio that came whole")
	}
}

// TestReaderJumps reads far ahead of the download of an original with a
// range request, as a decoder that reads the end of a file first does,
// and comes back to its start.
func TestReaderJumps(t *testing.T) {
	data := audio(8 << 20)
	// The download is held at 64 KiB: one that came near the end before
	// the read would be read, with no range asked for.
	f := &fileServer{data: data, hold: make(chan struct{})}
	srv := httptest.NewServer(f)
	defer srv.Close()
	defer close(f.hold)
	r := open(t, Stream{URL: srv.URL, Original: true}, Options{})
	if _, err := r.Seek(-64, io.SeekEnd); err != nil {
		t.Fatal(err)
	}
	tail := make([]byte, 64)
	if _, err := io.ReadFull(r, tail); err != nil || !bytes.Equal(tail, data[len(data)-64:]) {
		t.Fatalf("the tail = %v", err)
	}
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	head := make([]byte, 4)
	if _, err := io.ReadFull(r, head); err != nil || string(head) != "fLaC" {
		t.Fatalf("the head = %q, %v", head, err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.ranges) == 0 || !strings.HasPrefix(f.ranges[0], "bytes=") {
		t.Errorf("no range was asked for: %v", f.ranges)
	}
}

// TestReaderTranscode reads a transcode, which comes as it is made, of no
// size and without ranges: the end is waited for, and is where it stopped.
func TestReaderTranscode(t *testing.T) {
	data := audio(200 << 10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "" {
			t.Errorf("a transcode was asked for a range: %s", r.Header.Get("Range"))
		}
		w.Header().Set("Content-Type", "audio/mpeg")
		fl := w.(http.Flusher)
		for i := 0; i < len(data); i += 16 << 10 {
			w.Write(data[i:min(len(data), i+16<<10)])
			fl.Flush()
			time.Sleep(5 * time.Millisecond)
		}
	}))
	defer srv.Close()
	r := open(t, Stream{URL: srv.URL}, Options{})
	size, err := r.Seek(0, io.SeekEnd)
	if err != nil || size != int64(len(data)) {
		t.Fatalf("Seek(0, end) = %d, %v; want %d", size, err, len(data))
	}
	r.Seek(0, io.SeekStart)
	all, err := io.ReadAll(r)
	if err != nil || !bytes.Equal(all, data) {
		t.Fatalf("ReadAll = %d bytes, %v", len(all), err)
	}
}

// TestReaderCloseWaitsForKeep closes a transcode read whole while Keep
// still writes it: Close returns once Keep did, as the folder Keep writes
// in may go once Close returned, as internal/app's TestServerQuality's
// temporary folders did, now and then, while the cache wrote in them.
func TestReaderCloseWaitsForKeep(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Write(audio(4 << 10))
	}))
	defer srv.Close()
	release := make(chan struct{})
	var kept bool
	r := open(t, Stream{URL: srv.URL}, Options{Keep: func([]byte, string) {
		<-release
		kept = true
	}})
	if _, err := io.ReadAll(r); err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(20*time.Millisecond, func() { close(release) })
	r.Close()
	if !kept {
		t.Error("Close returned before Keep did")
	}
}

// TestReaderRefused tells a refusal, by its status, and a server that
// doesn't answer, at once.
func TestReaderRefused(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "no", http.StatusUnauthorized)
	}))
	defer srv.Close()
	_, err := Open(context.Background(), http.DefaultClient, Stream{URL: srv.URL, Original: true}, Options{})
	var se *StatusError
	if !errors.As(err, &se) || se.Status != http.StatusUnauthorized {
		t.Errorf("Open of a refusal = %v", err)
	}
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	start := time.Now()
	if _, err := Open(context.Background(), http.DefaultClient, Stream{URL: gone.URL, Original: true}, Options{}); err == nil {
		t.Error("Open of a server that's gone worked")
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Errorf("Open of a server that's gone took %v", d)
	}
}

// TestReaderInterrupted stops a read that waits, once interrupted.
func TestReaderInterrupted(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("OggS"))
		w.(http.Flusher).Flush()
		<-release
	}))
	defer srv.Close()
	defer close(release)
	var stop sync.Mutex
	stopped := false
	r := open(t, Stream{URL: srv.URL}, Options{Interrupted: func() bool { stop.Lock(); defer stop.Unlock(); return stopped }})
	b := make([]byte, 4)
	if _, err := io.ReadFull(r, b); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := r.Read(b)
		done <- err
	}()
	time.Sleep(50 * time.Millisecond)
	stop.Lock()
	stopped = true
	stop.Unlock()
	r.Wake()
	select {
	case err := <-done:
		if !errors.Is(err, ErrInterrupted) {
			t.Errorf("Read = %v, want ErrInterrupted", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the read went on waiting")
	}
}

func TestSniff(t *testing.T) {
	for in, want := range map[string]string{
		"fLaC\x00":                 "audio/flac",
		"OggS\x00":                 "audio/ogg",
		"RIFF\x00\x00\x00\x00WAVE": "audio/wav",
		"\x00\x00\x00\x20ftypM4A ": "audio/mp4",
		"ID3\x04":                  "audio/mpeg",
		"\xff\xfb\x90":             "audio/mpeg",
		"\xff\xf1\x50":             "", // ADTS
		"<html>":                   "",
	} {
		if got := sniff([]byte(in)); got != want {
			t.Errorf("sniff(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPlayable(t *testing.T) {
	for suffix, want := range map[string]bool{"flac": true, "mp3": true, "opus": true, "m4a": true, "wma": false, "ape": false, "dsf": false, "": false} {
		if got := Playable(suffix); got != want {
			t.Errorf("Playable(%q) = %v", suffix, got)
		}
	}
}
