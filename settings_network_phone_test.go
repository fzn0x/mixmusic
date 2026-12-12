package main

import (
	"strings"
	"testing"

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
