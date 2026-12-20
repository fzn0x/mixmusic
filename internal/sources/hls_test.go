package sources

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/mp4"
)

// splitFMP4 splits a fragmented MP4 file into its initialization boxes
// (up through moov) and one segment per moof+mdat pair.
func splitFMP4(t *testing.T, data []byte) (init []byte, segs [][]byte) {
	t.Helper()
	off := 0
	var initEnd int
	for off+8 <= len(data) {
		sz := int(binary.BigEndian.Uint32(data[off : off+4]))
		typ := string(data[off+4 : off+8])
		if sz < 8 || off+sz > len(data) {
			t.Fatalf("bad box %q size %d at %d", typ, sz, off)
		}
		end := off + sz
		if initEnd == 0 {
			if typ == "moov" {
				initEnd = end
				init = data[:initEnd]
			}
			off = end
			continue
		}
		if typ == "moof" {
			segEnd := end
			if segEnd+8 <= len(data) && string(data[segEnd+4:segEnd+8]) == "mdat" {
				mdatSz := int(binary.BigEndian.Uint32(data[segEnd : segEnd+4]))
				if mdatSz >= 8 && segEnd+mdatSz <= len(data) {
					segEnd += mdatSz
				}
			}
			segs = append(segs, data[off:segEnd])
			off = segEnd
			continue
		}
		off = end
	}
	if len(init) == 0 || len(segs) < 2 {
		t.Fatalf("splitFMP4: init=%d bytes, segs=%d", len(init), len(segs))
	}
	return init, segs
}

func TestReaderHLSFMP4(t *testing.T) {
	raw, err := os.ReadFile("../../mp4/testdata/fragmented.m4a")
	if err != nil {
		t.Fatal(err)
	}
	init, segs := splitFMP4(t, raw)
	release := make(chan struct{})
	var releaseOnce sync.Once
	defer releaseOnce.Do(func() { close(release) })

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/playlist.m3u8":
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			var b strings.Builder
			b.WriteString("\xef\xbb\xbf#EXTM3U\r\n#EXT-X-VERSION:7\r\n#EXT-X-TARGETDURATION:1\r\n")
			b.WriteString("#EXT-X-MAP:URI=\"init.mp4\"\r\n")
			for i := range segs {
				// Repeat identical EXT-X-MAP before segment 1 to ensure deduplication.
				if i == 1 {
					b.WriteString("#EXT-X-MAP:URI=\"init.mp4\"\r\n")
				}
				fmt.Fprintf(&b, "#EXTINF:0.5,\r\nseg-%d.m4s\r\n", i)
			}
			b.WriteString("#EXT-X-ENDLIST\r\n")
			io.WriteString(w, b.String())
		case r.URL.Path == "/init.mp4":
			w.Write(init)
		case strings.HasPrefix(r.URL.Path, "/seg-") && strings.HasSuffix(r.URL.Path, ".m4s"):
			var idx int
			if _, err := fmt.Sscanf(r.URL.Path, "/seg-%d.m4s", &idx); err != nil || idx < 0 || idx >= len(segs) {
				http.NotFound(w, r)
				return
			}
			if idx >= 1 {
				<-release
			}
			w.Write(segs[idx])
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	kept := make(chan string, 1)
	var keptData []byte
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r, err := Open(ctx, http.DefaultClient, Stream{URL: srv.URL + "/playlist.m3u8", Format: "hls"}, Options{
		Keep: func(b []byte, mime string) { keptData = b; kept <- mime },
	})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer r.Close()

	// Open returned while segment 1+ were still blocked on release.
	releaseOnce.Do(func() { close(release) })

	// Verify mp4.NewReader reads packets and seeks cleanly across segments.
	mr, err := mp4.NewReader(r)
	if err != nil {
		t.Fatalf("mp4.NewReader: %v", err)
	}
	var count int
	for {
		_, err := mr.ReadPacket()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("ReadPacket %d: %v", count, err)
		}
		count++
	}
	if count == 0 {
		t.Fatal("decoded 0 MP4 packets")
	}
	if err := mr.Seek(time.Second); err != nil {
		t.Fatalf("Seek: %v", err)
	}
	if _, err := mr.ReadPacket(); err != nil {
		t.Fatalf("ReadPacket after Seek: %v", err)
	}

	if _, err := r.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	var want []byte
	want = append(want, init...)
	for _, seg := range segs {
		want = append(want, seg...)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("concatenated bytes mismatch: got %d, want %d", len(got), len(want))
	}
	select {
	case mime := <-kept:
		if mime != "audio/mp4" || !bytes.Equal(keptData, want) {
			t.Fatalf("Keep got mime=%q len=%d, want audio/mp4 len=%d", mime, len(keptData), len(want))
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Keep wasn't called")
	}
}

