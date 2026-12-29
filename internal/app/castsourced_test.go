package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/cast"
	"github.com/fzn0x/mixmusic/internal/cast/casttest"
	"github.com/fzn0x/mixmusic/internal/jellyfin/jellyfintest"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/sources"
	"github.com/fzn0x/mixmusic/internal/subsonic/subsonictest"
	"github.com/fzn0x/mixmusic/internal/upnp"
	"github.com/fzn0x/mixmusic/internal/upnp/upnptest"
)

// serverSong is the track of the user's music server whose own ID is native,
// with a cover there.
func serverSong(srv *subsonictest.Server, native string) media.Track {
	return media.Track{ID: "srv:" + native, Source: media.SourceServer, Title: "Song " + native, DurationMs: 200000,
		Artists: []media.Ref{{Name: "Synthetic"}},
		Artwork: []media.Image{{URL: srv.URL + "/rest/getCoverArt?id=al1&size=300", Width: 300, Height: 300}}}
}

// studio is a FLAC file beyond what a Google Cast device plays.
func studio() subsonictest.Song {
	return subsonictest.Song{ID: "s4", Title: "Studio", Album: "Archive", AlbumID: "al2", Artist: "Synthetic", ArtistID: "ar1",
		Suffix: "flac", ContentType: "audio/flac", Track: 2, Duration: 200, BitRate: 5000, BitDepth: 24, SamplingRate: 192000,
		Data: append([]byte("fLaC"), bytes.Repeat([]byte{4}, 4096)...)}
}

// signInFar signs a, an app of newFarApp, in to srv, with a store of the
// test's own.
func signInFar(t *testing.T, a *App, srv *subsonictest.Server) {
	t.Helper()
	a.server.store = serverStore{&secretStore{key: serverSecret, keep: newKeeper()}}
	t.Cleanup(a.stopScrobbling)
	t.Cleanup(a.keptOffline.noting.Wait)
	signIn(t, a, srv)
}

// fetched is what a device gets at uri: of the range rg, when it isn't "".
func fetched(t *testing.T, uri, rg string) (int, http.Header, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, uri, nil)
	if rg != "" {
		req.Header.Set("Range", rg)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, res.Header, string(body)
}

// asked are the formats srv was asked for the audio of the song native in,
// "raw" for the file itself.
func asked(srv *subsonictest.Server, native string) []string {
	var out []string
	for _, c := range srv.Calls() {
		if c.Method == "stream" && c.Params["id"][0] == native {
			out = append(out, c.Params["format"][0])
		}
	}
	return out
}

// TestCastingServerToGoogleCast casts the tracks of the user's music server
// to a Google Cast device, with those after the first in its queue: each
// file as the server keeps it, where the device plays it, else an MP3, by
// ranges, with its cover. Nothing the device is told names the server.
func TestCastingServerToGoogleCast(t *testing.T) {
	dev := casttest.New(t)
	r := casttest.NewResponder(t, dev.Entry())
	a, p := newFarApp(t, func(o *Options) {
		o.CastBrowse = func(ctx context.Context) ([]cast.Device, error) {
			return cast.Browse(ctx, cast.BrowseOptions{To: r.Addr(), Wait: 200 * time.Millisecond})
		}
	})
	srv := subsonictest.New("alice", "sesame")
	defer srv.Close()
	srv.Songs = append(srv.Songs, studio())
	signInFar(t, a, srv)
	p.PlayTracks([]media.Track{serverSong(srv, "s1"), serverSong(srv, "s4"), serverSong(srv, "s2"), serverSong(srv, "s3")}, 0)
	castOn(t, a, p, dev)
	var urls []string
	eventually(t, "the tracks after the first, on the device", func() bool {
		urls, _ = dev.Queue()
		return len(urls) == 4
	})
	host := strings.TrimPrefix(srv.URL, "http://")
	for i, want := range []struct {
		native, ext, kind string
		file              bool
	}{{"s1", ".flac", "audio/flac", true}, {"s4", ".mp3", "audio/mpeg", false}, {"s2", ".mp3", "audio/mpeg", true}, {"s3", ".mp3", "audio/mpeg", false}} {
		body, format := string(subsonictest.Transcode), "mp3"
		if want.file {
			at := slices.IndexFunc(srv.Songs, func(s subsonictest.Song) bool { return s.ID == want.native })
			body, format = string(srv.Songs[at].Data), "raw"
		}
		if !strings.HasSuffix(urls[i], want.ext) {
			t.Errorf("%s is cast at %q", want.native, urls[i])
		}
		code, h, got := fetched(t, urls[i], "")
		if code != 200 || h.Get("Content-Type") != want.kind || h.Get("Content-Length") != strconv.Itoa(len(body)) || got != body {
			t.Errorf("%s: %d %q, %d bytes", want.native, code, h.Get("Content-Type"), len(got))
		}
		if code, _, got := fetched(t, urls[i], "bytes=2000-2009"); code != http.StatusPartialContent || got != body[2000:2010] {
			t.Errorf("%s: a part of it: %d %q", want.native, code, got)
		}
		if formats := asked(srv, want.native); len(formats) == 0 || slices.ContainsFunc(formats, func(f string) bool { return f != format }) {
			t.Errorf("%s was asked for as %q, want %s", want.native, formats, format)
		}
	}
	_, _, _, meta := dev.Media()
	images, _ := meta["images"].([]any)
	if len(images) != 1 {
		t.Fatalf("shown with %v", meta)
	}
	image, _ := images[0].(map[string]any)["url"].(string)
	if code, h, _ := fetched(t, image, ""); code != 200 || h.Get("Content-Type") != "image/png" {
		t.Errorf("the cover: %d %q", code, h.Get("Content-Type"))
	}
	for _, m := range dev.Messages() {
		if told, _ := json.Marshal(m.Payload); strings.Contains(string(told), host) || strings.Contains(string(told), "/rest/") {
			t.Errorf("the device was told of the server: %s", told)
		}
	}

	// The device goes on to the next by itself, and the first is let go of.
	dev.Finish()
	waitPlayer(t, p, "the next on the device", func(s player.State) bool {
		c, _ := s.Current()
		return c.Track.ID == "srv:s4" && s.Playing && !s.Loading
	})
	eventually(t, "the first track no more served", func() bool {
		code, _, _ := fetched(t, urls[0], "")
		return code == http.StatusNotFound
	})
	if loads(dev) != 1 {
		t.Errorf("%d loads, want the first's alone", loads(dev))
	}
	// Track info tells of the MP3, rather than of the server's file.
	src := p.State().Source
	if info := infoOf(t, a, serverSong(srv, "s4"), src); info.Server == nil || info.Server.Original || info.Server.Format != "mp3" || info.Server.Bitrate != 320 {
		t.Errorf("Track info tells of %+v", info.Server)
	}
}

