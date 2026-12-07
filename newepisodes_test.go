package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
)

// newEpisodesShell is a test shell following testShow, whose checks found
// its newest episode new, and whose data holds where the user left the
// others: ep2 partway, ep3 played.
func newEpisodesShell(t *testing.T) *shell {
	t.Helper()
	s := newTestShellOf(t, func(o *app.Options) {
		now := time.Now()
		ep1, ep2, ep3 := testShow.Episodes[0], testShow.Episodes[1], testShow.Episodes[2]
		positions := map[string]library.Position{
			ep2.ID: {Track: ep2, PositionMs: 22 * 60000, DurationMs: ep2.DurationMs, Updated: now},
			ep3.ID: {Track: ep3, DurationMs: ep3.DurationMs, Played: true, Updated: now},
		}
		news := map[string]any{
			"shows": map[string]any{testShow.ID: map[string]any{"show": media.Ref{ID: testShow.ID, Name: testShow.Title},
				"seen": []string{ep1.ID, ep2.ID, ep3.ID}, "first": now.Add(-48 * time.Hour), "checked": now}},
			"new": []any{map[string]any{"track": ep1, "found": now}},
		}
		for name, v := range map[string]any{"positions.json": positions, "newepisodes.json": news} {
			data, _ := json.Marshal(v)
			if err := os.WriteFile(filepath.Join(o.DataDir, name), data, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		o.ReadShow = func(context.Context, string) (media.Podcast, error) { return testShow, nil }
	})
	if err := s.svc.Collection.SetPodcastFollowed(context.Background(), testShow, true); err != nil {
		t.Fatal(err)
	}
	return s
}

// TestNewEpisodesLibrary lists the new episodes not played in Library ›
// Podcasts, and the show's tile tells how many; one played leaves both
// (#647).
func TestNewEpisodesLibrary(t *testing.T) {
	s := newEpisodesShell(t)
	tt := testerOf(t, s, 1280, 1400)
	show(s, tt, "/library/podcasts")
	if !tt.HasText("new episodes") || !showsText(tt.Texts(), "Sleep and the brain") {
		t.Fatalf("no new episodes: %q", tt.Texts())
	}
	if !showsText(tt.Texts(), "1 new episode") {
		t.Errorf("the show's tile doesn't tell its new episode: %q", tt.Texts())
	}
	news, _ := tt.Find("new episodes")
	keep, _ := tt.Find("keep listening")
	if news.Y > keep.Y {
		t.Errorf("New episodes come after Keep listening: %v, %v", news, keep)
	}
	s.svc.Collection.SetPlayed(testShow.Episodes[0], true)
	tt.Frame()
	if tt.HasText("new episodes") {
		t.Errorf("played, the episode is still new: %q", tt.Texts())
	}
	if showsText(tt.Texts(), "1 new episode") {
		t.Error("played, the show's tile still tells of it")
	}
}

// TestKeepListeningRemove takes an episode out of Keep listening, with
// the button on its row, keeping where it was left, and Undo brings it
// back (#647).
func TestKeepListeningRemove(t *testing.T) {
	s := newEpisodesShell(t)
	tt := testerOf(t, s, 1280, 1400)
	show(s, tt, "/library/podcasts")
	if !tt.HasText("keep listening") {
		t.Fatalf("no Keep listening: %q", tt.Texts())
	}
	click(t, s, tt, "Remove Why we dream from Keep listening")
	if tt.HasText("keep listening") {
		t.Errorf("the episode stays in Keep listening: %q", tt.Texts())
	}
	if pos, ok := s.svc.Collection.Position(testShow.Episodes[1].ID); !ok || pos.PositionMs != 22*60000 {
		t.Errorf("taken out, where it was left: %+v, %v", pos, ok)
	}
	if !tt.HasText("Removed Why we dream from Keep listening") {
		t.Fatalf("no toast: %q", tt.Texts())
	}
	click(t, s, tt, "undo")
	if !tt.HasText("keep listening") {
		t.Errorf("Undo doesn't bring it back: %q", tt.Texts())
	}
}

// TestDesktopNewEpisodesSwitch turns the notifications of new episodes
// off in Settings › Desktop, beside Notifications.
func TestDesktopNewEpisodesSwitch(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 3200)
	show(s, tt, "/settings/desktop")
	n, ok := tt.Find("Notifications")
	e, ok2 := tt.Find("Tell of each show you follow that has a new episode.")
	if !ok || !ok2 || e.Y < n.Y {
		t.Fatalf("New episodes isn't below Notifications: %q", tt.Texts())
	}
	if !s.set.NewEpisodeNotices {
		t.Fatal("New episodes is off at first")
	}
	focusOnRole(t, tt, ui.RoleSwitch, "New episodes")
	tt.Key(0, ui.KeySpace)
	s.drain()
	tt.Frame()
	if s.svc.Preferences.Get().NewEpisodeNotices {
		t.Error("the switch doesn't turn New episodes off")
	}
}
