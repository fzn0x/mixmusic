//go:build !(windows && (amd64 || arm64)) || noasio

package main

import (
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/locales"
)

// TestAboutShowsMITOrGPL renders Settings › About of a build without the
// ASIO host, under the MIT license or the GPL, version 3: it says so, and
// Licenses names no ASIO SDK.
func TestAboutShowsMITOrGPL(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = false
	s := newTestShell(t)
	info := s.svc.System.Info()
	texts := paneTexts(t, s, settingsPath("about", ""))
	if info.GPL || !slices.Contains(texts, locales.AboutDescription(info.DataDir)) {
		t.Errorf("GPL %v; About lacks %q: %q", info.GPL, locales.AboutDescription(info.DataDir), texts)
	}
	if slices.Contains(texts, locales.AboutNoticeAsio()) {
		t.Error("Licenses names the ASIO SDK")
	}
	if slices.Contains(texts, locales.AsioLogo()) || slices.Contains(texts, locales.AsioTrademark()) {
		t.Error("About shows Steinberg's logo or trademark")
	}
}
