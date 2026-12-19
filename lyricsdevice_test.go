package main

import (
	"testing"

	"github.com/fzn0x/mixmusic/locales"
)

// TestLyricsSettingsSayTheDevice has a phone, a tablet or a TV describe the
// lyrics' look, the full-screen row and the Latin-letters tip of a language
// Unison romanizes first as of this device, where a computer says computer
// and window (#1401).
func TestLyricsSettingsSayTheDevice(t *testing.T) {
	for _, tc := range []struct {
		name  string
		phone bool
	}{{"computer", false}, {"phone", true}} {
		t.Run(tc.name, func(t *testing.T) {
			defer func(was bool) { onPhone = was }(onPhone)
			onPhone = tc.phone
			pick := func(computer, device string) (want, other string) {
				if tc.phone {
					return device, computer
				}
				return computer, device
			}
			s := newTestShell(t)
			tt := testerOf(t, s, 390, 14000)

			show(s, tt, "/settings/playback")
			want, other := pick(locales.LyricsLookOthersDesc(), locales.LyricsLookOthersDescDevice())
			if !tt.HasText(want) || tt.HasText(other) {
				t.Errorf("the other lines' row wants %q, not %q: %q", want, other, tt.Texts())
			}

			show(s, tt, "/settings/appearance")
			want, other = pick(locales.LyricStyleSettingsStageDesc(), locales.LyricStyleSettingsStageDescDevice())
			if !tt.HasText(want) || tt.HasText(other) {
				t.Errorf("the full-screen row wants %q, not %q: %q", want, other, tt.Texts())
			}

			want, other = pick(locales.LyricsUnisonFirstTip(), locales.LyricsUnisonFirstTipDevice())
			if got := unisonFirstTip(); got != want || got == other {
				t.Errorf("the Unison-first tip says %q, want %q", got, want)
			}
		})
	}
}
