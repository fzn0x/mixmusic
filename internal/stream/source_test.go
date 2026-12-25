package stream

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestSourceReadsWhole(t *testing.T) {
	var minGen atomic.Int32
	size := chunkSize + 54321
	srv, data := upstream(t, size, &minGen)
	p := testProxy(srv, size)
	p.Cache = NewCache(t.TempDir(), 1<<30)
	s, err := p.Open(context.Background(), testID, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got, err := io.ReadAll(s)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("%d bytes of %d, %v", len(got), size, err)
	}
	// The proxy keeps the track once it sent the end, which the reader may
	// read first.
	deadline := time.Now().Add(5 * time.Second)
	for !p.Cache.Has(testID) {
		if time.Now().After(deadline) {
			t.Fatal("the track read whole is not in the cache")
		}
		time.Sleep(10 * time.Millisecond)
	}
	// From the cache, the same.
	s2, err := p.Open(context.Background(), testID, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	if got, err := io.ReadAll(s2); err != nil || !bytes.Equal(got, data) {
		t.Errorf("from the cache: %d bytes, %v", len(got), err)
	}
}

func TestSourceSeeks(t *testing.T) {
	var minGen atomic.Int32
	size := 100000
	srv, data := upstream(t, size, &minGen)
	s, err := testProxy(srv, size).Open(context.Background(), testID, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	buf := make([]byte, 1000)
	for _, at := range []int64{90000, 10, 50000, 0, 99000} {
		if pos, err := s.Seek(at, io.SeekStart); pos != at || err != nil {
			t.Fatalf("Seek(%d) = %d, %v", at, pos, err)
		}
		if _, err := io.ReadFull(s, buf); err != nil || !bytes.Equal(buf, data[at:at+1000]) {
			t.Fatalf("at %d: %v", at, err)
		}
	}
	if pos, err := s.Seek(-500, io.SeekEnd); pos != int64(size)-500 || err != nil {
		t.Errorf("Seek from the end = %d, %v", pos, err)
	}
	if _, err := s.Seek(-1, io.SeekStart); err == nil {
		t.Error("a negative position seeked")
	}
}

func TestSourceRefused(t *testing.T) {
	var minGen atomic.Int32
	minGen.Store(1 << 30) // every URL expired
	srv, _ := upstream(t, 1000, &minGen)
	_, err := testProxy(srv, 1000).Open(context.Background(), testID, nil)
	if err == nil {
		t.Fatal("a refused stream opened")
	}
	if strings.HasPrefix(err.Error(), "stream:") || err.Error() == ErrLoad.Error() {
		t.Errorf("the error %q doesn't say why in plain words", err)
	}
}

// stallingUpstream serves its first chunk, then holds the next ones until
// release closes.
func stallingUpstream(t *testing.T, size int, release chan struct{}) *httptest.Server {
	t.Helper()
	data := make([]byte, size)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Range"), "bytes=0-") {
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
		}
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestSourceInterruptsAWaitingRead(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	size := chunkSize + 1000
	srv := stallingUpstream(t, size, release)
	var interrupt atomic.Bool
	s, err := testProxy(srv, size).Open(context.Background(), testID, interrupt.Load)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.Seek(chunkSize+10, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	read := make(chan error, 1)
	go func() {
		_, err := s.Read(make([]byte, 10))
		read <- err
	}()
	select {
	case err := <-read:
		t.Fatalf("the read beyond what came returned %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	interrupt.Store(true)
	s.Wake()
	select {
	case err := <-read:
		if !errors.Is(err, ErrInterrupted) {
			t.Errorf("the interrupted read returned %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the interrupted read still waits")
	}
}

// TestSourceCloseStopsTheDownload closes a source while its second chunk
// waits upstream: the request for it is called off. Close waits for that
// request to be under way, rather than for a time that a busy machine can
// take to download the first chunk.
func TestSourceCloseStopsTheDownload(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	size := chunkSize + 1000
	var canceled atomic.Bool
	asked := make(chan struct{}, 1)
	inner := stallingUpstream(t, size, release)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Range"), "bytes=0-") {
			select {
			case asked <- struct{}{}:
			default:
			}
		}
		req, _ := http.NewRequestWithContext(r.Context(), r.Method, inner.URL+r.URL.String(), nil)
		req.Header = r.Header
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			canceled.Store(r.Context().Err() != nil)
			return
		}
		defer resp.Body.Close()
		for k, v := range resp.Header {
			w.Header()[k] = v
		}
		w.WriteHeader(resp.StatusCode)
		io.Copy(w, resp.Body)
	}))
	defer srv.Close()
	s, err := testProxy(srv, size).Open(context.Background(), testID, nil)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-asked: // the second chunk waits upstream
	case <-time.After(10 * time.Second):
		t.Fatal("the second chunk was never asked for")
	}
	s.Close()
	if _, err := s.Read(make([]byte, 10)); err == nil {
		t.Error("read after Close")
	}
	deadline := time.Now().Add(5 * time.Second)
	for !canceled.Load() {
		if time.Now().After(deadline) {
			t.Fatal("the download goes on after Close")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// heldUpstream serves size bytes of audio with range requests, holding the
// first request from byte from until the test ends; holding closes once it
// holds it.
func heldUpstream(t *testing.T, size int, from int64) (srv *httptest.Server, data []byte, holding chan struct{}) {
	t.Helper()
	data = make([]byte, size)
	rng := rand.New(rand.NewPCG(1, 2))
	for i := range data {
		data[i] = byte(rng.Uint32())
	}
	release := make(chan struct{})
	holding = make(chan struct{})
	var held atomic.Bool
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.Header.Get("Range"), fmt.Sprintf("bytes=%d-", from)) && held.CompareAndSwap(false, true) {
			close(holding)
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
		}
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
	}))
	t.Cleanup(func() {
		close(release)
		srv.Close()
	})
	return srv, data, holding
}

