package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

// defaultTrayShown is what the window asks, which the tests replace.
var defaultTrayShown = trayShown

// The tests ran on a Windows desktop whose tray shows, whatever they run
// on: the row of Close to the tray is there, with the tray's words, unless
// a test says otherwise.
func init() {
	trayShown = func(*shell, func()) bool { return true }
	trayOS = "windows"
}

// TestOpenExternalToastsFailure tells the user, in the interface's words,
// where a link doesn't open (#1291): What's new of a release whose page
// isn't a web page, a call site that dropped the error. The toast has none
// of the system's words, which name the address.
func TestOpenExternalToastsFailure(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{false, true} {
		onPhone = phone
		s := newTestShell(t)
		s.loads["release"] = &loaded[app.Release]{done: true, value: app.Release{Version: "9.9.9", Newer: true, Page: "ftp://example.com/notes"}}
		tt := testerOf(t, s, 1280, 2400)
		show(s, tt, "/settings/about")
		click(t, s, tt, locales.UpdatesWhatsNew())
		want := locales.ShellOpenNotWebPage()
		for deadline := time.Now().Add(5 * time.Second); !tt.HasText(want); {
			if time.Now().After(deadline) {
				t.Fatalf("no toast said %q: %q", want, tt.Texts())
			}
			time.Sleep(10 * time.Millisecond)
			drain(s)
			tt.Frame()
		}
		for _, x := range tt.Texts() {
			if strings.Contains(x, "mygo") || strings.Contains(x, "ftp:") {
				t.Errorf("the window says %q", x)
			}
		}
	}
}

// TestNoAppToastWords says no app opens web pages in the device's words:
// the TV's browser that isn't there, not mygo's English.
func TestNoAppToastWords(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{false, true} {
		onPhone = phone
		s := newTestShell(t)
		s.opened(fmt.Errorf("mygo: no app opens https://example.com: %w", app.ErrNoWebApp))
		want := deviceWords(locales.ShellOpenFailedComputer, locales.ShellOpenNoAppDevice)
		drain(s)
		if !told(s, want, true) || len(s.notes) != 1 {
			t.Errorf("on a phone %v, the toasts say %+v, want %q", phone, s.notes, want)
		}
	}
}

// TestProxySettingsOpenSystemSettings opens Windows' proxy page as a page
// of its settings, not as a web page, whose scheme OpenExternal refuses:
// every Proxy settings action toasted that (#1291).
func TestProxySettingsOpenSystemSettings(t *testing.T) {
	defer func(was func(*shell, string) error, follows func() bool) {
		openSystemSettings, followsWindowsProxy = was, follows
	}(openSystemSettings, followsWindowsProxy)
	opened := make(chan string, 4)
	openSystemSettings = func(_ *shell, uri string) error { opened <- uri; return nil }
	followsWindowsProxy = func() bool { return true }
	s := newTestShell(t)
	s.openProxySettings()
	select {
	case uri := <-opened:
		if uri != windowsProxySettings {
			t.Errorf("opened %q", uri)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Proxy settings opened nothing")
	}
	drain(s)
	if len(s.notes) != 0 {
		t.Errorf("toasts %+v", s.notes)
	}
}

// TestOpenSystemSettingsRefusesWebPages opens only pages of Windows'
// settings, so no address of a web page opens a browser through it.
func TestOpenSystemSettingsRefusesWebPages(t *testing.T) {
	s := newTestShell(t)
	for _, uri := range []string{"https://example.com", "file:///C:/Windows/notepad.exe", "ms-settings"} {
		if err := s.svc.System.OpenSystemSettings(uri); err == nil {
			t.Errorf("OpenSystemSettings opened %q", uri)
		}
	}
}

// TestTVUpdateIsSideloaded shows the TV build's new version as an address
// and a QR code, with words for sideloading, where a phone's has a button
// that opens the browser the TV lacks (#1291).
func TestTVUpdateIsSideloaded(t *testing.T) {
	const apk = "mixmusic-9.9.9-android-tv-arm64-v8a.apk"
	const url = "https://github.com/fzn0x/mixmusic/releases/download/v9.9.9/" + apk
	defer func(was func() bool) { onTVBuild = was }(onTVBuild)
	if got := replacing("android", apk); got != locales.UpdatesReplaceApk(apk) {
		t.Errorf("a phone's new version says %q", got)
	}
	for _, tv := range []bool{false, true} {
		onTVBuild = func() bool { return tv }
		want := locales.UpdatesReplaceApk(apk)
		if tv {
			want = locales.UpdatesReplaceTv(apk)
		}
		if got := replacing("android", apk); got != want || !strings.Contains(got, apk) {
			t.Errorf("on a TV %v, a new version says %q, want %q", tv, got, want)
		}
		s := newTestShell(t)
		s.loads["release"] = &loaded[app.Release]{done: true, value: app.Release{Version: "9.9.9", Newer: true, Date: "2026-10-12T09:00:00Z", Download: url, File: apk}}
		tt := testerOf(t, s, 1280, 2400)
		show(s, tt, "/settings/about")
		if got := tt.HasText(url); got != tv {
			t.Errorf("on a TV %v, About shows the address %v: %q", tv, got, tt.Texts())
		}
		// The button that opens the browser comes only where the updater
		// doesn't install and a browser opens the file.
		if u := s.svc.System.Updates(); tv && tt.HasText(downloadLabel(u.Kind)) {
			t.Errorf("on a TV, About offers a download button: %q", tt.Texts())
		}
		// The dialog that offers the version, which shows beside any page.
		s.setOffer(&app.Release{Version: "9.9.9", Newer: true, Download: url, File: apk})
		show(s, tt, "/")
		if got := tt.HasText(url); got != tv {
			t.Errorf("on a TV %v, the offer shows the address %v: %q", tv, got, tt.Texts())
		}
		if u := s.svc.System.Updates(); tv && tt.HasText(downloadLabel(u.Kind)) {
			t.Errorf("on a TV, the offer has a download button: %q", tt.Texts())
		}
		s.setOffer(nil)
		// A search for what the row doesn't hold leaves the address out, and
		// one for its words finds it.
		if got := paneTexts(t, s, settingsPath("", "zzzz")); slices.Contains(got, url) {
			t.Errorf("on a TV %v, a search for nothing shows the address: %q", tv, got)
		}
		if got := slices.Contains(paneTexts(t, s, settingsPath("", "sideload")), url); got != tv {
			t.Errorf("on a TV %v, a search for sideload shows the address %v", tv, got)
		}
		// The row's description finds the address with the row.
		if got := slices.Contains(paneTexts(t, s, settingsPath("", "since")), url); got != tv {
			t.Errorf("on a TV %v, a search for since shows the address %v", tv, got)
		}
		if !slices.Contains(paneTexts(t, s, settingsPath("", "sideload")), locales.UpdatesOut("9.9.9")) && tv {
			t.Errorf("on a TV, a search for sideload doesn't show the row")
		}
	}
}

// TestTVQRCodePerAddress draws one QR code for an address, whichever shows
// it, About or the offer, and another for a second address.
func TestTVQRCodePerAddress(t *testing.T) {
	defer func(was func() bool) { onTVBuild = was }(onTVBuild)
	onTVBuild = func() bool { return true }
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 2400)
	const one, two = "https://example.com/one.apk", "https://example.com/two.apk"
	s.loads["release"] = &loaded[app.Release]{done: true, value: app.Release{Version: "9.9.9", Newer: true, Download: one, File: "one.apk"}}
	show(s, tt, "/settings/about")
	s.setOffer(&app.Release{Version: "9.9.9", Newer: true, Download: one, File: "one.apk"})
	show(s, tt, "/settings/about")
	if len(s.tvQR) != 1 || s.tvQR[one] == nil {
		t.Errorf("About and the offer drew %d codes: %v", len(s.tvQR), s.tvQR)
	}
	s.setOffer(&app.Release{Version: "9.9.9", Newer: true, Download: two, File: "two.apk"})
	show(s, tt, "/settings/about")
	if len(s.tvQR) != 2 || s.tvQR[two] == nil {
		t.Errorf("a second address drew %d codes: %v", len(s.tvQR), s.tvQR)
	}
}

