package main

import (
	"context"
	"slices"
	"sync"
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// TestLyricsSourcesOfPlugins lists a plugin's source of lyrics after
// MixMusic's own, named with its plugin, with what it gets; moved, it
// keeps its place while its plugin is off, as the others move.
func TestLyricsSourcesOfPlugins(t *testing.T) {
	s, tt := lyricsSourcesShell(t)
	// The window follows the app as the plugin's source comes and goes, and not
	// as a row drags: the apps of other tests tell it of their changes too, and
	// one told between the press and the drag made the rows again, which ended it.
	// Such an app may have read who to tell while this one still followed, and
	// tell it only later.
	followed := func(change func()) {
		var mu sync.Mutex
		follows := true
		stop := s.a.Watch(func() {
			mu.Lock()
			defer mu.Unlock()
			if follows {
				s.update(s.refresh)
			}
		})
		change()
		stop()
		mu.Lock()
		follows = false
		mu.Unlock()
	}
	add := func() (remove func()) {
		var gone func()
		followed(func() {
			gone = s.a.AddLyricsSource(app.PluginLyricsSource{Plugin: "more-lyrics", PluginName: "More Lyrics", ID: "archive", Name: "Archive",
				Get: func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error) {
					return lyrics.Lyrics{}, lyrics.ErrNotFound
				}})
		})
		return func() { followed(gone) }
	}
	remove := add()
	t.Cleanup(func() { remove() })
	drain(s)
	tt.Frame()
	tt.Frame()
	row := "Archive (More Lyrics), on"
	if !reveal(tt, row) || !tt.HasText(locales.LyricsSourcePluginSent()) {
		t.Fatalf("no row of the plugin's source: %q", tt.Texts())
	}
	labels := []string{row, "Better Lyrics, on", "LRCLIB, on", "YouTube video & comments, on"}
	rows := func() []string { return byTop(tt, labels, func(l string) string { return l }) }
	if got := rows(); got[len(got)-1] != row {
		t.Errorf("the plugin's source isn't last: %q", got)
	}
	if info, ok := tt.AccessNamed("reset to default"); !ok || !info.Disabled {
		t.Errorf("reset to default, of the sources as they come with a plugin's: %+v, %v", info, ok)
	}
	dragSourceRow(t, s, tt, row, "Better Lyrics, on")
	kept := func() []string {
		var keys []string
		for _, src := range s.svc.Preferences.Get().LyricsSources {
			keys = append(keys, src.Key)
		}
		return keys
	}
	if got := kept(); len(got) == 0 || got[0] != "more-lyrics.archive" {
		t.Fatalf("settings.json keeps %q", got)
	}

	// Its plugin off, the row goes, and its place stays as another moves.
	remove()
	answered(t, s, tt)
	if _, ok := tt.Find(row); ok {
		t.Error("the row stays with its plugin off")
	}
	dragSourceRow(t, s, tt, "LRCLIB, on", "Better Lyrics, on")
	if got := kept(); len(got) < 2 || got[0] != "more-lyrics.archive" || got[1] != settings.LyricsLRCLIB {
		t.Errorf("its plugin off, settings.json keeps %q", got)
	}
	remove = add()
	tt.Frame()
	if got := rows(); len(got) == 0 || got[0] != row {
		t.Errorf("back, the plugin's source isn't where it was: %q", got)
	}
}

// TestLyricsChoiceOfPlugin names a plugin's source in the menu of the
// lyrics sources as the app does.
func TestLyricsChoiceOfPlugin(t *testing.T) {
	f := app.LyricsChoice{Pick: app.LyricsPick{Source: "more-lyrics.archive"}, Name: "Archive (More Lyrics)"}
	if got := lyricsChoiceName(f); got != "Archive (More Lyrics)" {
		t.Errorf("named %q", got)
	}
	if got := lyricsChoiceName(app.LyricsChoice{Pick: app.LyricsPick{Source: settings.LyricsLRCLIB}}); got != "LRCLIB" {
		t.Errorf("LRCLIB named %q", got)
	}
	if items := lyricsSourceItems(app.LyricsChoices{Sources: []app.LyricsChoice{f}}); !slices.ContainsFunc(items, func(it lyricsSourceItem) bool {
		return it.label == "Archive (More Lyrics)"
	}) {
		t.Errorf("the menu offers %+v", items)
	}
}
