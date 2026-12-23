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
	// The fields of free text, by file and the signal they edit, and those
	// whose keyboard is set another way.
	plain := map[string]bool{
		`localtags.go value`:   true, // a tag's title, artists, album
		`lyricsoffset.go text`: true, // a timing, signed, which iOS's number pads can't type
		`lyricspick.go text`:   true, // lyrics
		`pluginui.go draft`:    true, // a plugin's field (password fields use fieldCode)
		`settings.go d.text`:   true, // settingInput: settingKeyboards
		`topbar.go text`:       true, // its box: keyboard(cb.Input, fieldFind)
		// The areas a sign-in is pasted in, as keyboard gives a code.
		`accounts.go sc.pasted`: true,
		`accounts.go yc.pasted`: true,
		// The phone's address of a computer (#900) sets its own: the
		// keyboard of addresses, with the Go key.
		`remotecomputers.go addr`: true,
		// The offline cache's size.
		`settings_cache.go "cache-custom-size"`: true,
	}
	field := regexp.MustCompile(`(keyboard(?:Area)?\()?ui\.(?:TextInput|TextInputBase|TextArea|ComboboxBase)\(([\w.]+(?:\([^()]*\))?)\)`)
	setting := regexp.MustCompile(`settingInput\("([^"]+)"`)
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
				t.Errorf("%s: the field of %s has no keyboard: wrap it in keyboard(…, kind)", f, m[2])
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