// TestTrayRow hides Close to the tray where the desktop shows no tray, or
// MixMusic added none, and calls it the menu bar on macOS (#1291).
func TestTrayRow(t *testing.T) {
	defer func(shown func(*shell, func()) bool, host func(func()) bool, os string) {
		trayShown, trayHostShown, trayOS = shown, host, os
	}(trayShown, trayHostShown, trayOS)
	always := func(on bool) func(*shell, func()) bool { return func(*shell, func()) bool { return on } }
	for _, c := range []struct {
		name         string
		shown        func(*shell, func()) bool
		os           string
		title, about string
	}{
		{"a tray", always(true), "windows", locales.DesktopSettingsTrayTitle(), locales.DesktopSettingsTrayAbout()},
		{"the menu bar", always(true), "darwin", locales.DesktopSettingsTrayMenuBarTitle(), locales.DesktopSettingsTrayMenuBarAbout()},
		{"no tray on the desktop", always(false), "linux", "", ""},
		// The desktop shows tray icons, and MixMusic added none: the tests'
		// app has no tray icon, as one whose tray library is missing.
		{"no tray added", defaultTrayShown, "linux", "", ""},
	} {
		trayShown, trayOS = c.shown, c.os
		trayHostShown = func(func()) bool { return true }
		s := newTestShell(t)
		tt := testerOf(t, s, 1280, 2400)
		show(s, tt, "/settings/desktop")
		for _, title := range []string{locales.DesktopSettingsTrayTitle(), locales.DesktopSettingsTrayMenuBarTitle()} {
			want := c.title != "" && title == c.title
			if got := tt.HasText(title); got != want {
				t.Errorf("%s: the page shows %q %v, want %v", c.name, title, got, want)
			}
		}
		if c.about != "" && !tt.HasText(c.about) {
			t.Errorf("%s: the page doesn't say %q: %q", c.name, c.about, tt.Texts())
		}
	}
}

// TestNixAndArchiveUpdateWords tells a Nix build to update with its Nix
// configuration, and a tarball's copy to put install.sh beside it (#1291).
func TestNixAndArchiveUpdateWords(t *testing.T) {
	const tarball = "mixmusic-0.6.0-linux-amd64.tar.gz"
	if name, ok := buildName("nix"); !ok || name != "Nix" {
		t.Errorf("About calls a Nix build %q", name)
	}
	got := replacing("nix", "")
	if got == "" || got != locales.UpdatesReplaceNix() || strings.Contains(got, "install.sh") {
		t.Errorf("a new version on Nix says %q", got)
	}
	// Nix and Arch's package have no download to offer.
	for _, kind := range []string{"nix", "pacman"} {
		if got := newVersionDoes(app.UpdateStatus{Kind: kind, AutomaticChecks: true}); got != "" {
			t.Errorf("the checks on %s say a new version %q", kind, got)
		}
	}
	got = replacing("archive", tarball)
	if got != locales.UpdatesReplaceArchive(tarball) || !strings.Contains(got, "install.sh") || strings.Contains(got, "run "+tarball) {
		t.Errorf("a new version on a tarball's copy says %q", got)
	}
}