// TestCastingServerToRenderer casts the tracks of the user's music server to
// a renderer that plays no FLAC: as MP3, the next handed ahead.
func TestCastingServerToRenderer(t *testing.T) {
	fake := upnptest.New(t, upnptest.Options{Name: "Hall speaker", Sink: "http-get:*:audio/mpeg:*,http-get:*:audio/mp4:*"})
	ssdp := upnptest.NewResponder(t, fake.Location())
	a, p := newFarApp(t, func(o *Options) {
		o.RendererSearch = func(ctx context.Context) ([]upnp.Renderer, error) {
			return upnp.Search(ctx, upnp.SearchOptions{To: ssdp.Addr(), From: "127.0.0.1:0", Wait: 200 * time.Millisecond})
		}
	})
	srv := subsonictest.New("alice", "sesame")
	defer srv.Close()
	signInFar(t, a, srv)
	a.browseCast()
	p.PlayTracks([]media.Track{serverSong(srv, "s1"), serverSong(srv, "s2")}, 0)
	waitPlayer(t, p, "the song", func(s player.State) bool { return s.Playing && !s.Loading })
	if err := (&Player{a}).Cast(t.Context(), "upnp:"+fake.UDN()); err != nil {
		t.Fatal(err)
	}
	set := fake.Wait(t, "SetAVTransportURI", 1)
	if !strings.HasSuffix(set.Args["CurrentURI"], ".mp3") || !strings.Contains(set.Args["CurrentURIMetaData"], ":audio/mpeg:") {
		t.Errorf("loaded %v", set.Args)
	}
	waitPlayer(t, p, "the song on the renderer", func(s player.State) bool { return s.Remote && s.Playing && !s.Loading })
	if f := fake.Fetches(); len(f) != 1 || f[0].Status != 200 || f[0].Header.Get("Content-Type") != "audio/mpeg" ||
		f[0].Header.Get("transferMode.dlna.org") != "Streaming" {
		t.Errorf("fetched %+v", f)
	}
	if formats := asked(srv, "s1"); !slices.Contains(formats, "mp3") {
		t.Errorf("asked for %q", formats)
	}
	next := fake.Wait(t, "SetNextAVTransportURI", 1)
	if !strings.HasSuffix(next.Args["NextURI"], ".mp3") || !strings.Contains(next.Args["NextURIMetaData"], "<dc:title>Song s2</dc:title>") {
		t.Errorf("handed ahead %v", next.Args)
	}
}

