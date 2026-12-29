//go:build !(windows && (amd64 || arm64)) || noasio

package main

import (
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/audio/output"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestASIOHiddenElsewhere shows nothing of ASIO in a build that plays
// through no ASIO driver, with -tags noasio and on other systems, whatever
// the registry lists: no driver offered, no logo, no trademark; a driver's
// ID chosen, as from another build, is a device that isn't connected
// (#928).
func TestASIOHiddenElsewhere(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = false
	s := newTestShellOf(t, func(o *app.Options) {
		o.OutputDevices = func() ([]app.OutputDevice, error) {
			return []app.OutputDevice{{ID: "sp", Name: "Speakers", Default: true}}, nil
		}
		o.ASIODrivers = func() ([]output.ASIODriver, error) { return testDrivers, nil }
	})
	texts := paneTexts(t, s, "/settings/playback")
	for _, hidden := range []string{locales.AsioLogo(), locales.AsioNote(), locales.AsioTrademark(), "ASIO4ALL v2 · " + locales.AsioDriver(),
		locales.AsioPanel()} {
		if slices.Contains(texts, hidden) {
			t.Errorf("a build without ASIO shows %q", hidden)
		}
	}
	chosen := settings.OutputDevice{ID: testDrivers[0].ID, Name: "ASIO4ALL v2"}
	got := outputChoices(nil, true, chosen)
	if len(got) != 2 || !got[1].Chosen || got[1].Detail != locales.OutputChoiceNotConnected() {
		t.Errorf("an ASIO driver chosen in a build without ASIO: %+v", got)
	}
	if len(asioChoices(testDrivers, true, chosen, true)) != 0 {
		t.Error("a build without ASIO offers ASIO drivers")
	}
	if asioPanelOffered(testDrivers, true, chosen) {
		t.Error("a build without ASIO offers a driver's own settings")
	}
	if got := asioWhy("ASIO4ALL v2", output.ErrASIO32Bit); got != "" {
		t.Errorf("a build without ASIO says why a driver can't play: %q", got)
	}
}
