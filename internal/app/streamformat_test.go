package app

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/stream"
	"github.com/fzn0x/mixmusic/internal/upnp"
)

// inFormat is Normal, signed out, in the format f.
func inFormat(f settings.Format) func(*settings.Settings) {
	return func(s *settings.Settings) {
		quality(settings.QualityNormal, false)(s)
		s.StreamFormat = f
	}
}

// holdsIn reports the type of the copy the cache holds of key.
func (n *raisedApp) holdsIn(key string) string {
	_, mime, _ := n.cache.Find(key)
	return mime
}

// TestAACIsHeard plays a song the cache keeps in Opus in AAC, asked to play now
// or readied, once Format is AAC, and keeps it so (#1622). In Automatic again,
// that copy plays.
func TestAACIsHeard(t *testing.T) {
	n := newRaisedApp(t, stream.QualityNormal, inFormat(settings.FormatAuto))
	n.aac.Store(true)
	if src := n.prepares(t, true); !src.Cached {
		t.Fatalf("in Automatic it is prepared as %+v", src)
	}
	n.choose(t, inFormat(settings.FormatAAC))
	for _, now := range []bool{true, false} {
		if src := n.prepares(t, now); src.Cached || src.URL != streamURL(raisedSong)+"?format=aac" {
			t.Fatalf("in AAC, now %v, it is prepared as %+v", now, src)
		}
	}
	src := n.prepares(t, false)
	if got := n.plays(t, src); got != "a" {
		t.Errorf("it plays %q", got)
	}
	eventually(t, "the copy in AAC", func() bool { return n.holdsIn(raisedSong) == "audio/mp4" })
	for _, f := range []settings.Format{settings.FormatAAC, settings.FormatAuto} {
		n.choose(t, inFormat(f))
		if src := n.prepares(t, true); !src.Cached || n.plays(t, src) != "a" {
			t.Errorf("in %q the next play is prepared as %+v", f, src)
		}
	}
	if runs := n.runs.Load(); runs != 1 {
		t.Errorf("yt-dlp ran %d times", runs)
	}
}

// TestFetchAheadFollowsTheFormat fetches the songs ahead again, which the cache
// keeps in Opus, once Format is AAC, and those YouTube has no AAC of stay.
func TestFetchAheadFollowsTheFormat(t *testing.T) {
	for want, aac := range map[string]bool{"audio/mp4": true, "audio/webm": false} {
		n := newRaisedApp(t, "", inFormat(settings.FormatAuto))
		n.aac.Store(aac)
		keys := []string{"raisedbbbbb", "raisedccccc"}
		all := func(mime string) func() bool {
			return func() bool {
				return !slices.ContainsFunc(keys, func(k string) bool { return n.holdsIn(k) != mime })
			}
		}
		n.fetchAhead([]media.Track{ytTrack(keys[0]), ytTrack(keys[1])})
		eventually(t, "the songs in Opus", all("audio/webm"))
		n.settled(t)
		runs := n.runs.Load()
		n.choose(t, inFormat(settings.FormatAAC))
		eventually(t, "a look at the songs again", func() bool { return n.runs.Load() == runs+2 })
		eventually(t, "the songs in "+want, all(want))
		n.settled(t)
		if _, count := n.cache.Usage(); count != 2 || n.runs.Load() != runs+2 {
			t.Errorf("the cache tells of %d songs, and yt-dlp ran %d times more", count, n.runs.Load()-runs)
		}
	}
}