// castOnLoop is an app signed in to srv, and a server that serves a device
// at this computer's own address.
func castOnLoop(t *testing.T, srv *subsonictest.Server, fn ...func(*settings.Settings)) (*App, *castServer) {
	t.Helper()
	a, _ := serverApp(t, fn...)
	signIn(t, a, srv)
	loop := net.IPv4(127, 0, 0, 1)
	s, err := serveToCast(loop, loop, http.NotFoundHandler())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.close)
	return a, s
}

// castPick picks the address and the type of the song native for a device
// that plays formats, by their names.
func castPick(t *testing.T, a *App, s *castServer, native string, formats ...string) (string, string, error) {
	t.Helper()
	q := a.serverQuality()
	c := a.serverConnection()
	st, err := c.src.Stream(t.Context(), native, q)
	if err != nil {
		t.Fatal(err)
	}
	c.keepStream(serverStreamKey(native, q), st)
	at, kind, err := a.castSource(sourcedURL(media.SourceServer, native), s, "Hall speaker", func(f castFormat) string {
		if slices.Contains(formats, f.name) {
			return f.types[0]
		}
		return ""
	})
	if err != nil {
		return "", "", err
	}
	return s.url(at), kind, nil
}

// TestCastSourced picks the audio of a server's track a device plays: the
// file, the transcode the settings ask for, or an MP3 at their quality; and
// the offline cache's copy before them all, which then costs the server
// nothing.
func TestCastSourced(t *testing.T) {
	for _, c := range []struct {
		native  string
		quality int
		formats []string
		kind    string
		ask     string // the format the server is asked for
		kbps    string
		err     string
	}{
		{"s1", 0, []string{"FLAC", "MP3"}, "audio/flac", "raw", "", ""},
		{"s1", 0, []string{"MP3"}, "audio/mpeg", "mp3", "320", ""},
		{"s1", 128, []string{"Opus", "MP3"}, "audio/ogg", "opus", "128", ""},
		{"s1", 128, []string{"MP3"}, "audio/mpeg", "mp3", "128", ""},
		{"s2", 320, []string{"MP3"}, "audio/mpeg", "raw", "", ""},
		{"s1", 0, []string{"AAC"}, "", "", "", "Hall speaker doesn't play MP3 audio"},
	} {
		srv := subsonictest.New("alice", "sesame")
		a, s := castOnLoop(t, srv, func(set *settings.Settings) { set.ServerQuality = c.quality })
		uri, kind, err := castPick(t, a, s, c.native, c.formats...)
		if c.err != "" {
			if err == nil || err.Error() != c.err {
				t.Errorf("%s at %d for %q: %v", c.native, c.quality, c.formats, err)
			}
			srv.Close()
			continue
		}
		if err != nil || kind != c.kind {
			t.Fatalf("%s at %d for %q: %q, %v", c.native, c.quality, c.formats, kind, err)
		}
		fetched(t, uri, "bytes=0-")
		calls := srv.Calls()
		last := calls[len(calls)-1]
		if last.Method != "stream" || last.Params["format"][0] != c.ask || strings.Join(last.Params["maxBitRate"], "") != c.kbps {
			t.Errorf("%s at %d for %q asked %+v", c.native, c.quality, c.formats, last)
		}
		srv.Close()
	}

	// What the settings ask for joins the cache once it came whole, an MP3 in
	// its place doesn't, and the copy plays from then on.
	srv := subsonictest.New("alice", "sesame")
	defer srv.Close()
	a, s := castOnLoop(t, srv, func(set *settings.Settings) { set.ServerQuality = 192 })
	conn := a.serverConnection()
	key := serverCacheKey(conn, "s1", sources.Medium)
	uri, _, _ := castPick(t, a, s, "s1", "MP3")
	fetched(t, uri, "")
	s.keep()
	s.closing.Wait()
	if a.cache.Has(key) {
		t.Error("the cache keeps an MP3 the settings didn't ask for")
	}
	uri, _, _ = castPick(t, a, s, "s1", "Opus", "MP3")
	_, h, _ := fetched(t, uri, "")
	if h.Get("Content-Type") != "audio/mpeg" { // what the server really made
		t.Errorf("the transcode goes by %q", h.Get("Content-Type"))
	}
	s.keep()
	s.closing.Wait()
	if !a.cache.Has(key) {
		t.Fatal("the cache doesn't keep the transcode the settings ask for")
	}
	before := len(asked(srv, "s1"))
	uri, kind, err := castPick(t, a, s, "s1", "MP3")
	if err != nil || kind != "audio/mpeg" {
		t.Fatalf("the copy: %q, %v", kind, err)
	}
	if code, _, body := fetched(t, uri, "bytes=0-3"); code != http.StatusPartialContent || body != "ID3\x04" {
		t.Errorf("the copy: %d %q", code, body)
	}
	if n := len(asked(srv, "s1")); n != before {
		t.Error("the server was asked for what the cache holds")
	}
	if o, _ := conn.openedAs("s1"); o.copy == "" {
		t.Errorf("opened as %+v, for Track info", o)
	}
	// It is gone from the cache, and the server gives it again.
	a.cache.Clear()
	if code, _, body := fetched(t, uri, "bytes=0-3"); code != http.StatusPartialContent || body != "ID3\x04" {
		t.Errorf("without the copy: %d %q", code, body)
	}
}

