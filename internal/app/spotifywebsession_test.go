package app

import (
	"context"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/locales"
)

// TestWebSessionTellsOnce signs in to Spotify with a web session and
// plays Spotify tracks: where they would play in MixMusic, the player
// tells once a run that they play from YouTube Music, and how to play them
// from Spotify, at the sign-in or, without a player then, as the first
// plays. Where YouTube Music is the choice, or this system can't play
// Spotify itself, there's nothing to tell (#1513).
func TestWebSessionTellsOnce(t *testing.T) {
	cases := []struct {
		name      string
		playsHere bool
		mode      settings.SpotifyPlayback
		early     bool // the player is there at the sign-in
		told      int
	}{
		{"at the sign-in", true, settings.SpotifyPlaybackHere, true, 1},
		{"as a track plays", true, settings.SpotifyPlaybackHere, false, 1},
		{"YouTube Music chosen", true, settings.SpotifyPlaybackMatch, true, 0},
		{"no Spotify in MixMusic here", false, settings.SpotifyPlaybackHere, true, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			was := spotifyPlaysHere
			spotifyPlaysHere = tc.playsHere
			t.Cleanup(func() { spotifyPlaysHere = was })
			a, accts := spdcTestApp(t)
			if err := a.settings.Update(func(s *settings.Settings) error {
				s.SpotifyPlayback = tc.mode
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			var err error
			if a.queue, err = store.Open(filepath.Join(a.opts.DataDir, "queue.json"), player.Saved{}); err != nil {
				t.Fatal(err)
			}
			stream := &quietStream{}
			p := player.New(offlineServices{playerServices{a}}, stream, connectDevice{a}, player.Saved{})
			stream.p.Store(p)
			t.Cleanup(p.Close)
			var mu sync.Mutex
			var heard []string
			t.Cleanup(p.Notices(func(n player.Notice) {
				mu.Lock()
				heard = append(heard, n.Message)
				mu.Unlock()
			}))
			if tc.early {
				a.goPlayer.Store(p)
			}
			ctx := context.Background()
			if _, err := accts.SpotifyPasteSPDC(ctx, "sp_dc=valid-spdc-token"); err != nil {
				t.Fatal(err)
			}
			a.goPlayer.Store(p)
			// An episode's stream fails at once, with no request.
			episode := media.Track{ID: "sp:ep1", Source: media.SourceSpotify,
				Episode: &media.Episode{Show: media.Ref{ID: "sp:sh1", Name: "Show"}}}
			for range 3 {
				if _, err := (&Player{a: a}).Prepare(ctx, episode); err != errSpotifyEpisode {
					t.Fatalf("Prepare = %v, want errSpotifyEpisode, from YouTube Music", err)
				}
			}
			p.Await()
			mu.Lock()
			got := slices.Clone(heard)
			mu.Unlock()
			want := slices.Repeat([]string{locales.PlaybackSpotifyWebSessionHint()}, tc.told)
			if !slices.Equal(got, want) {
				t.Errorf("told %q, want %q", got, want)
			}
		})
	}
}
