package app

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/soloist/soloisttest"
)

// spotifyWay has a's Spotify tracks play as mode, as the settings' page sets.
func spotifyWay(t *testing.T, a *App, mode settings.SpotifyPlayback) {
	t.Helper()
	if _, err := (&Preferences{a}).Update(func(s *settings.Settings) { s.SpotifyPlayback = mode }); err != nil {
		t.Fatal(err)
	}
}

// TestOwnSpotifyLeavesSoloist pauses Soloist as Spotify tracks no longer play
// on it, and sends the player's commands to it after, which played the
// track, rather than to the page the settings chose since.
func TestOwnSpotifyLeavesSoloist(t *testing.T) {
	if !soloistRunsHere() {
		t.Skip("Spotify has no Soloist for this computer")
	}
	a := fileApp(t, "")
	spotifyWay(t, a, settings.SpotifyPlaybackSoloist)
	f := soloisttest.New(t, []string{soloisttest.SignedIn}, soloistPlaying(""))
	soloistOf(t, a, f)
	own := ownSpotify{a}
	ctx := context.Background()
	if own.PlaysAhead() {
		t.Error("Soloist plays the tracks after one by itself")
	}
	if err := own.Play(ctx, soloistTrack, 0); err != nil {
		t.Fatal(err)
	}
	spotifyWay(t, a, settings.SpotifyPlaybackMatch)
	deadline := time.Now().Add(5 * time.Second)
	for !slices.Contains(f.Names(), "pause") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := f.Names(); got[len(got)-1] != "pause" {
		t.Errorf("as Spotify tracks left it, Soloist was sent %q", got)
	}
	if err := own.Pause(ctx); err != nil {
		t.Errorf("the player's pause: %v", err)
	}
	if st, err := own.State(ctx); st != nil || err != nil {
		t.Errorf("what plays: %+v, %v", st, err)
	}
	a.here.mu.Lock()
	opened := a.here.win != nil
	a.here.mu.Unlock()
	if opened {
		t.Error("the page opened for the player's commands")
	}
}

// TestOwnSpotifyNotHere plays a Spotify track from YouTube Music where the
// settings choose the page, which can't play on this computer, as a settings
// file from another may: without opening it.
func TestOwnSpotifyNotHere(t *testing.T) {
	was := spotifyPlaysHere
	spotifyPlaysHere = false
	t.Cleanup(func() { spotifyPlaysHere = was })
	a := fileApp(t, "")
	spotifyWay(t, a, settings.SpotifyPlaybackHere)
	own := ownSpotify{a}
	if err := own.Play(context.Background(), soloistTrack, 0); !errors.Is(err, player.ErrSpotifyNotHere) {
		t.Errorf("played: %v", err)
	}
	if err := own.Hush(context.Background()); err != nil {
		t.Errorf("hushed: %v", err)
	}
	a.here.mu.Lock()
	opened := a.here.win != nil
	a.here.mu.Unlock()
	if opened {
		t.Error("the page opened")
	}
}

// TestSoloistNowhere plays Spotify tracks from YouTube Music on a computer
// Spotify has no Soloist for, as a settings file from another may choose it:
// for the player, and for the windows, which then leave speed and moods on.
func TestSoloistNowhere(t *testing.T) {
	was := soloistRunsHere
	soloistRunsHere = func() bool { return false }
	t.Cleanup(func() { soloistRunsHere = was })
	a := fileApp(t, "")
	spotifyWay(t, a, settings.SpotifyPlaybackSoloist)
	if got := a.spotifyPlays(a.settings.Get()); got != settings.SpotifyPlaybackMatch {
		t.Errorf("the player plays them %q", got)
	}
	if got := PlayerSpotifyPlays(settings.SpotifyPlaybackSoloist, SpotifyAccount{SignedIn: true}); got != settings.SpotifyPlaybackMatch {
		t.Errorf("the windows tell they play %q", got)
	}
}

// TestSoloistEpisodesWebSession plays Spotify's episodes on Soloist under a
// web session that can't stream, which Soloist, signed in on its own, needs
// not: the podcast's page tells no hint.
func TestSoloistEpisodesWebSession(t *testing.T) {
	if !soloistRunsHere() {
		t.Skip("Spotify has no Soloist for this computer")
	}
	a, accts, _, _ := webSessionApp(t, true, settings.SpotifyPlaybackSoloist)
	if _, err := accts.SpotifyPasteSPDC(context.Background(), "sp_dc=valid-spdc-token"); err != nil {
		t.Fatal(err)
	}
	if !a.webSessionCantStream() {
		t.Fatal("the web session streams")
	}
	if !(&Catalog{a}).SpotifyEpisodesPlay() {
		t.Error("Spotify's episodes don't play")
	}
	episode := media.Track{ID: "sp:ep1", Source: media.SourceSpotify, Episode: &media.Episode{Show: media.Ref{ID: "sp:sh1", Name: "Show"}}}
	src, err := (&Player{a: a}).Prepare(context.Background(), episode)
	if err != nil || src.Mode != PlaybackSpotify {
		t.Errorf("an episode: %+v, %v", src, err)
	}
	// One that failed there says so, not that a Client ID would play it.
	if _, err := (&Player{a: a}).PrepareStream(context.Background(), episode); !errors.Is(err, errSpotifyEpisode) {
		t.Errorf("an episode from YouTube Music: %v", err)
	}
}