// TestCastTranscodeAsItComes gives a device a transcode the server is slow
// to make as it comes, without a length; a part past its start waits for it
// whole; and the server makes it once for them all.
func TestCastTranscodeAsItComes(t *testing.T) {
	wait := castTranscodeWait
	castTranscodeWait = 20 * time.Millisecond
	defer func() { castTranscodeWait = wait }()
	srv := subsonictest.New("alice", "sesame")
	defer srv.Close()
	srv.Hold = make(chan struct{})
	a, s := castOnLoop(t, srv)
	uri, _, err := castPick(t, a, s, "s3", "MP3")
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.Get(uri)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || res.ContentLength != -1 || res.Header.Get("Accept-Ranges") != "none" || res.Header.Get("Content-Type") != "audio/mpeg" {
		t.Errorf("as it comes: %d, %d bytes, %v", res.StatusCode, res.ContentLength, res.Header)
	}
	head := make([]byte, 100)
	if _, err := io.ReadFull(res.Body, head); err != nil || !bytes.Equal(head, subsonictest.Transcode[:100]) {
		t.Errorf("its head: %v", err)
	}
	var wg sync.WaitGroup
	wg.Go(func() {
		if code, _, body := fetched(t, uri, "bytes=2000-2009"); code != http.StatusPartialContent || body != string(subsonictest.Transcode[2000:2010]) {
			t.Errorf("a part past its start: %d %q", code, body)
		}
	})
	time.Sleep(50 * time.Millisecond) // the part's request waits meanwhile
	close(srv.Hold)
	wg.Wait()
	if rest, err := io.ReadAll(res.Body); err != nil || !bytes.Equal(rest, subsonictest.Transcode[100:]) {
		t.Errorf("the rest of it: %d bytes, %v", len(rest), err)
	}
	if formats := asked(srv, "s3"); len(formats) != 1 {
		t.Errorf("the server made it %d times", len(formats))
	}
}

// TestCastTranscodeCutShort tells a device that the audio was cut short,
// rather than that it ended, as the server drops it while it comes; and asks
// again for the next request, which a drop before its answer fails.
func TestCastTranscodeCutShort(t *testing.T) {
	wait := castTranscodeWait
	castTranscodeWait = 20 * time.Millisecond
	defer func() { castTranscodeWait = wait }()
	srv := subsonictest.New("alice", "sesame")
	defer srv.Close()
	srv.Hold, srv.Drop = make(chan struct{}), true
	a, s := castOnLoop(t, srv)
	uri, _, err := castPick(t, a, s, "s3", "MP3")
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.Get(uri)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	close(srv.Hold) // the answer came already
	if got, err := io.ReadAll(res.Body); res.StatusCode != 200 || err == nil {
		t.Errorf("the half that came passes for the whole: %d, %d bytes", res.StatusCode, len(got))
	}
	castTranscodeWait = wait
	if code, _, _ := fetched(t, uri, ""); code != http.StatusBadGateway {
		t.Errorf("one that failed before its answer: %d", code)
	}
	if formats := asked(srv, "s3"); len(formats) != 2 {
		t.Errorf("the server was asked %d times", len(formats))
	}
}

// TestCastSourcedCopyGone casts a copy of the offline cache that goes while it
// is cast, as the cache is cleared: the device goes on with the same audio,
// which the server is asked for then, and the cache keeps nothing else by the
// copy's name. MixMusic, just started, knows nothing of the server's file
// before.
func TestCastSourcedCopyGone(t *testing.T) {
	for _, c := range []struct {
		quality int // of the settings, which the copy isn't of
		down    bool
	}{{0, false}, {128, true}} {
		srv := subsonictest.New("alice", "sesame")
		a, s := castOnLoop(t, srv, func(set *settings.Settings) { set.ServerQuality = c.quality })
		conn := a.serverConnection()
		if c.down {
			conn.down.Store(time.Now().UnixNano()) // any copy plays
		}
		key, song := serverCacheKey(conn, "s1", sources.Original), srv.Songs[0]
		a.cache.Put(key, "audio/flac", song.Data)
		at, kind, err := a.castSource(sourcedURL(media.SourceServer, "s1"), s, "Hall speaker", func(f castFormat) string { return f.types[0] })
		if err != nil || kind != "audio/flac" {
			t.Fatalf("the copy: %q, %v", kind, err)
		}
		if code, _, got := fetched(t, s.url(at), "bytes=0-9"); code != http.StatusPartialContent || got != string(song.Data[:10]) || len(asked(srv, "s1")) != 0 {
			t.Errorf("the copy: %d %q, the server asked for %q", code, got, asked(srv, "s1"))
		}
		a.cache.Clear()
		code, h, got := fetched(t, s.url(at), "bytes=10-19")
		if code != http.StatusPartialContent || h.Get("Content-Type") != "audio/flac" || got != string(song.Data[10:20]) {
			t.Errorf("at %d, without the copy: %d %q %q", c.quality, code, h.Get("Content-Type"), got)
		}
		s.keep()
		s.closing.Wait()
		if _, mime, ok := a.cache.Find(key); ok && mime != "audio/flac" {
			t.Errorf("at %d, the cache keeps %q as the file", c.quality, mime)
		}
		if formats := asked(srv, "s1"); len(formats) != 1 || formats[0] != "raw" {
			t.Errorf("at %d, the server was asked for %q", c.quality, formats)
		}
		srv.Close()
	}
}