// TestDownloadsAskForTheFormat downloads a song the cache keeps in Opus in
// AAC, once Format is AAC, and from the cache in Automatic.
func TestDownloadsAskForTheFormat(t *testing.T) {
	aac, err := os.ReadFile(filepath.Join("..", "..", "mp4", "testdata", "faststart.m4a"))
	if err != nil {
		t.Fatal(err)
	}
	for f, want := range map[settings.Format]string{settings.FormatAAC: "audio/mp4", settings.FormatAuto: "audio/webm"} {
		n := newRaisedApp(t, "", inFormat(f))
		n.files["aac"] = aac
		n.aac.Store(true)
		n.keeps(raisedSong, webmOf(t), stream.QualityNormal)
		n.downloads.Start()
		if (&Downloads{n.App}).Add([]media.Track{ytTrack(raisedSong)}) != 1 {
			t.Fatal("the song wasn't added")
		}
		eventually(t, "the download", func() bool { return n.downloads.Snapshot().HasVideo(raisedSong) })
		rec := httptest.NewRecorder()
		n.downloads.Serve(rec, httptest.NewRequest(http.MethodGet, stream.Path(raisedSong), nil), raisedSong)
		if got := rec.Header().Get("Content-Type"); got != want {
			t.Errorf("in %q the download is in %s", f, got)
		}
		if fetched := n.runs.Load() > 0; fetched != (f == settings.FormatAAC) {
			t.Errorf("in %q it is fetched: %v", f, fetched)
		}
	}
}

// TestCastTellsTheFormat tells a cast device the type of what it then gets: of
// a song handed ahead, before its stream is found, whether YouTube has it in
// AAC or not, and of the stream a song starts with signed out.
func TestCastTellsTheFormat(t *testing.T) {
	loop := net.IPv4(127, 0, 0, 1)
	rig := func(t *testing.T, fn func(*settings.Settings), aac bool) (*raisedApp, *castServer) {
		n := newRaisedApp(t, "", fn)
		n.aac.Store(aac)
		server, err := serveCast(loop, loop, n.proxy, true)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(server.close)
		return n, server
	}
	gets := func(t *testing.T, server *castServer, path string) (mime, body string) {
		t.Helper()
		res, err := http.Get(server.url(path))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != http.StatusOK || len(b) == 0 {
			t.Fatalf("%s answers %s with %d bytes: %v", path, res.Status, len(b), err)
		}
		return res.Header.Get("Content-Type"), string(b[:1])
	}
	both := upnp.Sink{"http-get:*:audio/webm:*", "http-get:*:audio/x-m4a:*"}
	for _, tt := range []struct {
		name             string
		fn               func(*settings.Settings)
		aac              bool
		told, mime, body string
	}{
		{"in Automatic", inFormat(settings.FormatAuto), true, "audio/webm", "audio/webm", "n"},
		{"in AAC", inFormat(settings.FormatAAC), true, "audio/x-m4a", "audio/x-m4a", "a"},
		{"in AAC, of a song without", inFormat(settings.FormatAAC), false, "audio/x-m4a", "audio/webm", "n"},
		{"in AAC, at data saver", func(s *settings.Settings) {
			quality(settings.QualitySaver, false)(s)
			s.StreamFormat = settings.FormatAAC
		}, true, "audio/webm", "audio/webm", "s"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			n, server := rig(t, tt.fn, tt.aac)
			path, told, err := n.rendererSource(both, server, "Kitchen TV")(streamURL(raisedSong))
			if err != nil || told != tt.told {
				t.Fatalf("the device is told %q: %v", told, err)
			}
			if mime, body := gets(t, server, path); mime != tt.mime || body != tt.body {
				t.Errorf("it gets %q as %q", body, mime)
			}
		})
	}
	t.Run("signed out, before the account's", func(t *testing.T) {
		n, server := rig(t, func(s *settings.Settings) {
			quality(settings.QualityBest, true)(s)
			s.StreamFormat = settings.FormatAAC
		}, true)
		n.keeps(raisedSong, []byte("saver"), stream.QualitySaver)
		n.hold = "best" // the account's, or either may come first
		if s, signedOut, err := n.resolver.ResolveFirst(context.Background(), raisedSong); err != nil || !signedOut {
			t.Fatalf("it starts with %+v, signed out %v: %v", s, signedOut, err)
		}
		path, told, err := n.googleSource(server, "Kitchen TV")(signedOutURL(raisedSong))
		if err != nil {
			t.Fatal(err)
		}
		if mime, body := gets(t, server, path); baseType(mime) != told || body != "a" {
			t.Errorf("told %q, the device gets %q as %q", told, body, mime)
		}
	})
}
