package plugins

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
)

// readerPlugin reads the playlists of its tests, with the source as this:
// one, with what it was asked, none, a throw, answers that are no
// playlist, and no answer at all.
const readerPlugin = `
export default function activate(api) {
  try {
    api.playlists.addSource({ id: "bad", read: 3 });
  } catch (e) {
    api.ui.toast(String(e));
  }
  api.playlists.addSource({
    id: "spotify",
    by: "read by reader",
    read(playlist) {
      switch (playlist.id) {
        case "sp:0friendsPlaylist000001":
          return new Promise((resolve) => setTimeout(() => resolve({
            title: playlist.title + ", " + this.by,
            total: 4.4,
            tracks: [
              { title: "Low Tide", artists: ["Tam Reed"], durationMs: 198000.4, spotifyId: "0harbourLights00000001" },
              { title: [playlist.url, playlist.owner, playlist.trackCount].join(" "), spotifyId: "0lanternLights00000001" },
            ],
          }), 10));
        case "sp:none": return null;
        case "sp:throws": throw new Error("its page changed");
        case "sp:number": return 42;
        case "sp:array": return [{ title: "Low Tide" }];
        case "sp:never": return new Promise(() => {});
      }
    },
  });
}`

func readerHost(t *testing.T) (*testHost, *app.Imports) {
	t.Helper()
	h := newTestHost(t)
	h.install("reader", manifest("reader"), map[string]string{"index.js": readerPlugin})
	h.enable("reader")
	imports := h.a.Services().Collection.Imports()
	h.wait("the source", func() bool { return len(imports.PlaylistPlugins()) == 1 })
	if !h.ui.said("the source's read is not a function") {
		t.Error("a source of no read function is added")
	}
	return h, imports
}

// spotifyList is the query of a playlist of Spotify of the ID native.
func spotifyList(native string) app.PlaylistQuery {
	return app.PlaylistQueryOf(media.Playlist{ID: "sp:" + native, Source: media.SourceSpotify})
}

// TestPlaylistSource asks a plugin's source to read a playlist someone
// else made: it gets the playlist, with its link, and what it reads comes
// in as an import, of its songs, its name and its total; what it answers
// otherwise fails, named after its plugin.
func TestPlaylistSource(t *testing.T) {
	_, imports := readerHost(t)
	if got := imports.PlaylistPlugins(); !slices.Equal(got, []string{"READER"}) {
		t.Errorf("the plugins are %q", got)
	}
	ctx := context.Background()
	q := app.PlaylistQueryOf(media.Playlist{ID: "sp:0friendsPlaylist000001", Source: media.SourceSpotify, Title: "Sea Songs",
		Owner: "Ola", TrackCount: 5})
	read, err := imports.CopyPlaylist(ctx, q)
	if want := (app.PlaylistCopy{Title: "Sea Songs, read by reader", Plugin: "READER", Read: 2, Total: 4}); err != nil || read != want {
		t.Fatalf("copied %+v, %v, want %+v", read, err, want)
	}
	lists := imports.Lists()
	if len(lists) != 1 || lists[0].Name != "Sea Songs, read by reader" || len(lists[0].Rows) != 2 {
		t.Fatalf("the import is %+v", lists)
	}
	low, asked := lists[0].Rows[0].Entry, lists[0].Rows[1].Entry
	if low.SpotifyID != "0harbourLights00000001" || low.Duration != 198*time.Second || !slices.Equal(low.Artists, []string{"Tam Reed"}) {
		t.Errorf("the first song is %+v", low)
	}
	if asked.Title != "https://open.spotify.com/playlist/0friendsPlaylist000001 Ola 5" {
		t.Errorf("the source was asked of %q", asked.Title)
	}
	imports.Cancel()

	for native, want := range map[string]string{
		"none":   "no plugin could read it",
		"throws": "READER couldn't read it: Error: its page changed",
		"number": "READER couldn't read it: its answer is 42, not a playlist",
		"array":  "READER couldn't read it: its answer isn't a playlist MixMusic takes",
	} {
		if _, err := imports.CopyPlaylist(ctx, spotifyList(native)); err == nil || !strings.Contains(app.ErrorWords(err), want) {
			t.Errorf("%s: %v, not %q", native, err, want)
		}
	}
	short, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	if _, err := imports.CopyPlaylist(short, spotifyList("never")); err != context.DeadlineExceeded {
		t.Errorf("a source that never answers, given up: %v", err)
	}
	if st := imports.Status(); st.Step != app.ImportNone {
		t.Errorf("a copy that failed left the import at %q", st.Step)
	}
}