// castFrom is the address of a song that comes from url, by from, for a device
// at this computer's own address.
func castFrom(a *App, s *castServer, from sources.Stream, f castFormat) (string, *castSong) {
	song := (&castSong{a: a, conn: a.serverConnection(), native: "s1", stream: from, format: f, contentType: f.types[0]}).open()
	s.serve("/src/song", castServed{of: "song", song: song})
	return s.url("/src/song"), song
}

// TestCastSourcedOnce fetches a transcode once for requests far apart, of a
// server that answers its ranges too, as one that kept it.
func TestCastSourcedOnce(t *testing.T) {
	srv := subsonictest.New("alice", "sesame")
	defer srv.Close()
	a, s := castOnLoop(t, srv)
	data := append([]byte("ID3\x04"), bytes.Repeat([]byte{1, 2, 3, 4, 5, 6, 7}, 300<<10)...)
	var asked atomic.Int32
	kept := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
	}))
	defer kept.Close()
	uri, _ := castFrom(a, s, sources.Stream{URL: kept.URL, Format: "mp3"}, formatMP3)
	var wg sync.WaitGroup
	for _, from := range []int{2 << 20, 0} {
		wg.Go(func() {
			if code, _, got := fetched(t, uri, "bytes="+strconv.Itoa(from)+"-"); code != http.StatusPartialContent || got != string(data[from:]) {
				t.Errorf("from %d: %d, %d bytes", from, code, len(got))
			}
		})
	}
	wg.Wait()
	if n := asked.Load(); n != 1 {
		t.Errorf("the server was asked %d times", n)
	}
}

// TestCastServerLosesOne goes on by ranges after a connection the server
// closed without an answer: it isn't taken for one that has none, whose files
// are held in memory whole.
func TestCastServerLosesOne(t *testing.T) {
	srv := subsonictest.New("alice", "sesame")
	defer srv.Close()
	a, s := castOnLoop(t, srv)
	data := append([]byte("fLaC"), bytes.Repeat([]byte{1, 2, 3, 4, 5, 6, 7}, 100<<10)...)
	var lose atomic.Bool
	lose.Store(true)
	files := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if lose.Load() || r.Header.Get("Range") == "" {
			panic(http.ErrAbortHandler)
		}
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
	}))
	defer files.Close()
	uri, song := castFrom(a, s, sources.Stream{URL: files.URL, Original: true, Format: "flac"}, formatFLAC)
	if code, _, _ := fetched(t, uri, ""); code != http.StatusBadGateway {
		t.Errorf("without an answer: %d", code)
	}
	lose.Store(false)
	if code, _, got := fetched(t, uri, ""); code != 200 || got != string(data) {
		t.Errorf("the next request: %d, %d bytes", code, len(got))
	}
	song.mu.Lock()
	defer song.mu.Unlock()
	if song.noRanges || song.reader != nil {
		t.Error("the file is fetched whole")
	}
}

// TestCastServerWithoutRanges casts the file of a server that answers no
// byte ranges by ranges all the same, fetched whole once.
func TestCastServerWithoutRanges(t *testing.T) {
	srv := subsonictest.New("alice", "sesame")
	defer srv.Close()
	srv.NoRanges = true
	srv.Songs[0].Data = append([]byte("fLaC"), bytes.Repeat([]byte{1, 2, 3, 4, 5, 6, 7}, 100<<10)...)
	data := string(srv.Songs[0].Data)
	a, s := castOnLoop(t, srv)
	uri, _, err := castPick(t, a, s, "s1", "FLAC")
	if err != nil {
		t.Fatal(err)
	}
	if code, h, got := fetched(t, uri, ""); code != 200 || h.Get("Content-Type") != "audio/flac" || got != data {
		t.Errorf("the file: %d %q, %d bytes", code, h.Get("Content-Type"), len(got))
	}
	if code, _, got := fetched(t, uri, "bytes=600000-600009"); code != http.StatusPartialContent || got != data[600000:600010] {
		t.Errorf("a part of it: %d %q", code, got)
	}
	if n := len(asked(srv, "s1")); n != 2 { // a part of it, then the whole
		t.Errorf("the server was asked %d times", n)
	}
}

