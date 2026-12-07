package main

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
)

// TestEpisodesForLaterLibrary shows, signed in to YouTube Music, the
// episodes saved for later in Library › Podcasts, and the card of YouTube
// Music's own New episodes; an episode's menu saves it for later, or
// takes it out of those saved.
func TestEpisodesForLaterLibrary(t *testing.T) {
	s := newEpisodesShell(t)
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{YouTube: app.YouTubeAccount{SignedIn: true}}}
	s.loads["youtube:podcasts"] = &loaded[[]media.Podcast]{done: true, value: []media.Podcast{}}
	s.loads[laterKey] = &loaded[[]media.Track]{done: true, value: []media.Track{testShow.Episodes[2]}}
	tt := testerOf(t, s, 1280, 1600)
	show(s, tt, "/library/podcasts")
	if !tt.HasText("episodes for later") || !showsText(tt.Texts(), "Light at night") {
		t.Fatalf("no episodes for later: %q", tt.Texts())
	}
	if err := tt.Click("New episodes"); err != nil {
		t.Fatalf("no card of YouTube Music's New episodes: %v", err)
	}
	s.drain()
	if got := s.router.Path(); got != playlistPath("yt:RDPN") {
		t.Errorf("the card opens %q", got)
	}
	show(s, tt, "/library/podcasts")
	if err := tt.RightClick("Light at night"); err != nil {
		t.Fatal(err)
	}
	if menu := tt.Menu(); !slices.Contains(menu, "Remove from saved") || slices.Contains(menu, "Save for later") {
		t.Errorf("a saved episode's menu: %q", menu)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if err := tt.RightClick("Sleep and the brain"); err != nil {
		t.Fatal(err)
	}
	if menu := tt.Menu(); !slices.Contains(menu, "Save for later") {
		t.Errorf("an episode's menu: %q", menu)
	}
}
