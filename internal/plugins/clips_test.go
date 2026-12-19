package plugins

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/grafana/sobek"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
)

// clipPlugin answers for the songs of the tracks of its tests, with the
// source as this: a clip at an address, none, a file of its folder once a promise settles, a throw,
// an address that isn't https, and no answer at all.
const clipPlugin = `
export default function activate(api) {
  try {
    api.clips.addSource({ id: "bad", clip: 3 });
  } catch (e) {
    api.ui.toast(String(e));
  }
  api.clips.addSource({
    id: "loops",
    base: "https://clips.example/",
    clip(track) {
      switch (track.id) {
        case "yt:url": return { url: this.base + track.title + ".mp4" };
        case "yt:none": return null;
        case "yt:file": return new Promise((resolve) => setTimeout(() => resolve({ file: "clips/kites.webm" }), 10));
        case "yt:throws": throw new Error("the service changed its addresses");
        case "yt:http": return { url: "http://clips.example/kites.mp4" };
        case "yt:both": return { url: "https://clips.example/a.mp4", file: "clips/kites.webm" };
        case "yt:string": return "https://clips.example/kites.mp4";
        case "yt:gif": return { url: "https://clips.example/kites.gif", type: "image/gif" };
        case "yt:never": return new Promise(() => {});
      }
    },
  });
}`

func clipHost(t *testing.T) (*testHost, *ClipSource) {
	t.Helper()
	h := newTestHost(t)
	h.install("canvas", manifest("canvas"), map[string]string{"index.js": clipPlugin, "clips/kites.webm": "webm of kites"})
	h.enable("canvas")
	h.wait("the source", func() bool { return len(h.ClipSources()) == 1 })
	if !h.ui.said("the source's clip is not a function") {
		t.Error("a source of no clip function is added")
	}
	return h, h.ClipSources()[0]
}

func song(id string) media.Track {
	return media.Track{ID: id, Source: media.SourceYouTube, Title: "Kites", Artists: []media.Ref{{Name: "Ada Field"}}, DurationMs: 30000}
}

// TestClipSource asks a plugin's source for the clips of songs: at an
// https address, in a file of its folder, or none; what it answers
// otherwise fails.
func TestClipSource(t *testing.T) {
	h, src := clipHost(t)
	if src.ID != "canvas.loops" || src.Name != "CANVAS" || src.Key() != "canvas@1.0.0/loops" {
		t.Errorf("the source is %s, %q, %s", src.ID, src.Name, src.Key())
	}
	if got := h.SongClipSources(); len(got) != 1 || got[0] != src {
		t.Errorf("the sources asked are %v", got)
	}
	if !h.a.Services().Player.HasClips() {
		t.Error("the app has no clips with the plugin's")
	}
	ctx := context.Background()
	clip, err := src.SongClip(ctx, song("yt:url"))
	if err != nil || clip.URL != "https://clips.example/Kites.mp4" || clip.Mime != "video/mp4" || clip.Open != nil {
		t.Errorf("a clip at an address: %+v, %v", clip, err)
	}
	if _, err := src.SongClip(ctx, song("yt:none")); !errors.Is(err, app.ErrNoClip) {
		t.Errorf("none: %v", err)
	}
	clip, err = src.SongClip(ctx, song("yt:file"))
	if err != nil || clip.File != "clips/kites.webm" || clip.Mime != "video/webm" || clip.Open == nil {
		t.Fatalf("a clip in a file: %+v, %v", clip, err)
	}
	r, err := clip.Open()
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(r)
	r.Close()
	if string(data) != "webm of kites" {
		t.Errorf("the file holds %q", data)
	}
	for id, want := range map[string]string{
		"yt:throws": "changed its addresses",
		"yt:http":   "isn't an https address",
		"yt:both":   "a url and a file",
		"yt:string": "not an object",
		"yt:gif":    "image/gif",
	} {
		if _, err := src.SongClip(ctx, song(id)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, not %q", id, err, want)
		}
		// Each answer that isn't a failure starts the count again.
		src.SongClip(ctx, song("yt:none"))
	}
	if f := src.Failed(); f != "" {
		t.Errorf("failures apart failed it: %s", f)
	}
}

