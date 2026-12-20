package main

import (
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

// TestAboutSaysGPLBuild checks that Settings › About says a build under the
// GPL, version 3, as a whole, as for Windows on x64, is so (#928), and
// names the ASIO SDK's notice in the language shown; a phone, never such a
// build, keeps its own words.
func TestAboutSaysGPLBuild(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	const dir = `C:\Users\someone\AppData\Roaming\MixMusic`
	for _, c := range []struct {
		phone, gpl bool
		want       string
	}{
		{false, true, locales.AboutDescriptionGpl(dir)},
		{false, false, locales.AboutDescription(dir)},
		{true, false, locales.AboutDescriptionDevice()},
	} {
		onPhone = c.phone
		if got := aboutDescriptionWords(dir, c.gpl); got != c.want {
			t.Errorf("phone %v, GPL %v: %q, want %q", c.phone, c.gpl, got, c.want)
		}
	}
	if got := noticeName(app.Notice{Name: app.ASIONotice}); got != locales.AboutNoticeAsio() {
		t.Errorf("the ASIO SDK's notice is named %q, want %q", got, locales.AboutNoticeAsio())
	}
}