func TestReaderHLSNoKeep(t *testing.T) {
	seg0 := []byte("ID3\x04\x00\x00\x00\x00\x00\x00seg0")
	seg1 := []byte("seg1")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/list":
			w.Header().Set("Content-Type", "text/plain")
			io.WriteString(w, "#EXTM3U\n#EXTINF:1,\n/s0\n#EXTINF:1,\n/s1\n#EXT-X-ENDLIST\n")
		case "/s0":
			w.Write(seg0)
		case "/s1":
			w.Write(seg1)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	r := open(t, Stream{URL: srv.URL + "/list"}, Options{})
	got, err := io.ReadAll(r)
	if err != nil || !bytes.Equal(got, append(slicesClone(seg0), seg1...)) {
		t.Fatalf("ReadAll = %q, %v", got, err)
	}
}

func slicesClone(b []byte) []byte {
	out := make([]byte, len(b))
	copy(out, b)
	return out
}

func TestReaderHLSByteRangeAndMaster(t *testing.T) {
	blob := []byte("INIT-BYTES__SEG0-BYTES__SEG1-BYTES")
	for _, ignoreRange := range []bool{false, true} {
		name := "206"
		if ignoreRange {
			name = "200"
		}
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/master.m3u8":
					w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
					io.WriteString(w, strings.Join([]string{
						"#EXTM3U",
						`#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="low",NAME="Low",DEFAULT=NO,URI="low.m3u8"`,
						`#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="hi",NAME="Hi",DEFAULT=YES,URI="hi.m3u8"`,
						`#EXT-X-STREAM-INF:BANDWIDTH=96000,AUDIO="low"`,
						"video-low.m3u8",
						`#EXT-X-STREAM-INF:BANDWIDTH=160000,AUDIO="hi"`,
						"video-hi.m3u8",
					}, "\n"))
				case "/hi.m3u8":
					w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
					io.WriteString(w, strings.Join([]string{
						"#EXTM3U",
						`#EXT-X-MAP:URI="all.mp4",BYTERANGE="10@0"`,
						"#EXT-X-BYTERANGE:10@12",
						"all.mp4",
						"#EXT-X-BYTERANGE:10",
						"all.mp4",
						"#EXT-X-ENDLIST",
					}, "\n"))
				case "/all.mp4":
					if ignoreRange {
						w.Write(blob)
						return
					}
					http.ServeContent(w, r, "all.mp4", time.Time{}, bytes.NewReader(blob))
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()

			r := open(t, Stream{URL: srv.URL + "/master.m3u8"}, Options{})
			got, err := io.ReadAll(r)
			want := "INIT-BYTESSEG0-BYTES__SEG1-BYT"
			if err != nil || string(got) != want {
				t.Fatalf("got %q (%v), want %q", got, err, want)
			}
		})
	}
	t.Run("muxed default audio", func(t *testing.T) {
		var requested []string
		var mu sync.Mutex
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			requested = append(requested, r.URL.Path)
			mu.Unlock()
			switch r.URL.Path {
			case "/master.m3u8":
				w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
				io.WriteString(w, strings.Join([]string{
					"#EXTM3U",
					`#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="a",NAME="Main",DEFAULT=YES`,
					`#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="a",NAME="Alt",DEFAULT=NO,URI="alt.m3u8"`,
					`#EXT-X-STREAM-INF:BANDWIDTH=160000,AUDIO="a"`,
					"video-hi.m3u8",
				}, "\n"))
			case "/video-hi.m3u8":
				w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
				io.WriteString(w, "#EXTM3U\n#EXTINF:1,\nmain.mp3\n#EXT-X-ENDLIST\n")
			case "/main.mp3":
				w.Write([]byte("muxed-audio"))
			case "/alt.m3u8":
				http.Error(w, "picked alt instead of muxed default", http.StatusBadRequest)
			default:
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()

		r := open(t, Stream{URL: srv.URL + "/master.m3u8"}, Options{})
		got, err := io.ReadAll(r)
		if err != nil || string(got) != "muxed-audio" {
			t.Fatalf("got %q (%v), want muxed-audio", got, err)
		}
		mu.Lock()
		defer mu.Unlock()
		for _, p := range requested {
			if p == "/alt.m3u8" {
				t.Errorf("requested alternate audio rendition %q instead of muxed default", p)
			}
		}
	})
}

