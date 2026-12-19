package main

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

// The tests ran on a desktop whose tray shows: the row of Close to the
// tray is there unless a test says it isn't.
func init() { trayShown = func(func()) bool { return true } }

// TestOpenExternalToastsFailure tells the user where an address doesn't
// open, as a TV does that has no browser, rather than dropping the error
// (#1291).
func TestOpenExternalToastsFailure(t *testing.T) {
	s := newTestShell(t)
	// Only web pages open: the system says why not.
	s.openExternal("ftp://example.com/file")
	want := errorText(errors.New("only web pages open in the browser"))
	for deadline := time.Now().Add(5 * time.Second); !told(s, want, true); {
		if time.Now().After(deadline) {
			t.Fatalf("no toast said %q: %+v", want, s.notes)
		}
		time.Sleep(10 * time.Millisecond)
		s.drain()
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
		s.loads["release"] = &loaded[app.Release]{done: true, value: app.Release{Version: "9.9.9", Newer: true, Download: url, File: apk}}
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
	}
}

// TestTrayRow hides Close to the tray where the desktop shows no tray, and
// calls it the menu bar on macOS (#1291).
func TestTrayRow(t *testing.T) {
	defer func(shown func(func()) bool, os string) { trayShown, trayOS = shown, os }(trayShown, trayOS)
	for _, c := range []struct {
		name         string
		shown        bool
		os           string
		title, about string
	}{
		{"a tray", true, "windows", locales.DesktopSettingsTrayTitle(), locales.DesktopSettingsTrayAbout()},
		{"the menu bar", true, "darwin", locales.DesktopSettingsTrayMenuBarTitle(), locales.DesktopSettingsTrayMenuBarAbout()},
		{"no tray", false, "linux", "", ""},
	} {
		trayShown, trayOS = func(func()) bool { return c.shown }, c.os
		s := newTestShell(t)
		tt := testerOf(t, s, 1280, 2400)
		show(s, tt, "/settings/desktop")
		for _, words := range [][2]string{{locales.DesktopSettingsTrayTitle(), ""}, {locales.DesktopSettingsTrayMenuBarTitle(), ""}} {
			want := c.shown && words[0] == c.title
			if got := tt.HasText(words[0]); got != want {
				t.Errorf("%s: the page shows %q %v, want %v", c.name, words[0], got, want)
			}
		}
		if c.shown && !tt.HasText(c.about) {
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
	got = replacing("archive", tarball)
	if got != locales.UpdatesReplaceArchive(tarball) || !strings.Contains(got, "install.sh") || strings.Contains(got, "run "+tarball) {
		t.Errorf("a new version on a tarball's copy says %q", got)
	}
}
