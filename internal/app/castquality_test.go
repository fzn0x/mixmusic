package app

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/stream"
	"github.com/fzn0x/mixmusic/internal/upnp"
	"github.com/fzn0x/mixmusic/internal/upnp/upnptest"
)

// twoFiles has r find another file of a song for each quality: Bs for the best,
// and s's, fewer of them, for Data saver.
func twoFiles(t *testing.T, r *stream.Resolver) {
	files := map[string][]byte{"/best": bytes.Repeat([]byte("B"), 5000), "/saver": bytes.Repeat([]byte("s"), 4000)}
	yt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(files[r.URL.Path]))
	}))
	t.Cleanup(yt.Close)
	r.Direct = nil
	r.Run = func(context.Context, ...string) ([]byte, error) {
		name, itag := "/best", 774
		if r.Quality() != stream.QualityBest {
			name, itag = "/saver", 249
		}
		size := len(files[name])
		return fmt.Appendf(nil, `{"url": "%s%s?itag=%d&clen=%d&lmt=17&expire=%d", "ext": "webm", "acodec": "opus", "filesize": %d}`,
			yt.URL, name, itag, size, time.Now().Add(6*time.Hour).Unix(), size), nil
	}
}

// castPart checks the bytes a device gets of a song it asks for at uri.
func castPart(t *testing.T, what, uri, want string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, uri, nil)
	req.Header.Set("Range", "bytes=3000-3003")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if got, _ := io.ReadAll(res.Body); string(got) != want {
		t.Errorf("%s: %d %q of %q, not %q", what, res.StatusCode, got, res.Header.Get("Content-Range"), want)
	}
}

// TestCastKeepsItsFile has a cast device get every part of a song from the file
// it started with, as the quality changes: until the song is cast again, or
// another is (#1662).
func TestCastKeepsItsFile(t *testing.T) {
	r := stream.NewResolver(nil, "")
	twoFiles(t, r)
	loop := net.IPv4(127, 0, 0, 1)
	s, err := serveToCast(loop, loop, stream.NewProxy(r))
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	const song, next = "http://127.0.0.1:1/yt/abcdefghijk", "http://127.0.0.1:1/yt/lmnopqrstuv"
	part := func(what, path, want string) {
		t.Helper()
		castPart(t, what, s.url(path), want)
	}
	out := newCastOut(&heardEvents{})
	defer out.close()
	out.session, out.served, out.fetched = &fakeSession{}, s.url, s.fetched.Load
	out.contentType = func(string, bool) string { return "audio/webm" }
	out.keep, out.anew = s.keep, s.anew

	if err := out.Load(song, audio.Cue{}); err != nil {
		t.Fatal(err)
	}
	part("the song starts", "/yt/abcdefghijk", "BBBB")
	r.SetQuality(stream.QualitySaver)
	part("after the quality changed", "/yt/abcdefghijk", "BBBB")
	s.keep(song+"?retry=1", next)
	part("with the next queued", "/yt/abcdefghijk", "BBBB")
	part("the next song", "/yt/lmnopqrstuv", "ssss")
	if err := out.Load(song+"?retry=1", audio.Cue{}); err != nil {
		t.Fatal(err)
	}
	part("cast again", "/yt/abcdefghijk", "ssss")

	r.SetQuality(stream.QualityBest)
	part("cast again, after the quality changed back", "/yt/abcdefghijk", "ssss")
	s.keep(next)
	if len(s.held) != 0 {
		t.Errorf("it holds the files of %d songs that are neither cast nor queued", len(s.held))
	}
	part("queued again later", "/yt/abcdefghijk", "BBBB")
}

// nextServices prepares b, a renderer's next song, at the stream that at
// tells, once the player plays it, and before that finds the network gone as
// often as gone says, until back is closed.
type nextServices struct {
	farServices
	at   func(player.Source) player.Source
	gone *atomic.Int32
	back chan struct{}
}

func (s nextServices) Prepare(ctx context.Context, t media.Track) (player.Source, error) {
	src, err := s.farServices.Prepare(ctx, t)
	if err != nil || t.ID != castTracks("b")[0].ID || !player.PlaysNow(ctx) {
		return src, err
	}
	if s.gone.Add(-1) >= 0 {
		return player.Source{}, player.ErrOffline
	}
	return s.at(src), nil
}

