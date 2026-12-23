package app

import (
	"context"
	"errors"
	"os"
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

// webSessionApp is spdcTestApp with its Spotify tracks chosen to play as
// mode, on a system that plays Spotify itself as playsHere says, and a
// player whose notices it returns as they come.
func webSessionApp(t *testing.T, playsHere bool, mode settings.SpotifyPlayback) (*App, *Accounts, *player.Player, func() []string) {
	t.Helper()
	was := spotifyPlaysHere
	spotifyPlaysHere = playsHere
	t.Cleanup(func() { spotifyPlaysHere = was })
	a, accts := spdcTestApp(t)
	if err := a.settings.Update(func(s *settings.Settings) error {
		s.SpotifyPlayback = mode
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
	told := func() []string {
		p.Await()
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(heard)
	}
	return a, accts, p, told
}

// webSong is a Spotify song, whose stream a cancelled context ends before
// any request.
var webSong = media.Track{ID: "sp:s1", Source: media.SourceSpotify, Title: "Song", Artists: []media.Ref{{Name: "Artist"}}}

// playSongs prepares webSong n times, as the player does as it plays.
func playSongs(t *testing.T, a *App, n int) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for range n {
		if src, err := (&Player{a: a}).Prepare(ctx, webSong); err == nil || src.Mode == PlaybackSpotify {
			t.Fatalf("Prepare = %+v, %v; want the stream from YouTube Music, ended by the context", src, err)
		}
	}
}

// TestWebSessionTellsOnce signs in to Spotify with a web session and
// plays Spotify songs: where they would play in MixMusic, the player
// tells once a web session that they play from YouTube Music, and how to
// play them from Spotify, at the sign-in or, without a player then, as the
// first plays. Where YouTube Music is the choice, or this system can't
// play Spotify itself, there's nothing to tell (#1513).
func TestWebSessionTellsOnce(t *testing.T) {
	hint := locales.PlaybackSpotifyWebSessionHint()
	cases := []struct {
		name      string
		playsHere bool
		mode      settings.SpotifyPlayback
		early     bool // the player is there at the sign-in
		atSignIn  int  // told by the sign-in
		told      int  // told once songs played
	}{
		{"at the sign-in", true, settings.SpotifyPlaybackHere, true, 1, 1},
		{"as a song plays", true, settings.SpotifyPlaybackHere, false, 0, 1},
		{"YouTube Music chosen", true, settings.SpotifyPlaybackMatch, true, 0, 0},
		{"no Spotify in MixMusic here", false, settings.SpotifyPlaybackHere, true, 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, accts, p, told := webSessionApp(t, tc.playsHere, tc.mode)
			if tc.early {
				a.goPlayer.Store(p)
			}
			if _, err := accts.SpotifyPasteSPDC(context.Background(), "sp_dc=valid-spdc-token"); err != nil {
				t.Fatal(err)
			}
			if got, want := told(), slices.Repeat([]string{hint}, tc.atSignIn); !slices.Equal(got, want) {
				t.Errorf("at the sign-in, told %q, want %q", got, want)
			}
			a.goPlayer.Store(p)
			playSongs(t, a, 3)
			if got, want := told(), slices.Repeat([]string{hint}, tc.told); !slices.Equal(got, want) {
				t.Errorf("told %q, want %q", got, want)
			}
		})
	}
}

// TestWebSessionToldAcrossRuns has a run after the one that told it play
// Spotify songs from YouTube Music without a word: the data folder keeps
// that the web session was told. Signing out forgets it, and so does the
// next web session's sign-in, which tells again. An episode, which plays
// from neither, tells nothing.
func TestWebSessionToldAcrossRuns(t *testing.T) {
	hint := locales.PlaybackSpotifyWebSessionHint()
	a, accts, p, told := webSessionApp(t, true, settings.SpotifyPlaybackHere)
	if _, err := accts.SpotifyPasteSPDC(context.Background(), "sp_dc=valid-spdc-token"); err != nil {
		t.Fatal(err)
	}
	a.goPlayer.Store(p)
	episode := media.Track{ID: "sp:ep1", Source: media.SourceSpotify,
		Episode: &media.Episode{Show: media.Ref{ID: "sp:sh1", Name: "Show"}}}
	if _, err := (&Player{a: a}).Prepare(context.Background(), episode); err != errSpotifyEpisode {
		t.Fatalf("Prepare of an episode = %v, want errSpotifyEpisode", err)
	}
	if got := told(); len(got) != 0 {
		t.Fatalf("an episode told %q", got)
	}
	playSongs(t, a, 1)
	if got := told(); !slices.Equal(got, []string{hint}) {
		t.Fatalf("told %q, want the hint once", got)
	}
	a.webSessionTold.Store(false) // as a new run starts
	playSongs(t, a, 2)
	if got := told(); len(got) != 1 {
		t.Errorf("a new run told again: %q", got)
	}
	signOutQuietly(t)
	if err := accts.SpotifyLogout(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(a.webSessionToldPath()); !os.IsNotExist(err) {
		t.Errorf("signed out, the file that says it was told stays: %v", err)
	}
	if _, err := accts.SpotifyPasteSPDC(context.Background(), "sp_dc=valid-spdc-token"); err != nil {
		t.Fatal(err)
	}
	if got := told(); !slices.Equal(got, []string{hint, hint}) {
		t.Errorf("the next web session told %q, want the hint again", got)
	}
}

// TestWebSessionPlaysFromYouTube has what follows what plays take a web
// session's Spotify tracks as playing from YouTube Music, where the
// settings choose In MixMusic, which they keep: the player, so that it
// checks AI labels, fetches ahead and plays them in the engine, the
// podcasts, whose episodes can't play, and the track's details. A sign-out
// gives In MixMusic back to them.
func TestWebSessionPlaysFromYouTube(t *testing.T) {
	a, accts, p, _ := webSessionApp(t, true, settings.SpotifyPlaybackHere)
	a.goPlayer.Store(p)
	if _, err := accts.SpotifyPasteSPDC(context.Background(), "sp_dc=valid-spdc-token"); err != nil {
		t.Fatal(err)
	}
	if got := a.settings.Get().SpotifyPlayback; got != settings.SpotifyPlaybackHere {
		t.Errorf("the settings say %q, want %q kept", got, settings.SpotifyPlaybackHere)
	}
	if got := (playerServices{a}).Settings().SpotifyPlays(); got != settings.SpotifyPlaybackMatch {
		t.Errorf("the player's settings play Spotify tracks %q, want %q", got, settings.SpotifyPlaybackMatch)
	}
	if (&Catalog{a: a}).SpotifyEpisodesPlay() {
		t.Error("Spotify's episodes play, with a web session that can't stream")
	}
	if plays, ok := spotifyPlayer(webSong, a.playSettings(a.settings.Get()), nil); ok {
		t.Errorf("the track's details say it plays %q, not from YouTube Music", plays)
	}
	signOutQuietly(t)
	if err := accts.SpotifyLogout(); err != nil {
		t.Fatal(err)
	}
	if got := (playerServices{a}).Settings().SpotifyPlays(); got != settings.SpotifyPlaybackHere {
		t.Errorf("signed out, the player's settings play Spotify tracks %q, want %q", got, settings.SpotifyPlaybackHere)
	}
}

// signOutQuietly has a sign-out of a web session leave the sign-in
// window's cookies alone, as a phone with no web views does: on a
// computer, they're the web view's, which needs the app's loop.
func signOutQuietly(t *testing.T) {
	t.Helper()
	onPhoneWith(t, nil, errors.New("no web views in a test"))
}