// TestClipSourceFails stops asking a source that failed three times in a
// row, until its plugin starts again, and tells why; a caller that gives
// up, or the plugin that stops, isn't the source's failure.
func TestClipSourceFails(t *testing.T) {
	h, src := clipHost(t)
	ctx := context.Background()
	gone, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	if _, err := src.SongClip(gone, song("yt:never")); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a source that doesn't answer: %v", err)
	}
	for range 2 {
		src.SongClip(ctx, song("yt:throws"))
	}
	if src.Failed() != "" {
		t.Fatal("failed after two failures")
	}
	h.ui.mu.Lock()
	changes := h.ui.changes
	h.ui.mu.Unlock()
	src.SongClip(ctx, song("yt:throws"))
	if f := src.Failed(); !strings.Contains(f, "changed its addresses") {
		t.Errorf("failed with %q", f)
	}
	if len(h.SongClipSources()) != 0 || len(h.ClipSources()) != 1 {
		t.Error("a source that failed is asked")
	}
	h.wait("the window to hear of it", func() bool {
		h.ui.mu.Lock()
		defer h.ui.mu.Unlock()
		return h.ui.changes > changes
	})
	if h.a.Services().Player.HasClips() {
		t.Error("the app has clips of a source that failed")
	}

	// Started again, its plugin's source is asked again.
	h.enable()
	h.wait("the source to go", func() bool { return len(h.ClipSources()) == 0 })
	if _, err := src.SongClip(ctx, song("yt:url")); !errors.Is(err, errClipStopped) {
		t.Errorf("the source of a plugin that stopped: %v", err)
	}
	h.enable("canvas")
	h.wait("the source again", func() bool { return len(h.SongClipSources()) == 1 })
	if f := h.ClipSources()[0].Failed(); f != "" {
		t.Errorf("started again, it failed with %q", f)
	}
}

// albumPlugin answers for the albums of its tests: a rendition, a list of
// them, none, a throw, and answers MixMusic doesn't take. Its second
// source gives songs' clips only, and its third albums' only.
const albumPlugin = `
export default function activate(api) {
  try {
    api.clips.addSource({ id: "neither" });
  } catch (e) {
    api.ui.toast(String(e));
  }
  try {
    api.clips.addSource({ id: "bad", album: "no" });
  } catch (e) {
    api.ui.toast(String(e));
  }
  api.clips.addSource({
    id: "albums",
    host: "https://clips.example/",
    album(query) {
      switch (query.title) {
        case "one": return { url: this.host + query.album + ".mp4", width: 720, height: 720, bitrate: 900000, codec: "h264" };
        case "list": return [{ url: this.host + "a.mp4", width: 480, codec: "hevc" }, { url: this.host + "b.mp4", width: 1080 }];
        case "none": return null;
        case "empty": return [];
        case "later": return new Promise((resolve) => setTimeout(() => resolve({ url: this.host + query.artists.join("+") + ".mp4", bitrate: query.length }), 10));
        case "throws": throw new Error("the service changed its addresses");
        case "http": return { url: "http://clips.example/a.mp4" };
        case "webm": return { url: "https://clips.example/a.webm", type: "video/webm" };
        case "vp9": return { url: "https://clips.example/a.mp4", codec: "vp9" };
        case "string": return "https://clips.example/a.mp4";
        case "mixed": return [{ url: "http://clips.example/a.mp4" }, { url: "https://clips.example/b.mp4", codec: "vp9" }, { url: "https://clips.example/c.mp4", codec: "avc1.64001f", width: 719.6, height: 404.4, bitrate: 1500000.5 }, { url: "https://clips.example/d.mp4", codec: "hev1.1.6.L93.B0" }];
        case "spelled": return [{ url: "https://clips.example/a.mp4", codec: "H.264" }, { url: "https://clips.example/b.mp4", codec: "H.265" }, { url: "https://clips.example/c.mp4", codec: "hev1.1.6.L93.B0" }];
        case "allbad": return [{ url: "http://clips.example/a.mp4" }, { url: "https://clips.example/b.mp4", codec: "vp9" }];
      }
    },
  });
  api.clips.addSource({ id: "songs", clip: () => null });
}`

