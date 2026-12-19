package radio

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// instant is the back-off of tests: none.
func instant(int) time.Duration { return time.Millisecond }

// station serves a stream of n audio bytes, counting up, with the blocks
// of metadata after each interval bytes, then closes the connection.
func station(interval, n int, blocks []string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		audio := make([]byte, n)
		for i := range audio {
			audio[i] = byte(i)
		}
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Header().Set("icy-name", "Test FM")
		w.Header().Set("icy-genre", "Jazz")
		w.Header().Set("icy-br", "128")
		if interval > 0 && r.Header.Get("Icy-MetaData") == "1" {
			w.Header().Set("icy-metaint", fmt.Sprint(interval))
			w.Write(icyBody(interval, audio, blocks))
			return
		}
		w.Write(audio)
	}
}

func readN(t *testing.T, s *Stream, n int) []byte {
	t.Helper()
	out := make([]byte, 0, n)
	buf := make([]byte, 100)
	for len(out) < n {
		m, err := s.Read(buf[:min(len(buf), n-len(out))])
		out = append(out, buf[:m]...)
		if err != nil {
			t.Fatalf("read after %d bytes: %v", len(out), err)
		}
	}
	return out
}

func TestStreamReadsAudioAndTitlesAtTheirPlace(t *testing.T) {
	var gotUA atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA.Store(r.Header.Get("User-Agent"))
		station(1000, 3000, []string{"StreamTitle='A - One';", "StreamTitle='B - Two';"})(w, r)
	}))
	defer srv.Close()
	var mu sync.Mutex
	var titles []string
	var s *Stream
	var at []int64
	var err error
	s, err = Open(context.Background(), srv.URL, Options{UserAgent: "MixMusic-test/1", Wait: instant,
		OnTitle: func(m Meta) { mu.Lock(); titles = append(titles, m.Title); at = append(at, s.Pos()); mu.Unlock() }})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if gotUA.Load() != "MixMusic-test/1" {
		t.Errorf("User-Agent = %v", gotUA.Load())
	}
	info := s.Info()
	if info.Name != "Test FM" || info.Genre != "Jazz" || info.Bitrate != 128 || info.MetaInt != 1000 {
		t.Errorf("info = %+v", info)
	}
	got := readN(t, s, 3000)
	for i, b := range got {
		if b != byte(i) {
			t.Fatalf("byte %d = %d: the metadata is in the audio", i, b)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(titles) != 2 || titles[0] != "A - One" || titles[1] != "B - Two" {
		t.Fatalf("titles = %q", titles)
	}
	// Each came once the reader reached its place, not before.
	if at[0] < 1000 || at[1] < 2000 {
		t.Errorf("titles told at %v, want at or after 1000 and 2000", at)
	}
}

func TestStreamAsksForMetadataAndPlainStreamsHaveNone(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Icy-MetaData") != "1" {
			t.Errorf("no Icy-MetaData header")
		}
		w.Header().Set("Content-Type", "audio/ogg")
		w.Write([]byte("OggS-audio"))
	}))
	defer srv.Close()
	s, err := Open(context.Background(), srv.URL, Options{Wait: instant, OnTitle: func(Meta) { t.Error("a title") }})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if got := string(readN(t, s, 10)); got != "OggS-audio" {
		t.Fatalf("got %q", got)
	}
}

func TestStreamFollowsAPlaylist(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/live.pls", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/x-scpls")
		fmt.Fprintf(w, "[playlist]\nNumberOfEntries=2\nFile1=http://%s/dead\nFile2=http://%s/stream\n", r.Host, r.Host)
	})
	mux.HandleFunc("/dead", func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) })
	mux.HandleFunc("/stream", station(0, 500, nil))
	srv := httptest.NewServer(mux)
	defer srv.Close()
	s, err := Open(context.Background(), srv.URL+"/live.pls", Options{Wait: instant})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if !strings.HasSuffix(s.Info().Address, "/stream") {
		t.Errorf("address = %q, want the stream's", s.Info().Address)
	}
	readN(t, s, 500)
}