// lockedBuffer is a buffer that the log writes to as a test reads it.
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// TestCastServerDown answers a device a failure while the server doesn't
// answer, marks the server so, and tells the log neither its address nor
// the sign-in; and of a file whose size it told before, which a request
// gets cut short, too. Once it answers again, the mark goes.
func TestCastServerDown(t *testing.T) {
	srv := subsonictest.New("alice", "sesame")
	defer srv.Close()
	a, s := castOnLoop(t, srv)
	file, _, err := castPick(t, a, s, "s1", "FLAC")
	if err != nil {
		t.Fatal(err)
	}
	made, _, err := castPick(t, a, s, "s3", "MP3")
	if err != nil {
		t.Fatal(err)
	}
	told, _, err := castPick(t, a, s, "s2", "MP3")
	if err != nil {
		t.Fatal(err)
	}
	c := a.serverConnection()
	c.down.Store(time.Now().UnixNano())
	if code, _, _ := fetched(t, told, "bytes=0-9"); code != http.StatusPartialContent || c.isDown() {
		t.Errorf("a server that answers again: %d, down %v", code, c.isDown())
	}
	host := strings.TrimPrefix(srv.URL, "http://")
	var logged lockedBuffer
	out := log.Writer()
	log.SetOutput(&logged)
	defer log.SetOutput(out)
	srv.Close()
	for _, uri := range []string{file, made} {
		c.down.Store(0)
		if code, _, _ := fetched(t, uri, ""); code != http.StatusBadGateway {
			t.Errorf("answered %d", code)
		}
		if !c.isDown() {
			t.Error("the server isn't marked down")
		}
	}
	c.down.Store(0)
	for i := range 2 { // the second leaves the mark
		res, err := http.Get(told)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.ReadAll(res.Body); err == nil {
			t.Error("a file the server didn't give passes for whole")
		}
		res.Body.Close()
		eventually(t, "the failure logged", func() bool { return strings.Count(logged.String(), "didn't come from the music server") == 3+i })
		if !c.isDown() {
			t.Error("the server isn't marked down after a file it told of before")
		}
	}
	// One whose name isn't found tells it in its error.
	_, song := castFrom(a, s, sources.Stream{}, formatMP3)
	song.lost(httptest.NewRequest(http.MethodGet, told, nil), &url.Error{Op: "Get", URL: srv.URL, Err: &net.DNSError{Err: "no such host", Name: host}})
	log.SetOutput(out)
	if text := logged.String(); strings.Contains(text, host) || strings.Contains(text, "/rest/") || strings.Contains(text, "alice") {
		t.Errorf("logged %q", text)
	}
}

// goneDevice is the answer to a device that hung up once it had some of it.
type goneDevice struct {
	*httptest.ResponseRecorder
	left int
}

func (g *goneDevice) Write(b []byte) (int, error) {
	if g.left -= len(b); g.left < 0 {
		return 0, &net.OpError{Op: "write", Net: "tcp", Err: syscall.ECONNRESET}
	}
	return g.ResponseRecorder.Write(b)
}

// TestCastServerNotToBlame doesn't take the server for down as the device hangs
// up, nor as the offline cache's copy can't be read.
func TestCastServerNotToBlame(t *testing.T) {
	wait := castTranscodeWait
	castTranscodeWait = 0 // as it comes
	defer func() { castTranscodeWait = wait }()
	srv := subsonictest.New("alice", "sesame")
	defer srv.Close()
	srv.Hold = make(chan struct{})
	defer close(srv.Hold)
	a, s := castOnLoop(t, srv)
	if _, _, err := castPick(t, a, s, "s3", "MP3"); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	var song *castSong
	for _, c := range s.served {
		song = c.song
	}
	s.mu.Unlock()
	conn, req := a.serverConnection(), httptest.NewRequest(http.MethodGet, "/", nil)
	func() {
		defer func() {
			if recover() != http.ErrAbortHandler {
				t.Error("what the device didn't take passes for whole")
			}
		}()
		song.serve(&goneDevice{httptest.NewRecorder(), 100}, req)
	}()
	song.lost(req, &fs.PathError{Op: "read", Path: "copy", Err: syscall.EIO})
	if conn.isDown() {
		t.Error("the server is marked down")
	}
}

