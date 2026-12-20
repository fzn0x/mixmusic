package plugins

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

// onlyPluginSources switches MixMusic's own sources of lyrics off, so that
// a test asks those of its plugins alone, and nothing on the network.
func onlyPluginSources(t *testing.T, h *testHost) {
	t.Helper()
	_, err := h.a.Services().Preferences.Update(func(s *settings.Settings) {
		s.LyricsSources = nil
		for _, key := range settings.LyricsSourceKeys {
			s.LyricsSources = append(s.LyricsSources, settings.LyricsSource{Key: key, Off: true})
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

// songTitled is a song of YouTube Music titled title, whose ID is id.
func songTitled(id, title string) media.Track {
	return media.Track{ID: "yt:" + id, Source: media.SourceYouTube, Title: title, Artists: []media.Ref{{Name: "Artist"}},
		Album: &media.Ref{Name: "Album"}, DurationMs: 200000}
}

const archive = `
export default function activate(api) {
  let asked = 0;
  api.commands.register({ id: "asked", title: "Asked", run: () => api.ui.toast("asked " + asked) });
  api.lyrics.addSource({
    id: "archive",
    name: "Archive",
    credit: "The Archive",
    async get(track, query) {
      asked++;
      switch (track.title) {
        case "Plain": return "One\nTwo\nThree";
        case "LRC": return "[00:01.00]One\n[00:03.00]<00:03.00>Two <00:03.50>words";
        case "None": return null;
        case "Throws": throw new Error("the archive is closed");
        case "Odd": return 42;
        case "Slow": return new Promise(() => {});
        case "Asks back": {
          const found = await api.catalog.lyrics(track).then(() => "found", (e) => "none: " + e.message);
          return { synced: false, lines: [{ text: found }] };
        }
      }
      return {
        synced: true,
        sourceUrl: "https://archive.example/song",
        lines: [
          { timeMs: 1000.4, text: query.title + " by " + query.artist + " on " + query.album + ", " + query.durationMs },
          { timeMs: 3000, text: "Two", words: [{ text: "Two", startMs: 3000, endMs: 3400 }] },
        ],
      };
    },
  });
}`

// TestLyricsSource asks a plugin's source of lyrics for a track as
// MixMusic's own are asked: its lyrics, or their text, credited as it
// asks; none, or out of reach when it throws or takes too long.
func TestLyricsSource(t *testing.T) {
	h := newTestHost(t)
	onlyPluginSources(t, h)
	h.install("archive", manifest("archive"), map[string]string{"index.js": archive})
	h.enable("archive")
	catalog := h.a.Services().Catalog
	key := settings.PluginLyricsKey("archive", "archive")
	h.wait("the source", func() bool { return catalog.PluginLyricsSourceName(key) != "" })
	if got := catalog.PluginLyricsSourceName(key); got != "Archive (ARCHIVE)" {
		t.Errorf("the source is named %q", got)
	}
	lyricsOf := func(ctx context.Context, id, title string) (lyrics.Lyrics, error) {
		return catalog.Lyrics(ctx, songTitled(id, title))
	}
	ctx := context.Background()

	l, err := lyricsOf(ctx, "aaaaaaaaaaa", "Song (Official Video)")
	if err != nil || !l.Synced || l.Source != "The Archive" || l.SourceURL != "https://archive.example/song" ||
		l.Lines[0].TimeMs != 1000 || l.Lines[0].Text != "Song by Artist on Album, 200000" || len(l.Lines[1].Words) != 1 {
		t.Fatalf("lyrics = %+v, %v", l, err)
	}
	if l, err := lyricsOf(ctx, "bbbbbbbbbbb", "Plain"); err != nil || l.Synced || len(l.Lines) != 3 || l.Source != "The Archive" {
		t.Errorf("plain text: %+v, %v", l, err)
	}
	if l, err := lyricsOf(ctx, "ccccccccccc", "LRC"); err != nil || !l.Synced || !l.WordTimed() || l.Lines[1].Text != "Two words" {
		t.Errorf("LRC: %+v, %v", l, err)
	}
	if _, err := lyricsOf(ctx, "ddddddddddd", "None"); !errors.Is(err, lyrics.ErrNotFound) {
		t.Errorf("none: %v", err)
	}
	for i, title := range []string{"Throws", "Odd"} {
		if _, err := lyricsOf(ctx, "eeeeeeeeee"+string(rune('a'+i)), title); !errors.Is(err, lyrics.ErrUnavailable) {
			t.Errorf("%s: %v, not out of reach", title, err)
		}
	}
	short, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()
	if _, err := lyricsOf(short, "fffffffffff", "Slow"); !errors.Is(err, lyrics.ErrUnavailable) {
		t.Errorf("a source that never answers: %v", err)
	}
	// Asked back for the track it is asked for, it isn't asked again.
	if l, err := lyricsOf(ctx, "ggggggggggg", "Asks back"); err != nil || l.Lines[0].Text != "none: No lyrics found for this track." {
		t.Errorf("asked back: %+v, %v", l, err)
	}
	h.Commands()[0].Run()
	h.wait("the count", func() bool { return h.ui.said("asked 8") })
}

// TestLyricsSourceGoes takes a plugin's source of lyrics away when the
// plugin says so, and when it stops.
func TestLyricsSourceGoes(t *testing.T) {
	h := newTestHost(t)
	h.install("two", manifest("two"), map[string]string{"index.js": `
export default function activate(api) {
  const off = api.lyrics.addSource({ id: "one", name: "One", get: () => "words" });
  api.lyrics.addSource({ id: "two", name: "Two", get: () => "words" });
  api.commands.register({ id: "off", title: "Off", run: off });
}`})
	h.enable("two")
	catalog := h.a.Services().Catalog
	on := func(id string) bool { return catalog.PluginLyricsSourceName(settings.PluginLyricsKey("two", id)) != "" }
	// The sources come in before activate goes on to register its command.
	h.wait("the sources and the command", func() bool { return on("one") && on("two") && len(h.Commands()) == 1 })
	order := catalog.LyricsSourceOrder(h.a.Services().Preferences.Get().Lyrics)
	if n := len(order); n < 2 || order[n-2].Key != "two.one" || order[n-1].Key != "two.two" {
		t.Errorf("the sources aren't last, in the order they came: %+v", order)
	}
	h.Commands()[0].Run()
	h.wait("the first to go", func() bool { return !on("one") && on("two") })
	h.enable()
	h.wait("the second to go", func() bool { return !on("two") })
}

// TestLyricsSourceRefused fails a plugin that adds a source of lyrics
// MixMusic can't list, saying why.
func TestLyricsSourceRefused(t *testing.T) {
	h := newTestHost(t)
	for id, source := range map[string]string{
		"noname": `{ id: "a", name: " ", get: () => null }`,
		"long":   `{ id: "a", name: "` + strings.Repeat("n", 61) + `", get: () => null }`,
		"badid":  `{ id: "A b", name: "A", get: () => null }`,
		"noget":  `{ id: "a", name: "A" }`,
	} {
		h.install(id, manifest(id), map[string]string{"index.js": "export default (api) => { api.lyrics.addSource(" + source + ") }"})
	}
	h.enable("noname", "long", "badid", "noget")
	want := map[string]string{"noname": "name is empty", "long": "longer than 60", "badid": "lowercase letters", "noget": "get is not a function"}
	for id, says := range want {
		h.wait(id+" to fail", func() bool { return h.Failure(id) != "" })
		if f := h.Failure(id); !strings.Contains(f, says) {
			t.Errorf("%s failed with %q, not saying %q", id, f, says)
		}
	}
	if order := h.a.Services().Catalog.LyricsSourceOrder(settings.Lyrics{}); len(order) != len(settings.LyricsSourceKeys) {
		t.Errorf("a source refused was added: %+v", order)
	}
}

// TestLyricsSourceFetches runs the example of docs/plugins.md: a source
// that asks a catalogue on the web, by the title and artist it's asked
// for, and answers with the LRC it gets.
func TestLyricsSourceFetches(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("title") != "Song & Dance" || r.URL.Query().Get("artist") != "Artist" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		fmt.Fprint(w, "[00:01.00]From the web\n[00:04.00]Again")
	}))
	defer srv.Close()
	h := newTestHost(t)
	onlyPluginSources(t, h)
	h.install("web", manifest("web"), map[string]string{"index.js": fmt.Sprintf(`
export default function activate(api) {
  api.lyrics.addSource({
    id: "archive",
    name: "Archive",
    credit: "The Lyrics Archive",
    async get(track, query) {
      const find = `+"`title=${encodeURIComponent(query.title)}&artist=${encodeURIComponent(query.artist)}`"+`;
      const res = await fetch(%q + "/find?" + find);
      if (res.status === 404) return null;
      if (!res.ok) throw new Error(`+"`the archive answered ${res.status}`"+`);
      return await res.text();
    },
  });
}`, srv.URL)})
	h.enable("web")
	catalog := h.a.Services().Catalog
	h.wait("the source", func() bool { return catalog.PluginLyricsSourceName("web.archive") != "" })
	l, err := catalog.Lyrics(context.Background(), songTitled("hhhhhhhhhhh", "Song & Dance (Official Video)"))
	if err != nil || !l.Synced || l.Source != "The Lyrics Archive" || l.Lines[0].Text != "From the web" {
		t.Fatalf("lyrics = %+v, %v", l, err)
	}
	if _, err := catalog.Lyrics(context.Background(), songTitled("iiiiiiiiiii", "Unknown")); !errors.Is(err, lyrics.ErrNotFound) {
		t.Errorf("a song the catalogue doesn't have: %v", err)
	}
}

// TestLyricsSourceStopsWaiting stops waiting for a plugin's source of
// lyrics once its plugin stops, rather than for the rest of its 3 seconds.
func TestLyricsSourceStopsWaiting(t *testing.T) {
	h := newTestHost(t)
	onlyPluginSources(t, h)
	h.install("slow", manifest("slow"), map[string]string{"index.js": `
export default (api) => api.lyrics.addSource({ id: "s", name: "Slow", get() { api.ui.toast("asked"); return new Promise(() => {}) } });`})
	h.enable("slow")
	catalog := h.a.Services().Catalog
	h.wait("the source", func() bool { return catalog.PluginLyricsSourceName("slow.s") != "" })
	done := make(chan error, 1)
	go func() {
		_, err := catalog.Lyrics(context.Background(), songTitled("jjjjjjjjjjj", "Song"))
		done <- err
	}()
	h.wait("the source to be asked", func() bool { return h.ui.said("asked") })
	h.enable()
	select {
	case err := <-done:
		if !errors.Is(err, lyrics.ErrUnavailable) {
			t.Errorf("the lookup: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the lookup waits on a plugin that stopped")
	}
}
