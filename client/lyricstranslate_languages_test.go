package main

import (
	"context"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

// TestTranslateLanguages keeps the languages lyrics translate to as
// Settings › Playback › Lyrics offers them: each once, by a code the
// settings keep, with a name of its own, in the order of their names in
// English, which Unison answered on 2026-12-07 (TestTranslateLanguagesLive).
func TestTranslateLanguages(t *testing.T) {
	if len(translateLanguages) < 109 {
		t.Errorf("%d languages", len(translateLanguages))
	}
	var codes, names []string
	for _, l := range translateLanguages {
		codes = append(codes, l.code)
		names = append(names, l.name())
		got := settings.Settings{Translation: settings.Translation{LyricsTranslateTo: l.code}}.Clean().LyricsTranslateTo
		if got != l.code {
			t.Errorf("the settings make %s %q", l.code, got)
		}
		if strings.TrimSpace(l.name()) == "" {
			t.Errorf("%s has no name", l.code)
		}
	}
	if len(slices.Compact(slices.Sorted(slices.Values(codes)))) != len(codes) {
		t.Error("a code repeats")
	}
	if len(slices.Compact(slices.Sorted(slices.Values(names)))) != len(names) {
		t.Error("a name repeats")
	}
	// In English, as the window shows them in a test, by their letters.
	folded := func(s string) string {
		return strings.Map(func(r rune) rune {
			if unicode.Is(unicode.Mn, r) {
				return -1
			}
			return r
		}, norm.NFD.String(s))
	}
	if !slices.IsSortedFunc(names, func(a, b string) int { return strings.Compare(folded(a), folded(b)) }) {
		t.Errorf("the languages aren't in the order of their names: %q", names)
	}
}

// TestTranslateLanguagesLive asks Unison to translate a line into each
// language Translate lyrics to offers, as Unison doesn't document which it
// translates to: it fails for those it doesn't. It asks once a second and
// a half, to keep within Unison's limits, so it runs only by hand, never
// in the test suite:
//
//	MIXMUSIC_PROBE_UNISON=1 go test -run TranslateLanguagesLive -v ./client
func TestTranslateLanguagesLive(t *testing.T) {
	if os.Getenv("MIXMUSIC_PROBE_UNISON") == "" {
		t.Skip("set MIXMUSIC_PROBE_UNISON=1 to ask Unison, by hand")
	}
	u := lyrics.NewUnison("MixMusic language check")
	// TestMain sends the tests' requests to a closed port: this one goes
	// out, as asked.
	u.HTTP = &http.Client{Transport: &http.Transport{}}
	for _, l := range translateLanguages {
		line := "I love you so much"
		if l.code == "en" {
			line = "Te quiero tanto"
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		tr, err := u.Translate(ctx, []string{line}, l.code, "", "")
		cancel()
		switch {
		case err != nil:
			t.Errorf("%s: %v", l.code, err)
		case len(tr.Lines) != 1 || tr.Lines[0].Text == "":
			t.Errorf("%s: no translation: %+v", l.code, tr)
		default:
			t.Logf("%s: %s", l.code, tr.Lines[0].Text)
		}
		time.Sleep(1500 * time.Millisecond)
	}
}