// TestCastServerLetsGo stops fetching a track from the server once it is
// neither cast nor queued, and goes on with what it fetched while it is,
// though it's handed to the device again.
func TestCastServerLetsGo(t *testing.T) {
	srv := subsonictest.New("alice", "sesame")
	defer srv.Close()
	srv.Hold = make(chan struct{})
	defer close(srv.Hold)
	a, s := castOnLoop(t, srv)
	uri, _, _ := castPick(t, a, s, "s3", "MP3")
	res, err := http.Get(uri)
	if err == nil {
		defer res.Body.Close()
	}
	s.mu.Lock()
	var song *castSong
	for _, c := range s.served {
		song = c.song
	}
	s.mu.Unlock()
	eventually(t, "the track fetched", func() bool {
		song.mu.Lock()
		defer song.mu.Unlock()
		return song.reader != nil
	})
	if again, _, _ := castPick(t, a, s, "s3", "MP3"); again != uri {
		t.Errorf("handed again at %q, not %q", again, uri)
	}
	s.keep(sourcedURL(media.SourceServer, "s3"))
	s.mu.Lock()
	kept := s.served[uri[strings.Index(uri, "/src/"):]].song
	s.mu.Unlock()
	if kept != song || song.ctx.Err() != nil {
		t.Error("a track handed again is fetched again")
	}
	s.keep()
	s.closing.Wait()
	if song.ctx.Err() == nil {
		t.Error("a track let go of is still fetched")
	}
	if code, _, _ := fetched(t, uri, ""); code != http.StatusNotFound {
		t.Errorf("a track let go of: %d", code)
	}
}

// TestCastServerCovers serves the cover two tracks of an album share for each:
// the one that plays keeps it as the other goes from the queue.
func TestCastServerCovers(t *testing.T) {
	srv := subsonictest.New("alice", "sesame")
	defer srv.Close()
	a, _ := newFarApp(t, func(*Options) {})
	signInFar(t, a, srv)
	loop := net.IPv4(127, 0, 0, 1)
	s, err := serveToCast(loop, loop, http.NotFoundHandler())
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	one, other := serverSong(srv, "s1"), serverSong(srv, "s2")
	urls := map[string]string{}
	for _, tr := range []media.Track{one, other} {
		urls[tr.ID] = a.castServerArt(s, tr, sourcedURL(media.SourceServer, strings.TrimPrefix(tr.ID, "srv:"))+"?retry=1")
	}
	s.keep(sourcedURL(media.SourceServer, "s1"))
	if code, h, _ := fetched(t, urls[one.ID], ""); code != 200 || h.Get("Content-Type") != "image/png" {
		t.Errorf("the cover of the track that plays: %d %q", code, h.Get("Content-Type"))
	}
	if code, _, _ := fetched(t, urls[other.ID], ""); code != http.StatusNotFound {
		t.Errorf("the cover of a track let go of: %d", code)
	}
}

// TestGoogleBeyondStream tells the files of a server that Google Cast devices
// don't play, by what the server tells of them, which may leave out the rate
// and the bits.
func TestGoogleBeyondStream(t *testing.T) {
	for _, c := range []struct {
		s      sources.Stream
		f      castFormat
		beyond bool
	}{
		{sources.Stream{SampleRate: 96000, BitDepth: 24, Bitrate: 4700}, formatFLAC, false},
		{sources.Stream{SampleRate: 192000, BitDepth: 24}, formatFLAC, true},
		{sources.Stream{SampleRate: 48000, BitDepth: 32}, formatFLAC, true},
		{sources.Stream{Bitrate: 5600}, formatFLAC, true},
		{sources.Stream{Bitrate: 2900}, formatFLAC, false},
		{sources.Stream{}, formatFLAC, false},
		{sources.Stream{BitDepth: 32}, formatWAV, true},
		{sources.Stream{BitDepth: 24, Bitrate: 9216}, formatWAV, false},
	} {
		if err := googleBeyondStream(c.s, c.f, "Living Room"); (err != nil) != c.beyond {
			t.Errorf("%s of %+v: %v", c.f.name, c.s, err)
		}
	}
}