// within fails the test unless read returns within a few seconds.
func within(t *testing.T, what string, read func() error) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- read() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("%s waits for the download", what)
	}
}

func TestSourceJumpsAhead(t *testing.T) {
	size := 3*chunkSize + 5000
	// The download's second chunk never comes.
	srv, data, holding := heldUpstream(t, size, chunkSize)
	s, err := testProxy(srv, size).Open(context.Background(), testID, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	select {
	case <-holding:
	case <-time.After(5 * time.Second):
		t.Fatal("the download didn't ask for its second chunk")
	}
	readAt := func(at int64) {
		t.Helper()
		if _, err := s.Seek(at, io.SeekStart); err != nil {
			t.Fatal(err)
		}
		buf := make([]byte, 1000)
		within(t, fmt.Sprint("the read at ", at), func() error {
			if _, err := io.ReadFull(s, buf); err != nil {
				return err
			}
			if !bytes.Equal(buf, data[at:at+1000]) {
				return errors.New("other bytes")
			}
			return nil
		})
	}
	// Far ahead, the download starts again there, and goes on to the end.
	readAt(2*chunkSize + 100)
	readAt(int64(size) - 1000)
	// The first download stopped: what it left out comes when read.
	readAt(chunkSize + 10)
	if _, err := s.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	within(t, "reading it whole", func() error {
		got, err := io.ReadAll(s)
		if err == nil && !bytes.Equal(got, data) {
			err = fmt.Errorf("%d other bytes of %d", len(got), size)
		}
		return err
	})
}

// TestSourcePutTakesRoomOnce puts the bytes of a song as they come, and
// checks that they aren't copied over and over as they do (#1705): where the
// first of them went, the rest follow, up to roomAtOnce.
func TestSourcePutTakesRoomOnce(t *testing.T) {
	part := make([]byte, 32<<10)
	for _, tc := range []struct {
		name            string
		off, size, room int64
	}{
		{"a song", 0, 5_000_001, 5_000_001},
		{"the rest of it", 4_000_000, 5_000_001, 1_000_001},
		{"an hour", 0, 60 << 20, roomAtOnce},
		{"the end of an hour", 50 << 20, 60 << 20, 10 << 20},
	} {
		s := &Source{size: tc.size}
		s.put(tc.off, part)
		data := s.spans[0].data
		if int64(cap(data)) < tc.room || int64(cap(data)) > tc.room+tc.room/8 {
			t.Errorf("%s: room for %d bytes at first, not %d", tc.name, cap(data), tc.room)
		}
		for off := tc.off + int64(len(part)); off < tc.off+tc.room; off += int64(len(part)) {
			s.put(off, part[:min(int64(len(part)), tc.off+tc.room-off)])
		}
		if got := s.spans[0]; int64(len(got.data)) != tc.room || &got.data[0] != &data[0] {
			t.Errorf("%s: %d bytes of %d came, copied elsewhere: %v", tc.name, len(got.data), tc.room, &got.data[0] != &data[0])
		}
	}
	// What a download left gives its room back, and takes it again, once, as
	// another goes on from there.
	s := &Source{size: 5_000_001}
	s.put(0, part)
	s.fit(int64(len(part)))
	if n := cap(s.spans[0].data); n > 2*len(part) {
		t.Errorf("room for %d bytes once the download left", n)
	}
	s.put(int64(len(part)), part)
	if n := int64(cap(s.spans[0].data)); len(s.spans) != 1 || n < s.size || n > s.size+s.size/8 {
		t.Errorf("%d spans, with room for %d bytes as it goes on, not %d", len(s.spans), n, s.size)
	}
	// A size not known yet, and long audio, which is held a window of, take
	// what comes.
	for _, size := range []int64{-1, longAudio} {
		s := &Source{size: size}
		s.put(0, part)
		if n := cap(s.spans[0].data); n > 2*len(part) {
			t.Errorf("room for %d bytes at first, of %d", n, size)
		}
	}
}

// TestSourceSeeksGiveRoomBack seeks far ahead in long songs, each time
// before much came, and checks that what the seeks leave behind takes the
// memory of what came, not of what was to come.
func TestSourceSeeksGiveRoomBack(t *testing.T) {
	const size, part, step = 24 << 20, 128 << 10, 4 << 20
	data := make([]byte, size)
	for i := range data {
		data[i] = byte(i >> 12)
	}
	done := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A slow network: each answer brings part, then waits.
		http.ServeContent(&slowly{ResponseWriter: w, left: part, stop: r.Context().Done(), done: done}, r, "", time.Time{}, bytes.NewReader(data))
	}))
	defer srv.Close()
	defer close(done)
	s, err := testProxy(srv, size).Open(context.Background(), testID, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for at := int64(0); at < size; at += step {
		buf := make([]byte, 1000)
		if _, err := s.Seek(at, io.SeekStart); err != nil {
			t.Fatal(err)
		}
		within(t, fmt.Sprint("the read at ", at), func() error {
			if _, err := io.ReadFull(s, buf); err != nil {
				return err
			}
			if !bytes.Equal(buf, data[at:at+int64(len(buf))]) {
				return errors.New("other bytes")
			}
			return nil
		})
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	came, room := 0, 0
	for _, sp := range s.spans {
		came += len(sp.data)
		room += cap(sp.data)
	}
	if most := 2*came + roomAtOnce; len(s.spans) < size/step || room > most {
		t.Errorf("%d spans, with room for %d bytes, %d of which came; at most %d", len(s.spans), room, came, most)
	}
}

// slowly writes the first left bytes of an answer, then waits for stop or
// done.
type slowly struct {
	http.ResponseWriter
	left       int
	stop, done <-chan struct{}
}

func (w *slowly) Write(b []byte) (int, error) {
	if w.left <= 0 {
		w.ResponseWriter.(http.Flusher).Flush()
		select {
		case <-w.stop:
		case <-w.done:
		}
		return 0, io.ErrClosedPipe
	}
	w.left -= len(b)
	return w.ResponseWriter.Write(b)
}

// BenchmarkSourcePut is what the bytes of a song of 5 MB take as they come.
func BenchmarkSourcePut(b *testing.B) {
	b.ReportAllocs()
	part := make([]byte, 32<<10)
	for b.Loop() {
		s := &Source{size: 5_000_000}
		for off := int64(0); off < s.size; off += int64(len(part)) {
			s.put(off, part[:min(int64(len(part)), s.size-off)])
		}
	}
}

func TestSourcePutKeepsSpansApart(t *testing.T) {
	const size = 1000
	rng := rand.New(rand.NewPCG(3, 4))
	data := make([]byte, size)
	for i := range data {
		data[i] = byte(rng.Uint32())
	}
	for round := range 500 {
		s := &Source{}
		have := make([]bool, size)
		for range 1 + rng.IntN(12) {
			off := rng.IntN(size)
			n := rng.IntN(min(size-off, 200) + 1)
			s.put(int64(off), data[off:off+n])
			for i := off; i < off+n; i++ {
				have[i] = true
			}
		}
		got := make([]bool, size)
		for i, sp := range s.spans {
			if len(sp.data) == 0 || (i > 0 && s.spans[i-1].end() >= sp.off) {
				t.Fatalf("round %d: span %d at %d of %d bytes, after one ending at %d", round, i, sp.off, len(sp.data), s.spans[max(i-1, 0)].end())
			}
			if !bytes.Equal(sp.data, data[sp.off:sp.end()]) {
				t.Fatalf("round %d: span %d holds other bytes", round, i)
			}
			for j := sp.off; j < sp.end(); j++ {
				got[j] = true
			}
		}
		if !slices.Equal(got, have) {
			t.Fatalf("round %d: the spans hold other bytes than those put", round)
		}
		for off := range size {
			end := off
			for end < size && have[end] {
				end++
			}
			if r := s.reach(int64(off)); r != int64(end) {
				t.Fatalf("round %d: reach(%d) = %d, want %d", round, off, r, end)
			}
		}
	}
}
