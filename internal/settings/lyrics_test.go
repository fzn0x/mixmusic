package settings

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestLyricsTranslation keeps the languages lyrics translate and romanize
// in, and leaves out what isn't one.
func TestLyricsTranslation(t *testing.T) {
	s := Settings{
		Lyrics: Lyrics{
			LyricsTranslate:     []string{"ja", "", "ja", "zh-Hant", "Japanese", "x"},
			LyricsTranslateMode: TranslateAbove,
			LyricsRomanize:      map[string]string{"ja": RomanizeOnly, "ko": RomanizeUnder, "ru": "sideways", "<b>": RomanizeOnly},
		},
		Translation: Translation{LyricsTranslateTo: "zh-Hant"},
	}.Clean()
	if s.LyricsTranslateMode != TranslateAbove {
		t.Errorf("translateMode = %q", s.LyricsTranslateMode)
	}
	if got := (Settings{Lyrics: Lyrics{LyricsTranslateMode: "sideways"}}).Clean().LyricsTranslateMode; got != TranslateUnder {
		t.Errorf("invalid translateMode kept as %q", got)
	}
	if strings.Join(s.LyricsTranslate, ",") != "ja,,zh-Hant" {
		t.Errorf("translate = %q", s.LyricsTranslate)
	}
	if len(s.LyricsRomanize) != 2 || s.LyricsRomanize["ja"] != RomanizeOnly || s.LyricsRomanize["ko"] != RomanizeUnder {
		t.Errorf("romanize = %v", s.LyricsRomanize)
	}
	if s.LyricsTranslateTo != "zh-Hant" {
		t.Errorf("translate to %q", s.LyricsTranslateTo)
	}
	for _, to := range []string{"english", "EN", "en-us", "../x"} {
		if got := (Settings{Translation: Translation{LyricsTranslateTo: to}}).Clean().LyricsTranslateTo; got != "" {
			t.Errorf("translate to %q kept as %q", to, got)
		}
	}
	// Settings from before translations translate nothing, to the
	// system's language.
	var before Settings
	if err := json.Unmarshal([]byte(`{"theme":"mix"}`), &before); err != nil {
		t.Fatal(err)
	}
	if c := before.Clean(); len(c.LyricsTranslate) != 0 || c.LyricsTranslate == nil || c.LyricsRomanize == nil || c.LyricsTranslateTo != "" {
		t.Errorf("settings from before: %+v", c)
	}
}

// TestLyricsTranslatorKey keeps the key of a plugin's translator, and
// drops what no plugin's key can be.
func TestLyricsTranslatorKey(t *testing.T) {
	for key, want := range map[string]string{
		"":                        "",
		"my-plugin.deepl":         "my-plugin.deepl",
		"unison":                  "",
		strings.Repeat("a.", 100): "",
	} {
		if got := (Settings{Translation: Translation{LyricsTranslator: key}}).Clean().LyricsTranslator; got != want {
			t.Errorf("translator %q cleans to %q, want %q", key, got, want)
		}
	}
}