// TestCastJellyfin casts a file of a Jellyfin server, whose sign-in goes in
// a header, which the device never gets.
func TestCastJellyfin(t *testing.T) {
	srv := jellyfintest.New("alice", "sesame")
	defer srv.Close()
	srv.Songs = append(srv.Songs, jellyfintest.Song{ID: "a4", Name: "Studio", AlbumID: "al2", Album: "Archive", ArtistID: "ar1", Artist: "Synthetic",
		Container: "flac", Codec: "flac", Index: 2, Seconds: 200, Kbps: 5000, SampleRate: 48000, BitDepth: 32, Data: []byte("fLaC and more")})
	a, _ := serverApp(t)
	if _, err := (&Accounts{a}).ServerLogin(t.Context(), srv.URL, "alice", "sesame"); err != nil {
		t.Fatal(err)
	}
	loop := net.IPv4(127, 0, 0, 1)
	s, err := serveToCast(loop, loop, http.NotFoundHandler())
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	c := a.serverConnection()
	for native, want := range map[string]struct{ kind, starts string }{
		"a1": {"audio/flac", "fLaC"}, "a2": {"audio/mpeg", "ID3"}, "a3": {"audio/mpeg", "ID3"}, "a4": {"audio/mpeg", "ID3"},
	} {
		st, err := c.src.Stream(t.Context(), native, sources.Original)
		if err != nil {
			t.Fatal(err)
		}
		c.keepStream(serverStreamKey(native, sources.Original), st)
		at, kind, err := a.googleSource(s, "Living Room")(sourcedURL(media.SourceServer, native))
		if err != nil || kind != want.kind {
			t.Fatalf("%s: %q, %v", native, kind, err)
		}
		code, h, body := fetched(t, s.url(at), "")
		if code != 200 || h.Get("Content-Type") != want.kind || !strings.HasPrefix(body, want.starts) {
			t.Errorf("%s: %d %q %.8q", native, code, h.Get("Content-Type"), body)
		}
		for k, v := range h {
			if strings.Contains(strings.Join(v, ""), jellyfintest.Token) {
				t.Errorf("%s: the device got the sign-in in %s", native, k)
			}
		}
	}
}

// TestCastAheadOwnServer queues the tracks of the user's music server once
// the server told of their files, asked of several at once, beside the
// player; one it doesn't have stops the queue there, and isn't asked of
// again at once. Signed out, none is queued. None is looked for on YouTube
// Music.
func TestCastAheadOwnServer(t *testing.T) {
	a := newQuietApp(t, nil)
	searched := false
	a.matcher.YouTube = finder(func(context.Context) ([]media.Item, error) {
		searched = true
		return nil, nil
	})
	srv := subsonictest.New("alice", "sesame")
	defer srv.Close()
	out := newCastOut(&heardEvents{})
	defer out.close()
	ahead := a.castAhead(out)
	s1 := serverSong(srv, "s1")
	if _, ok := ahead(s1); ok {
		t.Error("a track cast ahead while signed out of its server")
	}
	signInFar(t, a, srv)
	gone := serverSong(srv, "gone")
	out.mu.Lock()
	for i, tr := range []media.Track{castTrack("aaaaaaaaaaa"), s1, serverSong(srv, "s2"), gone, serverSong(srv, "s3")} {
		out.toldAhead = append(out.toldAhead, player.Ahead{UID: strconv.Itoa(i), Track: tr})
	}
	out.mu.Unlock()
	due := func() bool {
		out.mu.Lock()
		defer out.mu.Unlock()
		return out.syncDue
	}
	if _, ok := ahead(s1); ok {
		t.Error("a track cast ahead before the server told of its file")
	}
	eventually(t, "the queue due to be brought in line", due)
	for _, native := range []string{"s1", "s2"} {
		if url, ok := ahead(serverSong(srv, native)); !ok || url != sourcedURL(media.SourceServer, native) {
			t.Errorf("%s ahead at %q, %v", native, url, ok)
		}
	}
	calls := len(srv.Calls())
	if _, ok := ahead(gone); ok {
		t.Error("a track the server doesn't have cast ahead")
	}
	if url, ok := ahead(castTrack("aaaaaaaaaaa")); !ok || url != streamURL("aaaaaaaaaaa") {
		t.Errorf("a YouTube Music track ahead at %q, %v", url, ok)
	}
	time.Sleep(50 * time.Millisecond)
	if n := len(srv.Calls()); n != calls {
		t.Errorf("the server was asked %d times more of a track it doesn't have", n-calls)
	}
	if searched {
		t.Error("looked for the recording of a track of the music server")
	}
}

// TestKeepStream keeps the streams found last, more than a cast device
// queues, and lets the one found first go.
func TestKeepStream(t *testing.T) {
	c := &serverConn{streams: map[string]sources.Stream{}}
	for i := range maxStreamsKept + 1 {
		c.keepStream(strconv.Itoa(i), sources.Stream{Bitrate: i})
		c.keepStream("1", sources.Stream{Bitrate: -1})
	}
	if _, ok := c.stream("0"); ok || len(c.streams) != maxStreamsKept || len(c.found) != maxStreamsKept {
		t.Errorf("%d streams kept, by %d keys", len(c.streams), len(c.found))
	}
	if s, ok := c.stream(strconv.Itoa(maxStreamsKept)); !ok || s.Bitrate != maxStreamsKept {
		t.Error("the stream found last isn't kept")
	}
	if maxStreamsKept < 2*99 {
		t.Error("fewer streams are kept than a device's queue may need")
	}
}