// TestAlbumClips asks a plugin's source for the renditions of an album's
// clip: one or a list, at https addresses, of MP4 in H.264 or HEVC, with
// the album's title, artists and length; none, and what MixMusic doesn't
// take, fails, and a source gives songs' clips, albums', or both.
func TestAlbumClips(t *testing.T) {
	h := newTestHost(t)
	h.install("albums", manifest("albums"), map[string]string{"index.js": albumPlugin})
	h.enable("albums")
	h.wait("the sources", func() bool { return len(h.ClipSources()) == 2 })
	for _, want := range []string{"neither a clip", "album is not a function"} {
		if !h.ui.said(want) {
			t.Errorf("a source of %q is added", want)
		}
	}
	songs, albums := h.SongClipSources(), h.AlbumClipSources()
	if len(songs) != 1 || songs[0].Key() != "albums@1.0.0/songs" || len(albums) != 1 || albums[0].Key() != "albums@1.0.0/albums" {
		t.Fatalf("songs' sources %v, albums' %v", songs, albums)
	}
	src := h.ClipSources()[0]
	if _, err := src.SongClip(context.Background(), song("yt:any")); !errors.Is(err, app.ErrNoClip) {
		t.Errorf("an album's source asked for a song's clip: %v", err)
	}
	ctx := context.Background()
	ask := func(title string) ([]app.ClipRendition, error) {
		return albums[0].AlbumClips(ctx, app.ClipQuery{Title: title, Artists: []string{"Ada Field", "Bo"}, Album: "Paper", Length: 211 * time.Second})
	}
	rs, err := ask("one")
	want := app.ClipRendition{URL: "https://clips.example/Paper.mp4", Mime: "video/mp4", Codec: "avc1", Width: 720, Height: 720, Bitrate: 900000}
	if err != nil || len(rs) != 1 || rs[0] != want {
		t.Errorf("a rendition: %+v, %v", rs, err)
	}
	rs, err = ask("list")
	if err != nil || len(rs) != 2 || rs[0].Codec != "hvc1" || rs[1].Codec != "avc1" || rs[1].Width != 1080 {
		t.Errorf("a list: %+v, %v", rs, err)
	}
	rs, err = ask("later")
	if err != nil || len(rs) != 1 || rs[0].URL != "https://clips.example/Ada%20Field+Bo.mp4" || rs[0].Bitrate != 211000 {
		t.Errorf("the query of a promise: %+v, %v", rs, err)
	}
	for _, title := range []string{"none", "empty"} {
		if _, err := ask(title); !errors.Is(err, app.ErrNoClip) {
			t.Errorf("%s: %v", title, err)
		}
	}
	for title, want := range map[string]string{
		"throws": "changed its addresses",
		"http":   "isn't an https address",
		"webm":   "video/webm",
		"vp9":    "vp9",
		"string": "not a rendition",
	} {
		if _, err := ask(title); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, not %q", title, err, want)
		}
		ask("none")
	}
	if f := src.Failed(); f != "" {
		t.Errorf("failures apart failed it: %s", f)
	}
	for range 3 {
		ask("throws")
	}
	if len(h.AlbumClipSources()) != 0 || len(h.SongClipSources()) != 1 {
		t.Error("a source that failed is asked")
	}
}

// TestAlbumClipsMixed leaves out the renditions MixMusic can't use, takes
// codecs with RFC 6381's parameters and rounds fractions, and fails only
// when none is usable; each function counts its failures apart.
func TestAlbumClipsMixed(t *testing.T) {
	h := newTestHost(t)
	h.install("albums", manifest("albums"), map[string]string{"index.js": albumPlugin})
	h.enable("albums")
	h.wait("the sources", func() bool { return len(h.ClipSources()) == 2 })
	src := h.ClipSources()[0]
	ctx := context.Background()
	ask := func(title string) ([]app.ClipRendition, error) {
		return src.AlbumClips(ctx, app.ClipQuery{Title: title, Album: "Paper"})
	}
	if rs, err := ask("spelled"); err != nil || len(rs) != 3 || rs[0].Codec != "avc1" || rs[1].Codec != "hvc1" || rs[2].Codec != "hev1" {
		t.Errorf("codecs as H.264, H.265 and hev1: %+v, %v", rs, err)
	}
	rs, err := ask("mixed")
	if err != nil || len(rs) != 2 {
		t.Fatalf("a list with two usable renditions: %+v, %v", rs, err)
	}
	if rs[0].URL != "https://clips.example/c.mp4" || rs[0].Codec != "avc1" || rs[0].Width != 720 || rs[0].Height != 404 || rs[0].Bitrate != 1500001 || rs[1].Codec != "hev1" {
		t.Errorf("the renditions are %+v", rs)
	}
	if _, err := ask("allbad"); err == nil || !strings.Contains(err.Error(), "https") {
		t.Errorf("none usable: %v", err)
	}
	// Songs' failures don't stop albums' function, nor albums' songs'.
	for range 3 {
		src.told(songKind, errors.New("its songs' service moved"))
	}
	if src.failedAt(songKind) == "" || src.failedAt(albumKind) != "" || len(h.AlbumClipSources()) != 1 {
		t.Errorf("failed: albums %q, songs %q", src.failedAt(albumKind), src.failedAt(songKind))
	}
	for range 3 {
		ask("throws")
	}
	if src.failedAt(albumKind) == "" || len(h.AlbumClipSources()) != 0 {
		t.Error("albums' function that failed is asked")
	}
	if src.Failed() == "" {
		t.Error("a source whose every function stopped isn't said to have")
	}
}

// TestClipSourceFailedWhenAllStopped says a source failed only once every
// function it has stopped.
func TestClipSourceFailedWhenAllStopped(t *testing.T) {
	stub := func(sobek.Value, ...sobek.Value) (sobek.Value, error) { return nil, nil }
	c := &ClipSource{clip: stub, album: stub, pl: &plugin{h: &Host{}}}
	c.failed[albumKind] = "its album service moved"
	if c.Failed() != "" {
		t.Errorf("failed with songs' function asked: %q", c.Failed())
	}
	c.failed[songKind] = "its song service moved"
	if c.Failed() != "its song service moved" {
		t.Errorf("failed with both stopped: %q", c.Failed())
	}
}