func TestOpenRefusesWhatIsNoStream(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, "<html></html>")
	})
	mux.HandleFunc("/hls", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		io.WriteString(w, "#EXTM3U\n#EXT-X-VERSION:3\n#EXT-X-TARGETDURATION:6\nseg.aac\n")
	})
	mux.HandleFunc("/empty.m3u", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "#EXTM3U\n") })
	mux.HandleFunc("/gone", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNotFound) })
	srv := httptest.NewServer(mux)
	defer srv.Close()
	var se *StatusError
	for _, c := range []struct {
		path string
		is   func(error) bool
	}{
		{"/page", func(err error) bool { return errors.Is(err, ErrNotStream) }},
		{"/hls", func(err error) bool { return errors.Is(err, ErrHLS) }},
		{"/empty.m3u", func(err error) bool { return errors.Is(err, ErrNotStream) }},
		{"/gone", func(err error) bool { return errors.As(err, &se) && se.Status == 404 }},
	} {
		_, err := Open(context.Background(), srv.URL+c.path, Options{Wait: instant})
		if err == nil || !c.is(err) {
			t.Errorf("%s: err = %v", c.path, err)
		}
	}
	for _, bad := range []string{"", "ftp://a.example/x", "rtsp://a.example/x", "not a url", "http://"} {
		if _, err := Open(context.Background(), bad, Options{Wait: instant}); !errors.Is(err, ErrNotStream) {
			t.Errorf("Open(%q) err = %v, want ErrNotStream", bad, err)
		}
	}
}

func TestStreamReconnectsAfterADropAndSaysSo(t *testing.T) {
	defer func(was time.Duration) { stableFor = was }(stableFor)
	stableFor = 50 * time.Millisecond
	var conns atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := conns.Add(1)
		w.Header().Set("Content-Type", "audio/mpeg")
		// The first connection gives 100 bytes and drops, the second fails once, the third goes on.
		switch n {
		case 1:
			w.Write(make([]byte, 100))
		case 2:
			w.WriteHeader(http.StatusServiceUnavailable)
		default:
			b := make([]byte, 100)
			for i := range b {
				b[i] = 1
			}
			w.Write(b)
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		}
	}))
	defer srv.Close()
	var mu sync.Mutex
	var states []State
	s, err := Open(context.Background(), srv.URL, Options{Wait: instant, OnState: func(st State) { mu.Lock(); states = append(states, st); mu.Unlock() }})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got := readN(t, s, 200)
	if got[99] != 0 || got[100] != 1 {
		t.Fatalf("the second connection's bytes do not follow the first's: %v %v", got[99], got[100])
	}
	if r := s.Restarts(); len(r) < 1 || r[0] != 100 {
		t.Errorf("restarts = %v, want the first at 100", r)
	}
	// It is back once the connection held for a while.
	deadline := time.Now().Add(5 * time.Second)
	for {
		mu.Lock()
		n := len(states)
		mu.Unlock()
		if n >= 3 || time.Now().After(deadline) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(states) < 3 || !states[0].Dropped || states[0].Attempt != 1 || !states[1].Dropped || states[1].Attempt != 2 || states[2].Dropped {
		t.Fatalf("states = %+v, want drop, drop again, back", states)
	}
	if states[0].Err == nil || states[0].Wait <= 0 {
		t.Errorf("a drop tells its cause and wait: %+v", states[0])
	}
}

