package main

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/localfiles"
)

// TestOpenWith keeps the music files the file manager offers MixMusic to
// open (#645), mygo.config.ts's musicFiles, those of every kind the
// library takes, but .mp4, which mostly holds video, each of a registered
// MIME type, which Linux would take for MixMusic's own in the x- tree, but
// Monkey's Audio's, which Linux knows by no other; and the Nix package's
// and Flathub's desktop entries list those types.
func TestOpenWith(t *testing.T) {
	config, err := os.ReadFile("../mygo.config.ts")
	if err != nil {
		t.Fatal(err)
	}
	var exts, mimes []string
	for _, m := range regexp.MustCompile(`\{ ext: \[([^\]]+)\], name: "[^"]+", mimeType: "([^"]+)" \}`).FindAllStringSubmatch(string(config), -1) {
		for _, ext := range strings.Split(m[1], ",") {
			exts = append(exts, strings.Trim(strings.TrimSpace(ext), `"`))
		}
		mimes = append(mimes, m[2])
	}
	want := slices.DeleteFunc(localfiles.Extensions(), func(ext string) bool { return ext == "mp4" })
	slices.Sort(want)
	slices.Sort(exts)
	if !slices.Equal(exts, want) {
		t.Errorf("mygo.config.ts's musicFiles open %q, the library takes %q", exts, want)
	}
	if !strings.Contains(string(config), "fileAssociations: musicFiles.map(") || !strings.Contains(string(config), "CFBundleDocumentTypes: musicFiles.map(") {
		t.Error("mygo.config.ts doesn't declare musicFiles as its fileAssociations and its macOS document types")
	}
	nix, err := os.ReadFile("../nix/package.nix")
	if err != nil {
		t.Fatal(err)
	}
	flathub, err := os.ReadFile("../packaging/flathub/io.github.fzn0x.mixmusic.desktop")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range mimes {
		if _, sub, _ := strings.Cut(m, "/"); strings.HasPrefix(sub, "x-") && m != "audio/x-ape" {
			t.Errorf("%s is of the x- tree, which MyGo defines as MixMusic's own", m)
		}
		if !strings.Contains(string(nix), `"`+m+`"`) {
			t.Errorf("nix/package.nix's desktop entry lacks %s", m)
		}
		if !strings.Contains(string(flathub), m+";") {
			t.Errorf("Flathub's desktop entry lacks %s", m)
		}
	}
}
