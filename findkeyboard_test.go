package main

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestSearchStaysAsTyped has the search box of each list of tracks be the same
// box after each letter typed or taken back: made again, it let go of the
// system's keyboard for a moment, which closed on Android (#1817).
func TestSearchStaysAsTyped(t *testing.T) {
	liked := func(t *testing.T) *shell {
		s := newTestShell(t)
		for _, tr := range testTracks[:4] {
			if err := s.svc.Collection.SetLiked(context.Background(), tr, true); err != nil {
				t.Fatal(err)
			}
		}
		return s
	}
	const list, playlist = "yt:PLlong", "Search this playlist"
	for _, c := range []struct {
		name, path, key, label string
		of                     func(t *testing.T) *shell
	}{
		{"playlist", playlistPath(list), "playlist:" + list, playlist, func(t *testing.T) *shell {
			s := newTestShell(t)
			longPlaylist(s, list, "Late night drive", 80)
			return s
		}},
		{"liked songs", "/library/liked", "liked", "Search this list", liked},
		{"disliked songs", "/library/disliked", "disliked", "Search this list", func(t *testing.T) *shell {
			s := newTestShell(t)
			for _, tr := range testTracks[:4] {
				if err := s.svc.Collection.SetDisliked(context.Background(), tr, true); err != nil {
					t.Fatal(err)
				}
			}
			return s
		}},
		{"downloads", "/library/downloads", "downloads", "Search this list", func(t *testing.T) *shell {
			s, _ := newKeptShell(t, keptTracks...)
			return s
		}},
		{"music on this device", "/library/computer", "computer", "Search this list", func(t *testing.T) *shell {
			s, _ := computerShell(t, settings.LayoutTiles, "mix")
			return s
		}},
		{"the offline cache", "/library/downloads", "downloads-cached", "Search this list", func(t *testing.T) *shell {
			s := newTestShell(t)
			for _, id := range []string{"yt:lanternsaaa", "yt:lanternsbbb"} {
				cacheTrack(t, s, testTrack(id, "Paper Lanterns", "Ola Brine", "Harbour Lights", media.SourceYouTube))
			}
			return s
		}},
		{"downloaded episodes", "/library/podcasts", "downloaded-episodes", "Search this list", func(t *testing.T) *shell {
			s, _ := newKeptShell(t, keptEpisodes...)
			return s
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := c.of(t)
			asDevice(t, "android", 390, 844)
			tt := testerOf(t, s, 390, 844)
			show(s, tt, c.path)
			until(t, s, tt, "the list", func() bool { return s.fields[c.key+"-search"].Valid() })
			settle(tt)
			field, _ := tt.AccessByRole(ui.RoleTextField, c.label)
			sort, ok := tt.AccessByRole(ui.RolePopUpButton, locales.TrackToolsSortBy())
			if !ok || sort.Bounds.X < field.Bounds.X+field.Bounds.W || sort.Bounds.X+sort.Bounds.W > 390 || sort.Bounds.Y > field.Bounds.Y+field.Bounds.H {
				t.Errorf("the sort shows at %v (%v), not beside the box at %v", sort.Bounds, ok, field.Bounds)
			}
			click(t, s, tt, c.label)
			box := s.fields[c.key+"-search"]
			if !box.Valid() || !tt.Focused(c.label) {
				t.Fatalf("the box doesn't have the focus: %q", tt.Texts())
			}
			step := func(what string) {
				t.Helper()
				drain(s)
				tt.Advance(time.Second)
				if !box.Valid() || s.fields[c.key+"-search"] != box {
					t.Fatalf("%s, the box was made again", what)
				}
				if active, _ := tt.TextInputActive(); !active || !tt.Focused(c.label) {
					t.Errorf("%s, the box lost the focus", what)
				}
			}
			tool := s.tools[c.key]
			for _, letter := range []string{"e", "a"} {
				tt.Type(letter)
				step("typed " + letter)
			}
			if tool.query != "ea" || tool.listed.query != "ea" {
				t.Errorf("the list shows a search of %q", tool.listed.query)
			}
			shown := locales.TrackToolsShown(len(tool.view.tracks), len(tool.of))
			if r, ok := tt.Find(shown); !ok || r.X < 0 || r.X+r.W > 390 {
				t.Errorf("%q shows at %v (%v), past the phone's sides", shown, r, ok)
			}
			tt.Key(0, ui.KeyBackspace)
			step("a letter taken back")
			tt.Key(0, ui.KeyBackspace)
			step("cleared")
			if len(tool.view.tracks) != len(tool.of) {
				t.Errorf("cleared, the list shows %d of %d", len(tool.view.tracks), len(tool.of))
			}
		})
	}
}
