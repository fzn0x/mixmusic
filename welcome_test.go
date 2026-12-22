package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestWelcome asks a new install which services MixMusic shows, once
// (#951): a tickbox turns one off at once, and Continue goes to Home,
// which shows the other alone.
func TestWelcome(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 2400)
	s.setPref(func(st *settings.Settings) { st.ServicesOffered = false })
	s.save()
	s.offerServices()
	tt.Frame()
	tt.Advance(time.Second)
	if !tt.HasText(locales.WelcomeTitle()) || !tt.HasText(deviceWords(locales.WelcomeLead, locales.WelcomeLeadDevice)) || !tt.HasText(locales.WelcomeChange()) {
		t.Fatalf("the first start shows %q", tt.Texts())
	}
	if !s.svc.Preferences.Get().ServicesOffered {
		t.Error("the page showed, and will show again")
	}
	// The tickbox alone, not the page around it.
	focused := func() bool { return tt.Focused("YouTube Music") && !tt.Focused(locales.ServicesYouTubeDesc()) }
	for i := 0; i < 200 && !focused(); i++ {
		tt.Key(0, ui.KeyTab)
	}
	if !focused() {
		t.Fatalf("Tab doesn't reach YouTube Music's tickbox: %q", tt.Texts())
	}
	tt.Key(0, ui.KeySpace)
	s.drain()
	tt.Frame()
	if p := s.svc.Preferences.Get(); p.YouTubeMusicOn || !p.SpotifyOn {
		t.Errorf("after unticking YouTube Music: Spotify %v, YouTube Music %v", p.SpotifyOn, p.YouTubeMusicOn)
	}
	click(t, s, tt, locales.WelcomeContinue())
	tt.Advance(time.Second)
	if path := s.router.Path(); path != "/" {
		t.Fatalf("Continue went to %q", path)
	}
	if _, ok := tt.Find(s.lk.words("YouTube Music")); ok {
		t.Errorf("Home shows YouTube Music, which is off: %q", tt.Texts())
	}
	s.offerServices()
	tt.Frame()
	if s.router.Path() != "/" {
		t.Error("the page showed again")
	}
}

// TestWelcomeNotOnUpgrade never asks settings of an earlier version, which
// newTestShell writes, as an upgrade's are.
func TestWelcomeNotOnUpgrade(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 2400)
	s.offerServices()
	tt.Frame()
	if s.router.Path() == welcomePath || tt.HasText(locales.WelcomeTitle()) {
		t.Errorf("an upgrade is asked: %q", tt.Texts())
	}
}