// TestPlaylistSourceGoes takes a plugin's source of playlists away when
// the plugin says so, and when it stops, and has the windows hear of it;
// a read under way ends as its plugin stops.
func TestPlaylistSourceGoes(t *testing.T) {
	h := newTestHost(t)
	h.install("two", manifest("two"), map[string]string{"index.js": `
export default function activate(api) {
  const off = api.playlists.addSource({ id: "one", read: () => null });
  api.playlists.addSource({ id: "two", read() { api.ui.toast("asked"); return new Promise(() => {}) } });
  api.commands.register({ id: "off", title: "Off", run: off });
  api.ui.toast("ready");
}`})
	h.enable("two")
	imports := h.a.Services().Collection.Imports()
	// The plugin shows once its first source is in, before activate has
	// gone on to register its command. Its toast comes after every
	// addition told the window, so the changes counted below are all of
	// them.
	h.wait("the plugin ready", func() bool { return len(imports.PlaylistPlugins()) == 1 && h.ui.said("ready") })
	h.ui.mu.Lock()
	changes := h.ui.changes
	h.ui.mu.Unlock()
	h.Commands()[0].Run()
	h.wait("the window to hear of the first going", func() bool {
		h.ui.mu.Lock()
		defer h.ui.mu.Unlock()
		return h.ui.changes > changes
	})
	done := make(chan error, 1)
	go func() {
		_, err := imports.CopyPlaylist(context.Background(), spotifyList("0friendsPlaylist000001"))
		done <- err
	}()
	h.wait("the second to be asked", func() bool { return h.ui.said("asked") })
	h.enable()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(app.ErrorWords(err), "the plugin stopped") {
			t.Errorf("the read of a plugin that stopped: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the copy waits on a plugin that stopped")
	}
	h.wait("the second to go", func() bool { return len(imports.PlaylistPlugins()) == 0 })
}

// TestPlaylistSourceFetches runs the example of docs/plugins.md: a source
// that reads a Spotify playlist from a service of the web, page by page,
// and answers with its songs, their Spotify IDs among them, its name and
// its total.
func TestPlaylistSourceFetches(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/playlists/0friendsPlaylist000001" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		page := map[string]any{"name": "Sea Songs", "total": 3, "next": true, "tracks": []map[string]any{
			{"name": "Low Tide", "artists": []string{"Tam Reed"}, "duration_ms": 198000, "id": "0harbourLights00000001"},
		}}
		if r.URL.Query().Get("page") == "1" {
			page["next"], page["tracks"] = false, []map[string]any{
				{"name": "Lantern", "artists": []string{"Ola Brine", "Tam Reed"}, "duration_ms": 201000, "id": "0lanternLights00000001"},
			}
		}
		json.NewEncoder(w).Encode(page)
	}))
	defer srv.Close()
	h := newTestHost(t)
	h.install("shared", manifest("shared"), map[string]string{"index.js": fmt.Sprintf(`
export default function activate(api) {
  api.playlists.addSource({
    id: "shared",
    async read(playlist) {
      if (playlist.source !== "spotify") return null;
      const id = playlist.id.slice("sp:".length);
      const tracks = [];
      for (let page = 0; ; page++) {
        const res = await fetch(%q + `+"`/v1/playlists/${id}?page=${page}`"+`);
        if (res.status === 404) return null; // the service can't read it
        if (!res.ok) throw new Error(`+"`lists.example answered HTTP ${res.status}`"+`);
        const body = await res.json();
        for (const t of body.tracks) {
          tracks.push({ title: t.name, artists: t.artists, durationMs: t.duration_ms, spotifyId: t.id });
        }
        if (!body.next) return { title: body.name, tracks, total: body.total };
      }
    },
  });
}`, srv.URL)})
	h.enable("shared")
	imports := h.a.Services().Collection.Imports()
	h.wait("the source", func() bool { return len(imports.PlaylistPlugins()) == 1 })
	read, err := imports.CopyPlaylist(context.Background(), spotifyList("0friendsPlaylist000001"))
	if want := (app.PlaylistCopy{Title: "Sea Songs", Plugin: "SHARED", Read: 2, Total: 3}); err != nil || read != want {
		t.Fatalf("copied %+v, %v, want %+v", read, err, want)
	}
	if st := imports.Status(); st.Read != 2 || st.Of != 3 {
		t.Errorf("the import says %d of %d", st.Read, st.Of)
	}
	rows := imports.Lists()[0].Rows
	if e := rows[1].Entry; e.Title != "Lantern" || e.SpotifyID != "0lanternLights00000001" || len(e.Artists) != 2 {
		t.Errorf("the second song is %+v", e)
	}
	imports.Cancel()
	if _, err := imports.CopyPlaylist(context.Background(), spotifyList("0otherPlaylist00000001")); err == nil ||
		app.ErrorWords(err) != "no plugin could read it" {
		t.Errorf("a playlist the service can't read: %v", err)
	}
}
