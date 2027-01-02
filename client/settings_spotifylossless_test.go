package main

import (
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestSpotifyLosslessHint tells under Spotify tracks' setting how Spotify's
// lossless audio plays in each way they play, with the steps that turn it
// on, and the search of the settings finds it. Where Spotify Soloist runs,
// the hint of the other ways names it, which plays it too (#1951).
func TestSpotifyLosslessHint(t *testing.T) {
	here := app.SoloistRunsHere()
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 1800)
	for _, mode := range []settings.SpotifyPlayback{settings.SpotifyPlaybackHere, settings.SpotifyPlaybackConnect, settings.SpotifyPlaybackMatch} {
		st := s.svc.Preferences.Get()
		st.SpotifyPlayback = mode
		if _, err := s.svc.Preferences.Set(st); err != nil {
			t.Fatal(err)
		}
		s.refresh()
		show(s, tt, "/settings/playback")
		hint := spotifyLossless(mode, here)
		if !tt.HasText(hint) {
			t.Errorf("%s: Settings › Playback doesn't tell %q: %q", mode, hint, tt.Texts())
		}
		onlyConnect := strings.Contains(hint, "plays only with On Spotify Connect")
		soloist := strings.Contains(hint, "In MixMusic, through Spotify Soloist, and On Spotify Connect")
		switch {
		case mode == settings.SpotifyPlaybackConnect && (onlyConnect || soloist):
			t.Errorf("%s: the hint %q", mode, hint)
		case mode != settings.SpotifyPlaybackConnect && (onlyConnect == here || soloist != here):
			t.Errorf("%s, Soloist here %v: the hint %q", mode, here, hint)
		}
		if !strings.Contains(hint, "Settings and privacy › Media quality › Lossless") || !strings.Contains(hint, "Change quality settings › Lossless") {
			t.Errorf("%s: the hint doesn't tell how to turn Lossless on: %q", mode, hint)
		}
		if !strings.Contains(hint, "Premium Platinum in the countries where Spotify sells Lite, Standard and Platinum plans") {
			t.Errorf("%s: the hint doesn't tell the plan lossless needs: %q", mode, hint)
		}
	}
	// Spotify Soloist plays it, where it runs: neither hint is of it.
	if app.SoloistRunsHere() {
		st := s.svc.Preferences.Get()
		st.SpotifyPlayback = settings.SpotifyPlaybackSoloist
		if _, err := s.svc.Preferences.Set(st); err != nil {
			t.Fatal(err)
		}
		s.refresh()
		show(s, tt, "/settings/playback")
		if tt.HasText(spotifyLossless(settings.SpotifyPlaybackMatch, here)) || tt.HasText(spotifyLossless(settings.SpotifyPlaybackConnect, here)) {
			t.Errorf("through Soloist, a lossless hint shows: %q", tt.Texts())
		}
		st.SpotifyPlayback = settings.SpotifyPlaybackMatch
		if _, err := s.svc.Preferences.Set(st); err != nil {
			t.Fatal(err)
		}
		s.refresh()
	}
	show(s, tt, "/settings?q=lossless")
	until(t, s, tt, "the search", func() bool { return tt.HasText(spotifyLossless(settings.SpotifyPlaybackMatch, here)) })
	// Where Soloist doesn't run, as on a phone, the hint names it not.
	if hint := spotifyLossless(settings.SpotifyPlaybackMatch, false); hint != locales.PlaybackLosslessOther() {
		t.Errorf("without Soloist: %q", hint)
	}
}

// TestPhoneSpotifyPlaybackChoices offers a phone two ways for Spotify
// tracks to play, on Spotify Connect and from YouTube Music, without a
// computer's third, in MixMusic, turned off with a computer's reason: the
// webview, which named WebKitGTK on Android (#1048). A computer keeps all
// three.
func TestPhoneSpotifyPlaybackChoices(t *testing.T) {
	for _, phone := range []bool{true, false} {
		func() {
			defer func(was bool) { onPhone = was }(onPhone)
			onPhone = phone
			s := newTestShell(t)
			tt := testerOf(t, s, 392, 1800)
			show(s, tt, "/settings/playback")
			here := tt.HasText(s.lk.words(locales.PlaybackFromSpotify()))
			why := tt.HasText(locales.PlaybackSpotifyNoWebKit()) || tt.HasText(locales.PlaybackSpotifyHere())
			if !tt.HasText(s.lk.words(locales.PlaybackOnConnect())) || !tt.HasText(s.lk.words(locales.PlaybackFromYouTube())) {
				t.Errorf("phone %v: Settings › Playback lacks Connect or YouTube Music: %q", phone, tt.Texts())
			}
			if here == phone || why == phone {
				t.Errorf("phone %v: the choice in MixMusic shows %v, its reason %v", phone, here, why)
			}
		}()
	}
}
