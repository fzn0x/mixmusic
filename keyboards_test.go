package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestEveryFieldHasItsKeyboard reads the package's sources for its text
// fields (#903): each goes through keyboard with its kind, but those of
// free text, which keep the default keyboard, and each of settingInput's
// keys has a kind in settingKeyboards, but the cache's size. A field
// added without one fails here, as no test can read what a phone's
// keyboard shows.
func TestEveryFieldHasItsKeyboard(t *testing.T) {
	// The fields of free text, by file and key, and settingInput's own.
	plain := map[string]bool{
		`localtags.go "tags-"+key`:              true, // a tag's title, artists, album
		`lyricsoffset.go key`:                   true, // a timing, signed, which iOS's number pads can't type
		`lyricspick.go "lyrics-edit-text"`:      true, // lyrics
		`pluginui.go inputKey`:                  true, // a plugin's field (password fields use fieldCode)
		`settings.go key`:                       true, // settingInput: settingKeyboards
		`settings_cache.go "cache-custom-size"`: true,
		`topbar.go "search"`:                    true, // its box: keyboard(cb.Input, fieldFind)
		// The phone's address of a computer (#900) sets its own: the
		// keyboard of addresses, with the Go key.
		`remotecomputers.go "remote-address"`: true,
	}
	field := regexp.MustCompile(`(keyboard\()?ui\.(?:TextInput|TextInputBase|TextArea|ComboboxBase)\(c\.Key\(([^)]*)\)`)
	setting := regexp.MustCompile(`settingInput\(c, "([^"]+)"`)
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range field.FindAllStringSubmatch(string(b), -1) {
			seen++
			if m[1] == "" && !plain[f+" "+m[2]] {
				t.Errorf("%s: the field %s has no keyboard: wrap it in keyboard(…, kind)", f, m[2])
			}
		}
		for _, m := range setting.FindAllStringSubmatch(string(b), -1) {
			seen++
			if _, ok := settingKeyboards[m[1]]; !ok && !plain[f+` "`+m[1]+`"`] {
				t.Errorf("%s: the setting %q has no keyboard in settingKeyboards", f, m[1])
			}
		}
	}
	if seen < 40 {
		t.Errorf("found %d fields: the test no longer reads them", seen)
	}
}
