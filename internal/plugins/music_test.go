package plugins

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// seasidePlugin adds a source of music of the tests, with the source as
// this: it finds a song, a song of no ID, a song whose cover isn't at an
// https address, an album, an artist and a playlist, which it has no
// function to read; it fails for "broken". Its stream gives the audio of
// the tracks, with the user's own key, but of t2, which it gives none of,
// and of t3, which isn't at an https address.
const seasidePlugin = `
export default function activate(api) {
  try {
    api.music.addSource({ id: "bad", name: "Bad", search: 3 });
  } catch (e) {
    api.ui.toast(String(e));
  }
  try {
    api.music.addSource({ id: "no-name", name: " ", search() {} });
  } catch (e) {
    api.ui.toast(String(e));
  }
  api.music.addSource({
    id: "archive",
    name: "Archive",
    icon: "<svg viewBox='0 0 24 24'></svg>",
    key: "users-own-key",
    async search(query) {
      if (query === "broken") throw new Error("the service answered 401");
      return {
        tracks: [
          { id: "t1", title: "Low Tide", artists: [{ id: "ar1", name: "Tam Reed" }, "Guest"], album: { id: "al1", name: "Harbour" },
            durationMs: 198000.4, artwork: "https://img.example/t1.jpg", isrc: "GBAYE0601498", year: 2019 },
          { id: "", title: "No ID" },
          { id: "t9", title: "Plain Cover", artwork: [{ url: "http://img.example/t9.jpg", width: 300 }] },
        ],
        albums: [{ id: "al1", title: "Harbour", artists: ["Tam Reed"], kind: "album", year: "2019" }],
        artists: [{ id: "ar1", name: "Tam Reed" }],
        playlists: [{ id: "pl1", title: "Sea Songs" }],
      };
    },
    album(id) {
      return id === "al1" ? { id, title: "Harbour", tracks: [{ id: "t1", title: "Low Tide" }, { id: "t2", title: "High Tide" }] } : null;
    },
    artist(id) {
      return new Promise((resolve) => setTimeout(() => resolve({ id, name: "Tam Reed", albums: [{ id: "al1", title: "Harbour" }] }), 5));
    },
    stream(id, track) {
      if (id === "t2") return null;
      if (id === "t3") return { url: "http://audio.example/t3.flac" };
      return {
        url: "https://audio.example/" + id + ".flac?title=" + encodeURIComponent(track.title),
        headers: { Authorization: "Bearer " + this.key, Range: "bytes=5-" },
        format: ".FLAC",
        bitrate: 900.4,
        sampleRate: 44100,
      };
    },
  });
}`

// seaside is the source of the tests' plugin.
var seaside = media.PluginSource("seaside", "archive")

func seasideHost(t *testing.T) (*testHost, *app.Catalog) {
	t.Helper()
	h := newTestHost(t)
	h.install("seaside", manifest("seaside"), map[string]string{"index.js": seasidePlugin})
	h.enable("seaside")
	cat := h.a.Services().Catalog
	h.wait("the source", func() bool { return len(cat.MusicSources()) == 1 })
	for _, why := range []string{"the source's search is not a function", "the source's name is empty"} {
		if !h.ui.said(why) {
			t.Errorf("a source that %s is added", strings.TrimPrefix(why, "the source's "))
		}
	}
	return h, cat
}

