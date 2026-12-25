package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

// TestLanguageRow lists the app's languages, those added as it starts too,
// each named in itself: by CLDR, else by its own catalog, else by its tag.
func TestLanguageRow(t *testing.T) {
	if err := addFixtureLanguage(); err != nil {
		t.Fatal(err)
	}
	for tag, want := range map[string]string{"en": "English", "de": "Deutsch", "qaa": locales.In("qaa").LanguageName(), "qtz": "qtz"} {
		if got := languageName(tag); got != want {
			t.Errorf("%s is named %q, want %q", tag, got, want)
		}
	}
	s := newTestShell(t)
	tt := tester(t, s)
	show(s, tt, "/settings/appearance")
	click(t, s, tt, locales.LanguageSystem())
	tt.Frame()
	// A list this long makes the rows in view alone, since MyGo's beta.16:
	// the arrows bring each into it.
	offered := map[string]bool{}
	for range len(locales.Catalog.Languages()) + 2 {
		for _, name := range []string{"English", "qaa: Qaa"} {
			offered[name] = offered[name] || tt.HasText(name)
		}
		tt.Key(0, ui.KeyDown)
		tt.Frame()
	}
	for name, ok := range offered {
		if !ok {
			t.Errorf("the Language row doesn't offer %s: it ends with %q", name, tt.Texts())
		}
	}
}
