package main

import (
	"testing"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestNetworkNotesSayNothingOfComputers has the notes of the group
// Network name no yt-dlp, Windows or environment variable on a phone, a
// tablet or a TV, which have none, and keep them on a computer (#1401).
func TestNetworkNotesSayNothingOfComputers(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, c := range []struct {
		name  string
		phone bool
		path  string
	}{
		{"computer", false, "/settings/desktop"},
		{"phone", true, "/settings/playback"},
	} {
		t.Run(c.name, func(t *testing.T) {
			onPhone = c.phone
			s := newTestShell(t)
			tt := testerOf(t, s, 390, 14000)
			words := func(computer, device func() string) (want, other string) {
				want, other = computer(), device()
				if c.phone {
					want, other = other, want
				}
				return want, other
			}
			for _, mode := range []struct {
				proxy string
				pair  [2]func() string
			}{
				{settings.ProxySystem, [2]func() string{locales.NetworkProxySystemDesc, locales.NetworkProxySystemDescDevice}},
				{settings.ProxyNone, [2]func() string{locales.NetworkProxyNoneDesc, locales.NetworkProxyNoneDescDevice}},
				{settings.ProxyManual, [2]func() string{locales.NetworkProxyManualDesc, locales.NetworkProxyManualDescDevice}},
			} {
				s.setPref(func(st *settings.Settings) { st.Proxy = mode.proxy })
				show(s, tt, c.path)
				want, other := words(mode.pair[0], mode.pair[1])
				if !tt.HasText(want) || tt.HasText(other) {
					t.Errorf("Proxy %q wants %q, not %q: %q", mode.proxy, want, other, tt.Texts())
				}
			}
			// Manual shows the rows of the bypass and the direct streams too.
			for name, pair := range map[string][2]func() string{
				"bypass":         {locales.NetworkBypassDesc, locales.NetworkBypassDescDevice},
				"direct streams": {locales.NetworkDirectStreamsDesc, locales.NetworkDirectStreamsDescDevice},
				"IP version":     {locales.NetworkIPVersionDesc, locales.NetworkIPVersionDescDevice},
				"DNS":            {locales.NetworkDoHDesc, locales.NetworkDoHDescDevice},
			} {
				want, other := words(pair[0], pair[1])
				if !tt.HasText(want) || tt.HasText(other) {
					t.Errorf("%s wants %q, not %q: %q", name, want, other, tt.Texts())
				}
			}
		})
	}
}
