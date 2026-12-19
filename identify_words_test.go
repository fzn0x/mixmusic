package main

import (
	"testing"

	"github.com/fzn0x/mixmusic/locales"
)

// TestIdentifyHistoryNamesTheDevice has Keep a history say the songs are
// kept on this device on a phone, a tablet or a TV, and on this computer
// on a computer (#1401).
func TestIdentifyHistoryNamesTheDevice(t *testing.T) {
	for _, tc := range []struct {
		name        string
		phone       bool
		want, other string
	}{
		{"computer", false, locales.IdentifySettingsHistoryDesc(), locales.IdentifySettingsHistoryDescDevice()},
		{"phone", true, locales.IdentifySettingsHistoryDescDevice(), locales.IdentifySettingsHistoryDesc()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func(was bool) { onPhone = was }(onPhone)
			onPhone = tc.phone
			s := newTestShell(t)
			tt := testerOf(t, s, 390, 14000)
			show(s, tt, "/settings/playback")
			if !tt.HasText(tc.want) || tt.HasText(tc.other) {
				t.Errorf("Keep a history says %q, want %q", tt.Texts(), tc.want)
			}
		})
	}
}
