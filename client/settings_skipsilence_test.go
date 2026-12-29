package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestSkipSilenceRow shows Skip silence in Settings › Playback › Speed,
// below the speeds of songs and podcasts (#552): off at first, and on
// once its switch is clicked, with the choice of where under it,
// Everywhere at first. The settings' search finds it.
func TestSkipSilenceRow(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 4000)
	show(s, tt, "/settings/playback")
	podcasts, ok := tt.AccessByRole(ui.RoleSlider, "Speed of podcasts")
	row, found := tt.Find("Skip silence")
	if !ok || !found || row.Y <= podcasts.Bounds.Y {
		t.Fatalf("Skip silence at %v, the speed of podcasts at %v: %q", row, podcasts.Bounds, tt.Texts())
	}
	if !tt.HasText(locales.SkipSilenceDesc()) {
		t.Errorf("no description: %q", tt.Texts())
	}
	// The choices' words, as the look sets them.
	everywhere, ends := s.lk.words(locales.SkipSilenceEverywhere()), s.lk.words(locales.SkipSilenceEnds())
	if s.svc.Preferences.Get().SkipSilence || tt.HasText(everywhere) {
		t.Fatal("on at first")
	}
	// The switch is far down the page, under what each setting added
	// above it.
	if !reveal(tt, "Skip silence") {
		t.Fatalf("Skip silence isn't in view: %q", tt.Texts())
	}
	sw, ok := tt.AccessByRole(ui.RoleSwitch, "Skip silence")
	if !ok || sw.Checked {
		t.Fatalf("the switch is %+v", sw)
	}
	tt.ClickAt(pt(sw.Bounds.X+sw.Bounds.W/2, sw.Bounds.Y+sw.Bounds.H/2))
	until(t, s, tt, "Skip silence on", func() bool { return s.svc.Preferences.Get().SkipSilence })
	if !tt.HasText(everywhere) || s.svc.Preferences.Get().SkipSilenceEnds {
		t.Fatalf("no choice of Everywhere, at first: %q", tt.Texts())
	}
	click(t, s, tt, ends)
	until(t, s, tt, "only at the start and end", func() bool { return s.svc.Preferences.Get().SkipSilenceEnds })
	click(t, s, tt, everywhere)
	until(t, s, tt, "everywhere again", func() bool { return !s.svc.Preferences.Get().SkipSilenceEnds })
	show(s, tt, settingsPath("", "silence"))
	showsOnly(t, tt, "searching silence", []string{"Skip silence"}, []string{"Even loudness", "Autoplay"})
}

// TestSkipSilenceRowSaysSpotify says, while Spotify plays its own tracks,
// that those keep every silence, as Even loudness says of their loudness.
func TestSkipSilenceRowSaysSpotify(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 4000)
	for _, c := range []struct {
		mode settings.SpotifyPlayback
		says string
	}{
		{settings.SpotifyPlaybackMatch, locales.SkipSilenceDesc()},
		{settings.SpotifyPlaybackConnect, locales.SkipSilenceDescSpotify()},
	} {
		st := s.svc.Preferences.Get()
		st.SpotifyPlayback = c.mode
		if _, err := s.svc.Preferences.Set(st); err != nil {
			t.Fatal(err)
		}
		s.refresh()
		show(s, tt, "/settings/playback")
		if !tt.HasText(c.says) {
			t.Errorf("with Spotify %s, the row doesn't say %q: %q", c.mode, c.says, tt.Texts())
		}
	}
}