func (s nextServices) PrepareStream(ctx context.Context, t media.Track) (player.Source, error) {
	return s.Prepare(ctx, t)
}

func (s nextServices) Online(context.Context) bool { return false }
func (s nextServices) KickOnline()                 {}

func (s nextServices) WaitOnline(ctx context.Context) error {
	select {
	case <-s.back:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// TestRendererKeepsTheNextFile has a renderer that goes on by itself to the
// song it was handed ahead get the rest of it from the file it fetched the
// start of, though the quality changed between (#1662).
func TestRendererKeepsTheNextFile(t *testing.T) {
	same := func(s player.Source) player.Source { return s }
	for _, tc := range []struct {
		name string
		at   func(player.Source) player.Source
		gone int32
	}{
		{"the stream handed ahead", same, 0},
		{"its signed-out stream", func(s player.Source) player.Source { s.URL = signedOutURL(castKey(s.URL)); return s }, 0},
		{"its 5.1 audio", func(s player.Source) player.Source { s.URL = surroundStreamURL(castKey(s.URL)); return s }, 0},
		{"after the network was gone", same, 1},
	} {
		t.Run(tc.name, func(t *testing.T) { rendererKeepsTheNextFile(t, tc.at, tc.gone) })
	}
}

func rendererKeepsTheNextFile(t *testing.T, at func(player.Source) player.Source, gone int32) {
	fake := upnptest.New(t, upnptest.Options{Name: "Kitchen TV"})
	ssdp := upnptest.NewResponder(t, fake.Location())
	a, _ := newFarApp(t, func(o *Options) {
		o.RendererSearch = func(ctx context.Context) ([]upnp.Renderer, error) {
			return upnp.Search(ctx, upnp.SearchOptions{To: ssdp.Addr(), From: "127.0.0.1:0", Wait: 200 * time.Millisecond})
		}
	})
	a.proxy.Kept = nil // the rig's own downloads
	twoFiles(t, a.resolver)
	svc := nextServices{farServices{castServices{playerServices{a}}}, at, new(atomic.Int32), make(chan struct{})}
	svc.gone.Store(gone)
	engine := &quietStream{}
	p := player.New(svc, engine, connectDevice{a}, player.Saved{})
	engine.p.Store(p)
	a.goPlayer.Store(p)
	t.Cleanup(func() { a.stopCasting(); p.Close(); p.Flush() })
	a.browseCast()
	b := castTracks("b")[0].ID
	p.PlayTracks(castTracks("a", "b", "c"), 0)
	waitPlayer(t, p, "a on the computer", func(s player.State) bool { return s.Playing && !s.Loading })
	if err := (&Player{a}).Cast(context.Background(), "upnp:"+fake.UDN()); err != nil {
		t.Fatal(err)
	}
	waitPlayer(t, p, "a on the renderer", func(s player.State) bool { return s.Remote && s.Playing && !s.Loading })

	next := fake.Wait(t, "SetNextAVTransportURI", 1).Args["NextURI"]
	castPart(t, "b, fetched ahead", next, "BBBB")
	a.resolver.SetQuality(stream.QualitySaver)
	fake.Finish()
	if gone > 0 {
		waitPlayer(t, p, "b waiting for the network", func(s player.State) bool { return s.Waiting })
	}
	close(svc.back)
	waitPlayer(t, p, "b on the renderer", func(s player.State) bool {
		c, _ := s.Current()
		return c.Track.ID == b && s.Playing && !s.Loading
	})
	after := fake.Wait(t, "SetNextAVTransportURI", 2).Args["NextURI"]
	if _, uri, _ := fake.State(); uri != next {
		t.Fatalf("the renderer plays %q, not what it was handed ahead", uri)
	}
	castPart(t, "b, as it plays", next, "BBBB")
	castPart(t, "c, fetched ahead", after, "ssss")

	// Played again from the queue, it starts in the file found now.
	p.PlayTracks(castTracks("b"), 0)
	fake.Wait(t, "SetAVTransportURI", 2)
	castPart(t, "b, cast again", next, "ssss")
}
