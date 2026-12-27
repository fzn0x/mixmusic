package main

import (
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

// updatesFor has the windows' copy of MixMusic be one of kind, which
// replaces itself where enabled, until the test ends.
func updatesFor(t *testing.T, kind string, enabled bool) {
	was := updatesOf
	t.Cleanup(func() { updatesOf = was })
	updatesOf = func(*shell) app.UpdateStatus {
		return app.UpdateStatus{Enabled: enabled, Kind: kind, AutomaticChecks: true}
	}
}

// TestVersionInstalledByHand offers the download of a version whose release
// has no update file for this copy, in About and in the offer, and tells
// why; they showed "install", which failed with a 404 (#1810). A copy that
// can't replace itself, and finds no file of the release that does, gets
// the release's page too, not a sentence with no file in it.
func TestVersionInstalledByHand(t *testing.T) {
	opened := make(chan string, 1)
	defer func(was func(*shell, string) error) { openAddress = was }(openAddress)
	openAddress = func(_ *shell, address string) error { opened <- address; return nil }
	const page = "https://example.invalid/v9.9.9"
	const dmg = "https://example.invalid/mixmusic-9.9.9-macos13-universal.dmg"
	const deb = "https://example.invalid/m.deb"
	byHand, anew := locales.UpdatesByHand(), app.Release{ByHand: true}
	for _, c := range []struct {
		name    string
		kind    string
		enabled bool
		rel     app.Release
		// The button of the download, "" where it installs, what it opens,
		// and what the windows say of it.
		button, opens, says string
	}{
		{"a Mac's, with its update file", "app", true, app.Release{Download: dmg}, "", "", ""},
		{"a Mac's, without it", "app", true, app.Release{Download: dmg, ByHand: true}, locales.UpdatesDownloadApp(), dmg, byHand},
		{"a Mac's, named anew", "app", true, anew, locales.UpdatesDownloadAny(), page, byHand},
		{"a Mac's in a folder it can't write to", "app", false, anew, locales.UpdatesDownloadAny(), page, byHand},
		{"the tarball's", "archive", false, anew, locales.UpdatesDownloadAny(), page, byHand},
		{"the .deb's", "deb", false, anew, locales.UpdatesDownloadAny(), page, byHand},
		{"the .rpm's", "rpm", false, anew, locales.UpdatesDownloadAny(), page, byHand},
		{"the AppImage's", "appimage", false, anew, locales.UpdatesDownloadAny(), page, byHand},
		{"the Flatpak's", "flatpak", false, anew, locales.UpdatesDownloadAny(), page, byHand},
		{"the .deb's, with its file", "deb", false, app.Release{Download: deb, File: "m.deb"}, locales.UpdatesDownloadDeb(), deb, locales.UpdatesReplaceDeb("m.deb")},
	} {
		t.Run(c.name, func(t *testing.T) {
			updatesFor(t, c.kind, c.enabled)
			rel := c.rel
			rel.Version, rel.Newer, rel.Page = "9.9.9", true, page
			s := newTestShell(t)
			s.loads["release"] = &loaded[app.Release]{done: true, value: rel}
			tt := testerOf(t, s, 1280, 2400)
			check := func(where, install, says string) {
				t.Helper()
				if got := tt.HasExactText(install); got != (c.button == "") {
					t.Errorf("%s shows %q %v: %q", where, install, got, tt.Texts())
				}
				if says != "" && !tt.HasExactText(says) {
					t.Errorf("%s doesn't say %q: %q", where, says, tt.Texts())
				}
				if c.button == "" {
					return
				}
				if !tt.HasExactText(c.button) {
					t.Fatalf("%s has no button %q: %q", where, c.button, tt.Texts())
				}
				click(t, s, tt, c.button)
				select {
				case address := <-opened:
					if address != c.opens {
						t.Errorf("%s's button %q opens %q, want %q", where, c.button, address, c.opens)
					}
				case <-time.After(5 * time.Second):
					t.Errorf("%s's button %q opens nothing", where, c.button)
				}
			}
			show(s, tt, "/settings/about")
			check("About", locales.UpdatesInstallVersion("9.9.9"), c.says)
			show(s, tt, "/")
			s.setOffer(&rel)
			tt.Frame()
			version := s.svc.System.Info().Version
			hint := locales.UpdateOfferHaveAuto(version)
			if c.button != "" {
				hint = locales.UpdateOfferHave(version, c.says)
			}
			if strings.Contains(hint, "  ") {
				t.Errorf("the offer's words miss a file: %q", hint)
			}
			check("the offer", locales.UpdateOfferInstall("9.9.9"), hint)
		})
	}
}
