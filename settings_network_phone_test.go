package main

import (
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestPhoneShowsNetwork shows phones the group Network, at the foot of
// Playback where they have no Desktop, and finds it in a search of the
// settings (#1290); a computer keeps it in Desktop alone.
func TestPhoneShowsNetwork(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, c := range []struct {
		phone bool
		w     int
		path  string
		other string
	}{
		{true, 390, "/settings/playback", "/settings/desktop"},
		{true, 1180, "/settings/playback", "/settings/desktop"},
		{false, 1280, "/settings/desktop", "/settings/playback"},
	} {
		onPhone = c.phone
		s := newTestShell(t)
		tt := testerOf(t, s, c.w, 14000)
		show(s, tt, c.path)
		for _, text := range []string{strings.ToLower(locales.NetworkTitle()), locales.NetworkProxy(), locales.NetworkIPVersion(), locales.NetworkDoH()} {
			if !tt.HasText(text) {
				t.Errorf("on a phone %v, %d wide, %s doesn't show %q: %q", c.phone, c.w, c.path, text, tt.Texts())
			}
		}
		// A computer shows no Proxy row in Playback.
		if !c.phone {
			show(s, tt, c.other)
			if tt.HasText(locales.NetworkProxy()) {
				t.Errorf("a computer shows Proxy in %s", c.other)
			}
		}
		show(s, tt, settingsPath("", "ipv6"))
		if tt.HasText(locales.SettingsNoMatch("ipv6")) {
			t.Errorf("on a phone %v, %d wide, a search for ipv6 finds nothing", c.phone, c.w)
		}
	}
}

// TestPhoneProxyLinkOpensPlayback has a phone's proxy toast open the
// group Network where it is, in Playback (#1290).
func TestPhoneProxyLinkOpensPlayback(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for phone, want := range map[bool]string{true: "/settings/playback", false: "/settings/desktop"} {
		onPhone = phone
		s := newTestShell(t)
		tt := testerOf(t, s, 390, 14000)
		show(s, tt, "/")
		s.openProxySettings()
		tt.Frame()
		if got := s.router.Path(); got != want {
			t.Errorf("on a phone %v, the proxy settings open %q, not %q", phone, got, want)
		}
	}
}

// TestPhoneWebProxyNote tells a phone that web pages, as Spotify's
// sign-in, keep the system's proxy while No proxy or Manual is chosen, as
// MyGo can't set a web view's on phones, and says nothing under System.
func TestPhoneWebProxyNote(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s := newTestShell(t)
	tt := testerOf(t, s, 390, 14000)
	for _, c := range []struct {
		mode  string
		shown bool
	}{
		{settings.ProxyManual, true},
		{settings.ProxyNone, true},
		{settings.ProxySystem, false},
	} {
		s.set.Proxy = c.mode
		show(s, tt, "/settings/playback")
		if got := tt.HasText(locales.NetworkWebSystemDevice()); got != c.shown {
			t.Errorf("Proxy %q: the note on web pages shows %v, want %v", c.mode, got, c.shown)
		}
		if tt.HasText(locales.NetworkWebSystem()) {
			t.Errorf("Proxy %q: a phone's note names this computer", c.mode)
		}
	}
}
