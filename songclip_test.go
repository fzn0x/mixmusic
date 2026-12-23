package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/plugins"
)

// noClipPlugin gives no song a clip; clipPlugin gives every song the clip
// of its folder; failingPlugin fails to give any.
const (
	noClipPlugin  = `export default (api) => { api.clips.addSource({ id: "none", clip: () => null }) }`
	clipPlugin    = `export default (api) => { api.clips.addSource({ id: "loops", clip: async (track) => ({ file: "clips/loop.mp4" }) }) }`
	failingPlugin = `export default (api) => { api.clips.addSource({ id: "broken", clip: () => { throw new Error("its service moved") } }) }`
	// albumPlugin gives albums' clips only.
	albumsPlugin = `export default (api) => { api.clips.addSource({ id: "albums", album: () => null }) }`
)

// installPlugin writes a plugin of the shell's app, named after its id,
// whose module is index.js, with files beside it.
func installPlugin(t *testing.T, s *shell, id, index string, files map[string]string) {
	t.Helper()
	dir := filepath.Join(s.svc.System.Info().DataDir, "addons", "plugins", id)
	all := map[string]string{"index.js": index,
		"plugin.json": `{"id": "` + id + `", "name": "` + strings.ToUpper(id[:1]) + id[1:] + `", "version": "1.0.0", "author": "A", "main": "index.js", "api": 2}`}
	for name, data := range files {
		all[name] = data
	}
	for name, data := range all {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s.svc.Addons.Reload()
	s.refresh()
}

// runPlugins runs the plugins of ids in the shell, as the main window
// does: the first call starts the host.
func runPlugins(t *testing.T, s *shell, ids ...string) {
	t.Helper()
	st := s.svc.Preferences.Get()
	st.EnabledPlugins = ids
	if _, err := s.svc.Preferences.Set(st); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	if s.plugins == nil {
		s.plugins = plugins.New(s.a, s.p)
		s.plugins.SetUI(pluginUI{s})
		t.Cleanup(s.plugins.Close)
	}
	s.syncPlugins()
}

// songClipShell is a test shell playing a song on the now playing page
// with moving covers on, whose web view is a nil one, which places
// nowhere, and its page fake; no plugin runs yet.
func songClipShell(t *testing.T) (*shell, *ui.Tester, *fakePage) {
	t.Helper()
	s := newTestShell(t)
	installPlugin(t, s, "nothing", noClipPlugin, nil)
	installPlugin(t, s, "loops", clipPlugin, map[string]string{"clips/loop.mp4": "the loop's bytes"})
	installPlugin(t, s, "broken", failingPlugin, nil)
	page := newFakePage()
	s.video.view = (*mygo.WebView)(nil)
	s.video.families = []string{"vp9", "avc1"}
	s.video.link = newVideoLink(page.call, func() time.Duration { return 0 }, func(st videoStatus) {
		s.update(func() { s.videoTold(st) })
	})
	t.Cleanup(s.video.link.close)
	tt := movingShell(t, s, testTracks[0], true)
	return s, tt, page
}

// TestNowPlayingSongClip loops the clip a plugin gives of the song that
// plays in the sleeve's square, as an album's clip loops, once the plugin
// runs: a plugin that starts after another gave none has the sleeve look
// again.
func TestNowPlayingSongClip(t *testing.T) {
	s, tt, page := songClipShell(t)
	tt.Advance(time.Second)
	for key := range s.loads {
		if strings.HasPrefix(key, "clip:") {
			t.Errorf("looks for a clip with no plugin that gives them: %s", key)
		}
	}
	runPlugins(t, s, "nothing")
	until(t, s, tt, "no clip found", func() bool {
		l, ok := s.loads[clipKey(testTracks[0].ID)].(*loaded[app.VideoSource])
		return ok && l.done && l.err != nil
	})
	runPlugins(t, s, "nothing", "loops")
	js := framesUntil(t, s, tt, page, "mv.load(")
	if !strings.Contains(js, `"loop":true`) || !strings.Contains(js, "moving-cover/") {
		t.Errorf("loads %s", js)
	}
	framesUntil(t, s, tt, page, "playing: true, active: true")
	tt.Frame()
	r, ok := tt.Find("Song clip: " + testTracks[0].Title)
	if !ok {
		t.Fatalf("no clip: %q", tt.Texts())
	}
	if r.W != r.H || r.W < 260 {
		t.Errorf("the clip is %v × %v", r.W, r.H)
	}
	if u := s.svc.System.MovingCoverUsage(); u.Clips != 1 || u.Bytes != int64(len("the loop's bytes")) {
		t.Errorf("the store holds %+v", u)
	}

	// Songs' clips turned off, the cover shows.
	set := s.svc.Preferences.Get()
	set.SongClips = false
	if _, err := s.svc.Preferences.Set(set); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	framesUntil(t, s, tt, page, "active: false")
	if _, ok := tt.Find("Song clip: " + testTracks[0].Title); ok {
		t.Error("the clip shows with songs' clips off")
	}
}

// TestSongClipsRow lets songs' clips show from Settings › Playback ›
// Moving covers, under Show moving covers, while a plugin gives them,
// naming it and what it gets, greyed while moving covers don't show; a
// plugin that failed three times in a row is told of.
func TestSongClipsRow(t *testing.T) {
	s, tt, _ := songClipShell(t)
	tt.Resize(1280, 5000)
	show(s, tt, "/settings/playback")
	if tt.HasText("Show songs' and albums' clips") {
		t.Error("the row shows with no plugin that gives clips")
	}
	runPlugins(t, s, "loops", "nothing")
	until(t, s, tt, "the row", func() bool { return tt.HasText("Show songs' and albums' clips") })
	// Each plugin starts on its own, in no order: the row shows with the
	// first one's source, and names both once the other's came.
	until(t, s, tt, "the other plugin's source", func() bool { return len(s.plugins.ClipSources()) == 2 })
	tt.Frame()
	moving, _ := tt.Find("Show moving covers")
	row, _ := tt.Find("Show songs' and albums' clips")
	if row.Y <= moving.Y {
		t.Errorf("the row is at %v, Show moving covers at %v", row, moving)
	}
	if !tt.HasText("Plugins that give them: Loops, Nothing.") {
		t.Errorf("the row doesn't name the plugins: %q", tt.Texts())
	}
	// Settings › Playback grows with each setting it gains: the switch is
	// scrolled to, not looked for in a window tall enough.
	reveal(tt, "Show songs' and albums' clips")
	sw, ok := tt.AccessByRole(ui.RoleSwitch, "Show songs' and albums' clips")
	if !ok || !sw.Checked || sw.Disabled {
		t.Fatalf("the switch is %+v", sw)
	}
	tt.ClickAt(pt(sw.Bounds.X+sw.Bounds.W/2, sw.Bounds.Y+sw.Bounds.H/2))
	until(t, s, tt, "songs' clips off", func() bool { return !s.svc.Preferences.Get().SongClips })

	set := s.svc.Preferences.Get()
	set.MovingCovers = false
	if _, err := s.svc.Preferences.Set(set); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	tt.Frame()
	if sw, _ := tt.AccessByRole(ui.RoleSwitch, "Show songs' and albums' clips"); !sw.Disabled {
		t.Errorf("with moving covers off, the switch is %+v", sw)
	}

	// A plugin that fails is told of, once it failed three times.
	runPlugins(t, s, "broken")
	until(t, s, tt, "the broken plugin's row", func() bool { return tt.HasText("Plugins that give them: Broken.") })
	sources := s.plugins.ClipSources()
	for range 3 {
		sources[0].SongClip(t.Context(), testTracks[2])
	}
	until(t, s, tt, "the failure", func() bool {
		return tt.HasText("Broken can't give clips now: Error: its service moved. MixMusic asks it again once the plugin or MixMusic starts again.")
	})
}

// TestAlbumClipsRow shows the switch of plugins' clips for a plugin that
// gives albums' clips alone, naming it, and finds the sleeve's clip again
// once it starts.
func TestAlbumClipsRow(t *testing.T) {
	s, tt, _ := songClipShell(t)
	installPlugin(t, s, "albums", albumsPlugin, nil)
	tt.Resize(1280, 5000)
	show(s, tt, "/settings/playback")
	if tt.HasText("Show songs' and albums' clips") {
		t.Error("the row shows with no plugin that gives clips")
	}
	runPlugins(t, s, "albums")
	until(t, s, tt, "the row", func() bool { return tt.HasText("Show songs' and albums' clips") })
	if !tt.HasText("Plugins that give them: Albums.") {
		t.Errorf("the row doesn't name the plugin: %q", tt.Texts())
	}
	if !s.svc.Player.HasClips() || s.svc.Player.ClipSources() != "album:albums@1.0.0/albums" {
		t.Errorf("clips %v of %q", s.svc.Player.HasClips(), s.svc.Player.ClipSources())
	}
}
