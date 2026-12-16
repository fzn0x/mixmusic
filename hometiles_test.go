package main

import (
	"testing"

	"github.com/fzn0x/mixmusic/locales"
)

// TestHomeSpotifyTilePivotAndDismiss hides the Add Spotify tile on non-Spotify
// pivots (Yours and YouTube Music), lets the user dismiss it directly on Home,
// and remembers the dismissal across restarts.
func TestHomeSpotifyTilePivotAndDismiss(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 1600)
	show(s, tt, "/")
	if _, ok := tt.Find(locales.HomeAddSpotify()); !ok {
		t.Fatalf("Add Spotify missing on Everything pivot: %q", tt.Texts())
	}

	// Filtering to YouTube Music hides Add Spotify immediately.
	s.homeFilter = 3
	tt.Frame()
	if _, ok := tt.Find(locales.HomeAddSpotify()); ok {
		t.Error("Add Spotify shown on YouTube Music pivot")
	}

	// Filtering to Yours also hides Add Spotify.
	s.homeFilter = 1
	tt.Frame()
	if _, ok := tt.Find(locales.HomeAddSpotify()); ok {
		t.Error("Add Spotify shown on Yours pivot")
	}

	// Dismissing on Everything hides it permanently without navigating away.
	s.homeFilter = 0
	tt.Frame()
	click(t, s, tt, locales.HomeEditHide(locales.HomeAddSpotify()))
	if s.router.Path() != "/" {
		t.Errorf("dismissing Add Spotify navigated to %q", s.router.Path())
	}
	if !s.svc.Preferences.Get().HideSpotifyTile {
		t.Error("HideSpotifyTile was not saved")
	}
	if _, ok := tt.Find(locales.HomeAddSpotify()); ok {
		t.Error("Add Spotify still shown after dismiss")
	}
}

// TestHomeHideTopTiles toggles the top Home shortcut tiles off and back on
// from Edit home, and confirms Reset home restores them.
func TestHomeHideTopTiles(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 1600)
	show(s, tt, "/")
	if _, ok := tt.Find(locales.RailLikedSongs()); !ok {
		t.Fatalf("top tiles missing initially: %q", tt.Texts())
	}

	click(t, s, tt, locales.HomeEditButton())
	click(t, s, tt, locales.HomeEditHide(locales.HomeJumpBack()))
	if !s.svc.Preferences.Get().HideHomeTiles {
		t.Fatal("HideHomeTiles was not saved")
	}
	click(t, s, tt, locales.HomeEditDone())
	if _, ok := tt.Find("tile-liked"); ok || tt.HasText(locales.HomeTrackCount(0)) {
		t.Errorf("top tiles still shown when HideHomeTiles=true: %q", tt.Texts())
	}

	// Show again from Edit home.
	click(t, s, tt, locales.HomeEditButton())
	click(t, s, tt, locales.HomeEditShowTitle(locales.HomeJumpBack()))
	if s.svc.Preferences.Get().HideHomeTiles {
		t.Fatal("HideHomeTiles was not cleared")
	}
	click(t, s, tt, locales.HomeEditDone())
	if !tt.HasText(locales.HomeTrackCount(0)) {
		t.Errorf("top tiles did not come back: %q", tt.Texts())
	}

	// Hide both top tiles and Add Spotify, then confirm Reset home restores both.
	click(t, s, tt, locales.HomeEditHide(locales.HomeAddSpotify()))
	click(t, s, tt, locales.HomeEditButton())
	click(t, s, tt, locales.HomeEditHide(locales.HomeJumpBack()))
	click(t, s, tt, locales.HomeEditReset())
	click(t, s, tt, locales.HomeEditResetButton())
	if s.svc.Preferences.Get().HideHomeTiles || s.svc.Preferences.Get().HideSpotifyTile {
		t.Errorf("Reset home did not clear tile flags: hideTiles=%v hideSpotify=%v",
			s.svc.Preferences.Get().HideHomeTiles, s.svc.Preferences.Get().HideSpotifyTile)
	}
}