// TestAFlappingStationIsNotBackEachTime has a station that connects and
// drops at once tell it was lost, and never that it is back, and give up
// after the tries: the attempts aren't counted anew by each short
// connection.
func TestAFlappingStationIsNotBackEachTime(t *testing.T) {
	var conns atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conns.Add(1)
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Write([]byte("abc"))
	}))
	defer srv.Close()
	var mu sync.Mutex
	back := 0
	s, err := Open(context.Background(), srv.URL, Options{Wait: func(int) time.Duration { return 0 }, OnState: func(st State) {
		if !st.Dropped {
			mu.Lock()
			back++
			mu.Unlock()
		}
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	buf := make([]byte, 64)
	var last error
	for last == nil {
		_, last = s.Read(buf)
	}
	if !errors.Is(last, ErrGone) {
		t.Fatalf("err = %v, want ErrGone: a station that drops at once is given up", last)
	}
	mu.Lock()
	defer mu.Unlock()
	if back != 0 {
		t.Errorf("told it was back %d times", back)
	}
	if n := conns.Load(); n > 2+maxAttempts {
		t.Errorf("connections = %d", n)
	}
}

// TestPausedPlayerIsNoLostStation has a stream whose reader paused longer
// than the stall timeout stay as it is: the buffer's wait is not the
// station's silence, and a drop meanwhile is a quiet restart.
func TestPausedPlayerIsNoLostStation(t *testing.T) {
	var conns atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := conns.Add(1)
		w.Header().Set("Content-Type", "audio/mpeg")
		chunk := make([]byte, 16<<10)
		for sent := 0; r.Context().Err() == nil; sent++ {
			if _, err := w.Write(chunk); err != nil {
				return
			}
			w.(http.Flusher).Flush()
			// The first connection is dropped by its station while the
			// player is paused.
			if n == 1 && sent == 60 {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
	}))
	defer srv.Close()
	var mu sync.Mutex
	var states []State
	s, err := Open(context.Background(), srv.URL, Options{Wait: instant, Stall: 150 * time.Millisecond,
		OnState: func(st State) { mu.Lock(); states = append(states, st); mu.Unlock() }})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	readN(t, s, 1000)
	// Paused for well past the stall timeout, the buffer full, the station
	// dropping the connection meanwhile.
	time.Sleep(900 * time.Millisecond)
	readN(t, s, 1500<<10)
	deadline := time.Now().Add(5 * time.Second)
	for conns.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if conns.Load() < 2 {
		t.Fatalf("the drop was not followed by a connection: %d", conns.Load())
	}
	mu.Lock()
	defer mu.Unlock()
	if len(states) != 0 {
		t.Errorf("states after a pause and a drop: %+v, want none", states)
	}
}

// TestAPlaylistOfUnreachableStationsIsTriedAFewTimes has a .pls of a
// thousand entries fail within the opening's deadline, after the few it
// tries.
func TestAPlaylistOfUnreachableStationsIsTriedAFewTimes(t *testing.T) {
	var hits atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/big.pls", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/x-scpls")
		var b strings.Builder
		b.WriteString("[playlist]\n")
		for i := range 1000 {
			fmt.Fprintf(&b, "File%d=http://%s/dead%d\n", i+1, r.Host, i)
		}
		io.WriteString(w, b.String())
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	start := time.Now()
	_, err := Open(context.Background(), srv.URL+"/big.pls", Options{Wait: instant, Timeout: 5 * time.Second})
	if err == nil {
		t.Fatal("a playlist of dead stations opened")
	}
	if n := hits.Load(); n > maxEntries {
		t.Errorf("%d entries tried, want at most %d", n, maxEntries)
	}
	if time.Since(start) > 5*time.Second {
		t.Errorf("took %v", time.Since(start))
	}
}

