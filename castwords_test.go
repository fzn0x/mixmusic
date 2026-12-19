package main

import (
	"testing"

	"github.com/fzn0x/mixmusic/locales"
)

// TestCastHereNamesTheDevice has the cast menu's first choice, and the
// mini player panel's, say this device on a phone, a tablet or a TV, and
// this computer on a computer (#1401).
func TestCastHereNamesTheDevice(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, tc := range []struct {
		phone bool
		want  string
	}{
		{false, locales.CastThisComputer()},
		{true, "This device"},
	} {
		onPhone = tc.phone
		if got := castHere(); got != tc.want {
			t.Errorf("phone %v: %q, want %q", tc.phone, got, tc.want)
		}
	}
}
