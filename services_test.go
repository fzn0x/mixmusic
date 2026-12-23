package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestServiceSwitches turns Spotify off in Settings › Accounts › Music
// services, above the sign-ins (#951): the switch saves, and Spotify's
// sign-in goes from the page; YouTube Music's goes as its switch does.
func TestServiceSwitches(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 3200)
	show(s, tt, "/settings/accounts")
	var above float32
	for _, text := range []string{s.lk.words(locales.ServicesTitle()), locales.ServicesSpotifyDesc(), locales.ServicesYouTubeDesc(),
		locales.AccountSettingsSpotifyMethodTitle(), s.lk.words(locales.AccountSettingsYouTubeSignInTitle())} {
		r, ok := tt.Find(text)
		if !ok || r.Y <= above {
			t.Fatalf("Settings › Accounts shows %q out of place, at %v: %q", text, r, tt.Texts())
		}
		above = r.Y
	}
	if p := s.svc.Preferences.Get(); !p.SpotifyOn || !p.YouTubeMusicOn {
		t.Fatalf("off at first: Spotify %v, YouTube Music %v", p.SpotifyOn, p.YouTubeMusicOn)
	}
	// The switch alone, not a group or page around its row.
	focused := func() bool { return tt.Focused("Spotify") && !tt.Focused(locales.ServicesSpotifyDesc()) }
	for i := 0; i < 200 && !focused(); i++ {
		tt.Key(0, ui.KeyTab)
	}
	if !focused() {
		t.Fatalf("Tab doesn't reach Spotify's switch: %q", tt.Texts())
	}
	tt.Key(0, ui.KeySpace)
	s.drain()
	tt.Frame()
	if s.svc.Preferences.Get().SpotifyOn {
		t.Fatal("the switch didn't turn Spotify off")
	}
	if tt.HasText(locales.AccountSettingsSpotifyMethodTitle()) || !tt.HasText(s.lk.words(locales.AccountSettingsYouTubeSignInTitle())) {
		t.Errorf("Spotify off, the sign-ins are %q", tt.Texts())
	}
	s.setPref(func(st *settings.Settings) { st.YouTubeMusicOn = false })
	s.save()
	tt.Frame()
	if tt.HasText(s.lk.words(locales.AccountSettingsYouTubeSignInTitle())) {
		t.Errorf("YouTube Music off, its sign-in shows: %q", tt.Texts())
	}
	// The settings' search finds the switches by what turning one off
	// spares.
	show(s, tt, settingsPath("", "drm"))
	if !tt.HasText(locales.ServicesSpotifyDesc()) {
		t.Errorf("searching drm finds %q", tt.Texts())
	}
}

// TestServicesOffLeavePages leaves out of Home, search, the playback
// settings and the rail what a service that's off has there (#951).
func TestServicesOffLeavePages(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 3200)
	shows := func(path, text string) bool {
		t.Helper()
		show(s, tt, path)
		_, ok := tt.Find(text)
		return ok
	}
	type place struct{ path, text string }
	spotify := []place{
		{"/", s.lk.words("Spotify")}, {"/", locales.HomeAddSpotify()},
		{"/search?q=midnight", s.lk.words("Spotify")},
		{"/settings/playback", s.lk.words(locales.PlaybackSpotifyTracks())},
	}
	youtube := []place{
		{"/", s.lk.words("YouTube Music")}, {"/search?q=midnight", s.lk.words("YouTube Music")},
		{"/settings/playback", audioAsAccountTitle()}, {"/settings/accounts", s.lk.words(locales.AccountSettingsYouTubeSignInTitle())},
		{"/", s.lk.words(locales.ExploreTitle())},
	}
	for _, p := range append(spotify, youtube...) {
		if !shows(p.path, p.text) {
			t.Fatalf("both on, %s doesn't show %q: %q", p.path, p.text, tt.Texts())
		}
	}
	s.setPref(func(st *settings.Settings) { st.SpotifyOn = false })
	s.save()
	for _, p := range spotify {
		if shows(p.path, p.text) {
			t.Errorf("Spotify off, %s shows %q", p.path, p.text)
		}
	}
	for _, p := range youtube {
		if !shows(p.path, p.text) {
			t.Errorf("Spotify off, %s doesn't show YouTube Music's %q", p.path, p.text)
		}
	}
	s.setPref(func(st *settings.Settings) { st.SpotifyOn, st.YouTubeMusicOn = true, false })
	s.save()
	for _, p := range youtube {
		if shows(p.path, p.text) {
			t.Errorf("YouTube Music off, %s shows %q", p.path, p.text)
		}
	}
	if !shows("/", locales.HomeAddSpotify()) {
		t.Errorf("YouTube Music off, Home doesn't offer Spotify: %q", tt.Texts())
	}
	for _, cmd := range s.commands() {
		if cmd.id == "go.explore" {
			t.Error("YouTube Music off, the commands go to Explore")
		}
	}
}
