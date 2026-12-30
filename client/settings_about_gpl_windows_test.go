//go:build windows && (amd64 || arm64) && !noasio

package main

import (
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/locales"
)

// TestAboutShowsGPLOnWindows renders Settings › About of a build for
// Windows, on x64 or Arm, which is under the GPL, version 3, as a whole
// (#928): it says so, with the data folder, and Licenses names the ASIO
// SDK's notice.
func TestAboutShowsGPLOnWindows(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = false
	s := newTestShell(t)
	info := s.svc.System.Info()
	if !info.GPL {
		t.Fatal("Info doesn't tell a build for Windows is under the GPL")
	}
	texts := paneTexts(t, s, settingsPath("about", ""))
	if !slices.Contains(texts, locales.AboutDescriptionGpl(info.DataDir)) {
		t.Errorf("About lacks %q: %q", locales.AboutDescriptionGpl(info.DataDir), texts)
	}
	if slices.Contains(texts, locales.AboutDescription(info.DataDir)) {
		t.Error("About says MIT or GPL")
	}
	if !slices.Contains(texts, locales.AboutNoticeAsio()) {
		t.Errorf("Licenses lacks %q", locales.AboutNoticeAsio())
	}
	// Steinberg's logo and trademark line, beside the ASIO SDK's license
	// (#928).
	for _, want := range []string{locales.AsioLogo(), locales.AsioTrademark()} {
		if !slices.Contains(texts, want) {
			t.Errorf("About lacks %q", want)
		}
	}
}
