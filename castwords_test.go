package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

// TestCastHereNamesTheDevice has the cast menu's first choice, and the
// mini player panel's, say this device on a phone, a tablet or a TV, and
// this computer on a computer (#1401).
func TestCastHereNamesTheDevice(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, tc := range []struct {
		phone       bool
		want, other string
	}{
		{false, locales.CastThisComputer(), "This device"},
		{true, "This device", locales.CastThisComputer()},
	} {
		onPhone = tc.phone
		if got := castHere(); got != tc.want {
			t.Errorf("phone %v: %q, want %q", tc.phone, got, tc.want)
		}
		s := newTestShell(t)
		tt := ui.NewTester(func(c *ui.Context) { s.miniCastDevices(c) }, 320, 400)
		tt.Frame()
		if !tt.HasText(tc.want) || tt.HasText(tc.other) {
			t.Errorf("phone %v: miniCastDevices wants %q, not %q: %q", tc.phone, tc.want, tc.other, tt.Texts())
		}
	}
}