// TestAPlaylistThatNeverEndsIsGivenUp has the body of a playlist, which a
// server drips for ever, end within the deadline of the opening.
func TestAPlaylistThatNeverEndsIsGivenUp(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/x-scpls")
		io.WriteString(w, "[playlist]\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer srv.Close()
	// The server's handler only ends once the client gives up.
	start := time.Now()
	_, err := Open(context.Background(), srv.URL+"/x.pls", Options{Wait: instant, Timeout: 300 * time.Millisecond})
	if err == nil || time.Since(start) > 3*time.Second {
		t.Fatalf("err = %v after %v", err, time.Since(start))
	}
}

// TestICYStationIsNotReachedAroundAProxy has a station that answers "ICY
// 200 OK" refused, rather than connected to around the proxy the system
// chose, and one whose headers go on without end refused too.
func TestICYStationIsNotReachedAroundAProxy(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	var dialed atomic.Int32
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			dialed.Add(1)
			go func() {
				defer c.Close()
				br := bufio.NewReader(c)
				for {
					line, err := br.ReadString('\n')
					if err != nil || strings.TrimSpace(line) == "" {
						break
					}
				}
				io.WriteString(c, "ICY 200 OK\r\n")
				for range 20000 {
					if _, err := io.WriteString(c, "icy-notice1: "+strings.Repeat("x", 100)+"\r\n"); err != nil {
						return
					}
				}
			}()
		}
	}()
	address := "http://" + ln.Addr().String() + "/"
	proxy := func(*http.Request) (*url.URL, error) { return url.Parse("http://proxy.example:3128") }
	_, err = Open(context.Background(), address, Options{Wait: instant, Proxy: proxy, Timeout: 2 * time.Second})
	if err == nil || !errors.Is(err, errICYProxy) && !strings.Contains(err.Error(), "ICY") {
		t.Errorf("err = %v, want the proxy refusal", err)
	}
	before := dialed.Load()
	// Direct, a header of endless lines is refused at its limit.
	_, err = Open(context.Background(), address, Options{Wait: instant, Timeout: 5 * time.Second})
	if err == nil || !errors.Is(err, ErrNotStream) {
		t.Errorf("err = %v, want ErrNotStream for headers without end", err)
	}
	if dialed.Load() <= before {
		t.Error("the direct request made no connection")
	}
}

func TestStreamGivesUpWhenTheStationStaysGone(t *testing.T) {
	var conns atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if conns.Add(1) == 1 {
			w.Header().Set("Content-Type", "audio/mpeg")
			w.Write([]byte("abc"))
			return
		}
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()
	s, err := Open(context.Background(), srv.URL, Options{Wait: func(int) time.Duration { return 0 }})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	readN(t, s, 3)
	_, err = s.Read(make([]byte, 10))
	if !errors.Is(err, ErrGone) {
		t.Fatalf("err = %v, want ErrGone", err)
	}
	if n := conns.Load(); n != 1+maxAttempts {
		t.Errorf("connections = %d, want %d", n, 1+maxAttempts)
	}
}

func TestStreamStopsAtOnceWhenTheStationIsGone(t *testing.T) {
	var conns atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if conns.Add(1) == 1 {
			w.Header().Set("Content-Type", "audio/mpeg")
			w.Write([]byte("abc"))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	s, err := Open(context.Background(), srv.URL, Options{Wait: instant})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	readN(t, s, 3)
	_, err = s.Read(make([]byte, 10))
	var se *StatusError
	if !errors.As(err, &se) || se.Status != 404 {
		t.Fatalf("err = %v, want HTTP 404", err)
	}
	if conns.Load() != 2 {
		t.Errorf("connections = %d, want 2: a 404 isn't tried again", conns.Load())
	}
}

func TestStreamSeeksWithinItsWindowOnly(t *testing.T) {
	srv := httptest.NewServer(station(0, 3000, nil))
	defer srv.Close()
	s, err := Open(context.Background(), srv.URL, Options{Wait: instant})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	readN(t, s, 100)
	if _, err := s.Seek(0, io.SeekStart); err != nil {
		t.Fatalf("back to the start: %v", err)
	}
	if got := readN(t, s, 4); got[3] != 3 {
		t.Errorf("read again: %v", got)
	}
	if n, err := s.Seek(0, io.SeekEnd); err != nil || n < 1<<40 {
		t.Errorf("Seek from the end = %d, %v: a live stream has no end", n, err)
	}
	if _, err := s.Seek(1<<30, io.SeekStart); err == nil {
		t.Error("sought far ahead")
	}
	// Far behind the reader the window is gone.
	readN(t, s, 2900)
	if _, err := s.Seek(0, io.SeekStart); err != nil {
		// within keepBehind it still seeks; 3000 < 256 KB
		t.Errorf("seek inside the kept window: %v", err)
	}
}

func TestReadStopsWhenInterrupted(t *testing.T) {
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		w.(http.Flusher).Flush()
		<-block
	}))
	defer srv.Close()
	defer close(block)
	var stop atomic.Bool
	s, err := Open(context.Background(), srv.URL, Options{Wait: instant, Interrupted: stop.Load})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	done := make(chan error, 1)
	go func() { _, err := s.Read(make([]byte, 10)); done <- err }()
	time.Sleep(20 * time.Millisecond)
	stop.Store(true)
	s.Wake()
	select {
	case err := <-done:
		if !errors.Is(err, ErrInterrupted) {
			t.Fatalf("err = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the read kept waiting")
	}
}

