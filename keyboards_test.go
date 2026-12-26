package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestEveryFieldHasItsEdge reads the package's sources for its text fields: each
// goes through what gives it the high contrast form's border and ring (#1615), or
// is the bare one in a box that has them, in a file that gives a box them.
func TestEveryFieldHasItsEdge(t *testing.T) {
	field := regexp.MustCompile(`(\w+ := )?((?:(?:s\.)?\w+\()*)ui\.(TextInput|TextArea|TextInputBase|ComboboxBase)\(`)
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
		src := string(b)
		for _, m := range field.FindAllStringSubmatchIndex(src, -1) {
			seen++
			by, kind := src[m[4]:m[5]], src[m[6]:m[7]]
			ok := strings.Contains(by, "s.keyboard(") || strings.Contains(by, "s.keyboardArea(") || strings.Contains(by, "s.field(")
			switch {
			case strings.HasSuffix(kind, "Base"):
				ok = strings.Contains(src, ".fieldEdge(")
			case !ok && m[2] >= 0:
				in, _, _ := strings.Cut(src[m[2]:m[3]], " ")
				rest := src[m[1]:]
				rest = rest[:min(len(rest), 600)]
				ok = strings.Contains(rest, "s.field("+in+".Element)") || strings.Contains(rest, "s.keyboard("+in+",")
			}
			if !ok {
				t.Errorf("%s:%d: a text field without the high contrast form's edge: give it to s.keyboard or s.field", f, 1+strings.Count(src[:m[0]], "\n"))
			}
		}
	}
	if seen < 40 {
		t.Errorf("found %d fields: the test no longer reads them", seen)
	}
}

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
		`topbar.go text`:       true, // its box: keyboardIn(cb.Input, fieldFind)
		// The areas a sign-in is pasted in, as keyboard gives a code.
		`accounts.go sc.pasted`: true,
		`accounts.go yc.pasted`: true,
		// The phone's address of a computer (#900) sets its own: the
		// keyboard of addresses, with the Go key.
		`remotecomputers.go addr`: true,
		// The offline cache's size.
		`settings_cache.go "cache-custom-size"`: true,
	}
	field := regexp.MustCompile(`(keyboard(?:Area|In)?\()?ui\.(?:TextInput|TextInputBase|TextArea|ComboboxBase)\(([\w.]+(?:\([^()]*\))?)\)`)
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