func TestReaderHLSCredentialIsolationAndSameOrigin(t *testing.T) {
	var (
		mu      sync.Mutex
		cdnSaw  []http.Header
		apiSaw  []http.Header
		sameSaw []http.Header
	)
	cdn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		cdnSaw = append(cdnSaw, r.Header.Clone())
		mu.Unlock()
		switch r.URL.Path {
		case "/playlist.m3u8":
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			io.WriteString(w, "#EXTM3U\n#EXTINF:1,\nseg0.aac\n#EXT-X-ENDLIST\n")
		case "/seg0.aac":
			w.Write([]byte("audio-bytes"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer cdn.Close()

	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		apiSaw = append(apiSaw, r.Header.Clone())
		mu.Unlock()
		if r.Header.Get("Authorization") != "OAuth secret-tok" || r.Header.Get("X-Custom-Auth") != "k1" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		http.Redirect(w, r, cdn.URL+"/playlist.m3u8", http.StatusFound)
	}))
	defer api.Close()

	r := open(t, Stream{
		URL: api.URL + "/streams/1/hls",
		Authorize: func(req *http.Request) {
			req.Header.Set("Authorization", "OAuth secret-tok")
			req.Header.Set("Cookie", "sid=123")
			req.Header.Set("X-Custom-Auth", "k1")
		},
	}, Options{})
	got, err := io.ReadAll(r)
	if err != nil || string(got) != "audio-bytes" {
		t.Fatalf("redirect HLS = %q, %v", got, err)
	}
	mu.Lock()
	if len(apiSaw) != 1 || len(cdnSaw) != 2 {
		t.Fatalf("requests api=%d cdn=%d", len(apiSaw), len(cdnSaw))
	}
	for i, h := range cdnSaw {
		for _, bad := range []string{"Authorization", "Cookie", "X-Custom-Auth"} {
			if v := h.Get(bad); v != "" {
				t.Errorf("cdn request %d leaked %s=%q", i, bad, v)
			}
		}
	}
	mu.Unlock()

	same := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		sameSaw = append(sameSaw, r.Header.Clone())
		mu.Unlock()
		if r.Header.Get("Authorization") != "OAuth same-tok" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/list.m3u8":
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			io.WriteString(w, "#EXTM3U\n#EXTINF:1,\nseg.mp3\n#EXT-X-ENDLIST\n")
		case "/seg.mp3":
			w.Write([]byte("same-origin-audio"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer same.Close()

	r2 := open(t, Stream{
		URL:       same.URL + "/list.m3u8",
		Authorize: func(req *http.Request) { req.Header.Set("Authorization", "OAuth same-tok") },
	}, Options{})
	if b, err := io.ReadAll(r2); err != nil || string(b) != "same-origin-audio" {
		t.Fatalf("same-origin HLS = %q, %v", b, err)
	}
	mu.Lock()
	if len(sameSaw) != 2 {
		t.Errorf("same-origin requests = %d, want 2", len(sameSaw))
	}
	mu.Unlock()
}

func TestReaderHLSRejections(t *testing.T) {
	cases := []struct {
		name     string
		playlist string
		want     string
	}{
		{"encrypted", "#EXTM3U\n#EXT-X-KEY:METHOD=AES-128,URI=\"k\"\n#EXTINF:1,\na.ts\n#EXT-X-ENDLIST\n", "encrypted"},
		{"live", "#EXTM3U\n#EXTINF:1,\na.ts\n", "live"},
		{"empty", "#EXTM3U\n#EXT-X-ENDLIST\n", "no segments"},
		{"switching map", "#EXTM3U\n#EXT-X-MAP:URI=\"i1.mp4\"\n#EXTINF:1,\na.m4s\n#EXT-X-MAP:URI=\"i2.mp4\"\n#EXTINF:1,\nb.m4s\n#EXT-X-ENDLIST\n", "switch initialization"},
		{"nested master", "#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=128000\nchild.m3u8\n", "nested master"},
		{"byte range overflow", "#EXTM3U\n#EXT-X-BYTERANGE:10@9223372036854775805\na.mp4\n#EXT-X-ENDLIST\n", "overflows"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
				io.WriteString(w, tc.playlist)
			}))
			defer srv.Close()
			_, err := Open(context.Background(), http.DefaultClient, Stream{URL: srv.URL + "/p.m3u8"}, Options{})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want substring %q", err, tc.want)
			}
		})
	}

	t.Run("segment 403", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/p.m3u8" {
				w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
				io.WriteString(w, "#EXTM3U\n#EXTINF:1,\ns.mp3\n#EXT-X-ENDLIST\n")
				return
			}
			http.Error(w, "forbidden", http.StatusForbidden)
		}))
		defer srv.Close()
		_, err := Open(context.Background(), http.DefaultClient, Stream{URL: srv.URL + "/p.m3u8"}, Options{})
		var se *StatusError
		if !errors.As(err, &se) || se.Status != http.StatusForbidden {
			t.Fatalf("err = %v, want HTTP 403", err)
		}
	})

	t.Run("https redirect downgrade", func(t *testing.T) {
		client := &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusFound,
				Header:     http.Header{"Location": {"http://evil.test/list.m3u8"}},
				Body:       io.NopCloser(strings.NewReader("")),
				Request:    req,
			}, nil
		})}
		start := time.Now()
		_, err := Open(context.Background(), client, Stream{URL: "https://api.test/hls"}, Options{})
		if err == nil || !strings.Contains(err.Error(), "isn't allowed") {
			t.Fatalf("err = %v, want redirect rejection", err)
		}
		if d := time.Since(start); d > 500*time.Millisecond {
			t.Errorf("redirect rejection took %v, expected immediate failure", d)
		}
	})

	t.Run("https segment redirect downgrade fails fast", func(t *testing.T) {
		client := &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
			if req.URL.Path == "/list.m3u8" {
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": {"application/vnd.apple.mpegurl"}},
					Body:       io.NopCloser(strings.NewReader("#EXTM3U\n#EXTINF:1,\nhttps://cdn.test/seg.mp3\n#EXT-X-ENDLIST\n")),
					Request:    req,
				}, nil
			}
			return &http.Response{
				StatusCode: http.StatusFound,
				Header:     http.Header{"Location": {"http://evil.test/seg.mp3"}},
				Body:       io.NopCloser(strings.NewReader("")),
				Request:    req,
			}, nil
		})}
		start := time.Now()
		_, err := Open(context.Background(), client, Stream{URL: "https://api.test/list.m3u8"}, Options{})
		if err == nil || !strings.Contains(err.Error(), "isn't allowed") {
			t.Fatalf("err = %v, want segment redirect rejection", err)
		}
		if d := time.Since(start); d > 500*time.Millisecond {
			t.Errorf("segment redirect rejection took %v, expected no retries", d)
		}
	})

	t.Run("https http segment", func(t *testing.T) {
		client := &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": {"application/vnd.apple.mpegurl"}},
				Body:       io.NopCloser(strings.NewReader("#EXTM3U\n#EXTINF:1,\nhttp://cdn.test/seg.mp3\n#EXT-X-ENDLIST\n")),
				Request:    req,
			}, nil
		})}
		_, err := Open(context.Background(), client, Stream{URL: "https://api.test/list.m3u8"}, Options{})
		if err == nil || !strings.Contains(err.Error(), "scheme isn't allowed") {
			t.Fatalf("err = %v, want scheme rejection", err)
		}
	})

	t.Run("oversized 200 byte range discard", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/p.m3u8" {
				w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
				io.WriteString(w, "#EXTM3U\n#EXT-X-BYTERANGE:10@600000000\nall.mp4\n#EXT-X-ENDLIST\n")
				return
			}
			w.Write([]byte("0123456789"))
		}))
		defer srv.Close()
		start := time.Now()
		_, err := Open(context.Background(), http.DefaultClient, Stream{URL: srv.URL + "/p.m3u8"}, Options{})
		if err == nil || !strings.Contains(err.Error(), "byte-range fallback exceeds") {
			t.Fatalf("err = %v, want byte-range fallback cap", err)
		}
		if d := time.Since(start); d > 500*time.Millisecond {
			t.Errorf("oversized discard took %v, expected immediate failure", d)
		}
	})

	t.Run("range jump redirect downgrade fails fast", func(t *testing.T) {
		data := audio(2 << 20)
		// The first answer brings 64 KiB and holds back the rest, so the
		// read past jumpAhead asks for a range: one that brought 1 MiB or
		// more before the read would serve it, or wait for it, with no
		// request to refuse.
		release := make(chan struct{})
		var calls int
		var mu sync.Mutex
		client := &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
			mu.Lock()
			calls++
			mu.Unlock()
			if req.Header.Get("Range") != "" {
				return &http.Response{
					StatusCode: http.StatusFound,
					Header:     http.Header{"Location": {"http://evil.test/song.flac"}},
					Body:       io.NopCloser(strings.NewReader("")),
					Request:    req,
				}, nil
			}
			return &http.Response{
				StatusCode:    http.StatusOK,
				Header:        http.Header{"Content-Type": {"audio/flac"}, "Accept-Ranges": {"bytes"}},
				ContentLength: int64(len(data)),
				Body:          &heldBody{r: bytes.NewReader(data[:64<<10]), release: release},
				Request:       req,
			}, nil
		})}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		r, err := Open(ctx, client, Stream{URL: "https://api.test/song.flac", Original: true}, Options{})
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		defer r.Close()
		defer close(release)
		if _, err := r.Seek(1<<20+512<<10, io.SeekStart); err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		buf := make([]byte, 8)
		// A reader that asked for no range would wait on the held
		// download for good.
		read := make(chan error, 1)
		go func() {
			_, err := r.Read(buf)
			read <- err
		}()
		select {
		case err = <-read:
		case <-time.After(5 * time.Second):
			t.Fatal("the Read waits for the held download: it asked for no range")
		}
		if err == nil || !strings.Contains(err.Error(), "isn't allowed") {
			t.Fatalf("Read err = %v, want redirect rejection", err)
		}
		if d := time.Since(start); d > 500*time.Millisecond {
			t.Errorf("range redirect downgrade took %v, expected no retries", d)
		}
		mu.Lock()
		gotCalls := calls
		mu.Unlock()
		if gotCalls != 2 {
			t.Errorf("calls = %d, want 2 (initial + single range jump)", gotCalls)
		}
	})
}

func TestReaderTextPlainNotHLS(t *testing.T) {
	for _, body := range []string{"hello world!", "hi"} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/plain")
			io.WriteString(w, body)
		}))
		defer srv.Close()
		r := open(t, Stream{URL: srv.URL + "/data"}, Options{})
		got, err := io.ReadAll(r)
		if err != nil || string(got) != body {
			t.Fatalf("body %q: got %q, %v", body, got, err)
		}
	}
}