func TestCloseEndsReads(t *testing.T) {
	srv := httptest.NewServer(station(0, 10, nil))
	defer srv.Close()
	s, err := Open(context.Background(), srv.URL, Options{Wait: func(int) time.Duration { return time.Hour }})
	if err != nil {
		t.Fatal(err)
	}
	readN(t, s, 10)
	done := make(chan error, 1)
	go func() { _, err := s.Read(make([]byte, 1)); done <- err }()
	time.Sleep(20 * time.Millisecond)
	s.Close()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("read after close succeeded")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the read kept waiting after Close")
	}
}

func TestOpenReadsAShoutcastICYAnswer(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	// The first connection is net/http's, which can't read the answer; the
	// second is the one that does.
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go icyServer(c)
		}
	}()
	var title atomic.Value
	s, err := Open(context.Background(), "http://"+ln.Addr().String()+"/", Options{Wait: instant, OnTitle: func(m Meta) { title.Store(m.Title) }})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.Info().Name != "Old FM" {
		t.Errorf("name = %q", s.Info().Name)
	}
	if got := string(readN(t, s, 16)); got != "12345678abcdefgh" {
		t.Errorf("audio = %q", got)
	}
	if title.Load() != "X - Y" {
		t.Errorf("title = %v", title.Load())
	}
}

// icyServer answers a request as Shoutcast's older servers do.
func icyServer(c net.Conn) {
	defer c.Close()
	br := bufio.NewReader(c)
	var meta bool
	for {
		line, err := br.ReadString('\n')
		if err != nil || strings.TrimSpace(line) == "" {
			break
		}
		if strings.EqualFold(strings.TrimSpace(line), "icy-metadata: 1") {
			meta = true
		}
	}
	io.WriteString(c, "ICY 200 OK\r\nicy-notice1: <BR>This stream requires Winamp<BR>\r\nicy-name: Old FM\r\nicy-metaint: 8\r\ncontent-type: audio/mpeg\r\n\r\n")
	if meta {
		c.Write(icyBody(8, []byte("12345678abcdefgh"), []string{"StreamTitle='X - Y';"}))
		time.Sleep(200 * time.Millisecond)
	}
}

// TestICYHeaderLineWithoutAnEndIsRefused has a station whose answer is one
// line without a line end, which would be read whole to the end of
// memory, refused as it passes the limit.
func TestICYHeaderLineWithoutAnEndIsRefused(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				br := bufio.NewReader(c)
				for {
					line, err := br.ReadString('\n')
					if err != nil || strings.TrimSpace(line) == "" {
						break
					}
				}
				io.WriteString(c, "ICY 200 OK\r\nicy-name: ")
				c.Write(bytes.Repeat([]byte("x"), 100<<10))
				time.Sleep(time.Second)
			}()
		}
	}()
	_, err = Open(context.Background(), "http://"+ln.Addr().String()+"/", Options{Wait: instant, Timeout: 5 * time.Second})
	if !errors.Is(err, ErrNotStream) {
		t.Errorf("err = %v, want ErrNotStream", err)
	}
}