// TestMusicSource searches a plugin's source of music and opens its pages:
// what it answers, by its service's own IDs, comes with the IDs of the
// source, links only to what it reads, artwork at https addresses only,
// and without the items of no ID; what it throws names it and its plugin.
// It goes as its plugin stops.
func TestMusicSource(t *testing.T) {
	h, cat := seasideHost(t)
	ctx := context.Background()
	src := cat.MusicSources()[0]
	if src.Source() != seaside || src.Name != "Archive" || src.PluginName != "SEASIDE" || !strings.HasPrefix(src.Icon, "<svg") ||
		src.Playlist != nil || src.Album == nil || src.Stream == nil {
		t.Errorf("the source is %+v", src)
	}
	res, err := cat.SourceSearch(ctx, seaside, "tide")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Tracks) != 2 || len(res.Albums) != 1 || len(res.Artists) != 1 || len(res.Playlists) != 0 {
		t.Fatalf("found %+v", res)
	}
	low := res.Tracks[0]
	if low.ID != "seaside.archive:t1" || low.Source != seaside || low.Title != "Low Tide" || low.DurationMs != 198000 ||
		!slices.Equal(low.Artists, []media.Ref{{ID: "seaside.archive:ar1", Name: "Tam Reed"}, {Name: "Guest"}}) ||
		low.Album == nil || *low.Album != (media.Ref{ID: "seaside.archive:al1", Name: "Harbour"}) ||
		len(low.Artwork) != 1 || low.Artwork[0].URL != "https://img.example/t1.jpg" || low.ISRC != "GBAYE0601498" || low.Year != "2019" {
		t.Errorf("the song is %+v", low)
	}
	if plain := res.Tracks[1]; plain.Title != "Plain Cover" || len(plain.Artwork) != 0 {
		t.Errorf("the song of a cover at http is %+v", plain)
	}
	if al := res.Albums[0]; al.ID != "seaside.archive:al1" || al.Kind != media.AlbumKindAlbum || al.Year != "2019" ||
		len(al.Artists) != 1 || al.Artists[0].Name != "Tam Reed" {
		t.Errorf("the album is %+v", al)
	}

	if al, err := cat.Album(ctx, "seaside.archive:al1"); err != nil || len(al.Tracks) != 2 || al.Tracks[1].ID != "seaside.archive:t2" {
		t.Errorf("Album = %+v, %v", al, err)
	}
	if ar, err := cat.Artist(ctx, "seaside.archive:ar1"); err != nil || ar.Name != "Tam Reed" || len(ar.Albums) != 1 {
		t.Errorf("Artist = %+v, %v", ar, err)
	}
	named := locales.LyricsSourcePluginName("Archive", "SEASIDE")
	for id, why := range map[string]string{"seaside.archive:al9": "it has no such album", "seaside.archive:pl1": "Archive has no playlists"} {
		var err error
		if strings.Contains(id, ":al") {
			_, err = cat.Album(ctx, id)
		} else {
			_, err = cat.Playlist(ctx, id)
		}
		if got := app.ErrorWords(err); got != locales.MusicSourceFailed(named, why) {
			t.Errorf("%s: %q", id, got)
		}
	}
	_, err = cat.SourceSearch(ctx, seaside, "broken")
	if got := app.ErrorWords(err); got != locales.MusicSourceFailed(named, "Error: the service answered 401") {
		t.Errorf("a search that throws: %q", got)
	}

	h.enable()
	h.wait("the source to go", func() bool { return len(cat.MusicSources()) == 0 })
	if _, err := cat.Album(ctx, "seaside.archive:al1"); app.ErrorWords(err) != locales.MusicSourceOff("SEASIDE") {
		t.Errorf("an album of a plugin that stopped: %q", app.ErrorWords(err))
	}
}

// TestMusicSourceStreams asks a plugin's source for the audio of its
// tracks: an https address, fetched with the headers it gives but those
// the engine sets itself; null, none, which plays from its recording; an
// http address fails. Track info tells the source and the stream found.
func TestMusicSourceStreams(t *testing.T) {
	h, cat := seasideHost(t)
	ctx := context.Background()
	src := cat.MusicSources()[0]
	low := media.Track{ID: "seaside.archive:t1", Source: seaside, Title: "Low Tide"}
	s, err := src.Stream(ctx, "t1", low)
	if err != nil || s.URL != "https://audio.example/t1.flac?title=Low%20Tide" || s.Format != "flac" || s.Bitrate != 900 ||
		s.SampleRate != 44100 || s.Authorize == nil {
		t.Fatalf("Stream = %+v, %v", s, err)
	}
	req, _ := http.NewRequest(http.MethodGet, s.URL, nil)
	req.Header.Set("Range", "bytes=0-")
	s.Authorize(req)
	if req.Header.Get("Authorization") != "Bearer users-own-key" || req.Header.Get("Range") != "bytes=0-" {
		t.Errorf("the request's headers are %v", req.Header)
	}
	if _, err := src.Stream(ctx, "t2", low); !errors.Is(err, app.ErrNoStream) {
		t.Errorf("a stream of null: %v", err)
	}
	if _, err := src.Stream(ctx, "t3", low); err == nil || !strings.Contains(err.Error(), "isn't an https address") {
		t.Errorf("a stream at http: %v", err)
	}

	svc := h.a.Services()
	if ps, err := svc.Player.Prepare(ctx, low); err != nil || !strings.Contains(ps.URL, "/src/seaside.archive/") {
		t.Fatalf("Prepare = %+v, %v", ps, err)
	}
	info, err := svc.Player.TrackInfo(ctx, low, nil)
	if err != nil || info.Plugin == nil || info.Plugin.Source != "Archive" || info.Plugin.Plugin != "SEASIDE" || !info.Plugin.Found ||
		info.Plugin.Format != "flac" || info.Plugin.Bitrate != 900 {
		t.Errorf("TrackInfo = %+v, %v", info.Plugin, err)
	}
}
