package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/romaji"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

// kiteLines are made-up lyrics in Japanese, kiteTranslation their made-up
// translation and romanization, and kiteRomaji their romaji, as MixMusic
// makes it once the dictionary of the readings of kanji is there.
var (
	kiteLines       = []lyrics.Line{{TimeMs: 0, Text: "紙の凧"}, {TimeMs: 60000, Text: "空へ"}}
	kiteTranslation = translated{lyrics.Translation{From: "ja", To: "en", Lines: []lyrics.TranslatedLine{
		{Text: "Paper kite", Romanized: "kami no tako"}, {Text: "To the sky", Romanized: "sora e"}}}, true}
	kiteRomaji = romaji.Lines{Romaji: []string{"kami no tako", "sora e"}, Readings: romaji.Read}
)

// lyricsIn shows made-up lyrics in the language lang in the lyrics panel,
// with their translation into English when it is given, and kiteRomaji
// as their romaji: the dictionary of the readings of kanji never
// downloads.
func lyricsIn(t *testing.T, lang string, tr *loaded[translated]) (*shell, func() []string) {
	t.Helper()
	refused := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(refused.Close)
	s := newTestShellOf(t, func(o *app.Options) { o.RomajiURL = refused.URL })
	s.loads["lyrics:"+testTracks[0].ID] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{Synced: true, Source: "Unison", Language: lang, Lines: kiteLines}}
	if tr != nil {
		s.loads["lyrics-translation:"+testTracks[0].ID+":en"] = tr
	}
	s.loads[romajiKey(testTracks[0])] = &loaded[romaji.Lines]{done: true, value: kiteRomaji}
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := testerOf(t, s, 1280, 900)
	s.open("/lyrics")
	tt.Frame()
	return s, func() []string {
		s.drain()
		tt.Frame()
		return tt.Texts()
	}
}

// TestLyricsSwitches offers to translate lyrics in another language than
// the one they translate to, and to show those in another script in Latin
// letters, which MixMusic writes, or in romaji, for Japanese.
func TestLyricsSwitches(t *testing.T) {
	for _, c := range []struct {
		lang                string
		lines               []lyrics.Line
		translate, romanize string
	}{
		{"ko", seoulLines, "translate", "romanize"},
		{"ru", []lyrics.Line{{Text: "Бумажный змей"}}, "translate", "romanize"},
		{"ja", kiteLines, "translate", "romaji"},
		// Unison romanized no Ukrainian when checked: MixMusic does.
		{"uk", []lyrics.Line{{Text: "Паперовий змій"}}, "translate", "romanize"},
		// Lyrics said to be Korean, not in Hangul, have nothing to
		// romanize.
		{"ko", kiteLines[:1], "translate", ""},
		{"es", kiteLines, "translate", ""},
		{"en", kiteLines, "", ""},
		// A language MixMusic couldn't tell may be another, as Japanese,
		// with kana.
		{"", kiteLines, "translate", "romaji"},
	} {
		s, texts := lyricsIn(t, c.lang, nil)
		s.loads["lyrics:"+testTracks[0].ID].(*loaded[lyrics.Lyrics]).value.Lines = c.lines
		got := texts()
		for _, name := range []string{"translate", "romaji", "romanize"} {
			want := name == c.translate || name == c.romanize
			if slices.Contains(got, name) != want {
				t.Errorf("%q lyrics: %q shows: %v", c.lang, name, !want)
			}
		}
		if !slices.Contains(got, c.lines[0].Text) {
			t.Errorf("%q lyrics: the lyrics don't show: %q", c.lang, got)
		}
	}
}

// TestLyricsSwitchesInBlend names the switches above the lyrics as the
// layouts set labels: capitalised in Blend, where Tiles' are lowercase.
func TestLyricsSwitchesInBlend(t *testing.T) {
	s, texts := lyricsIn(t, "ko", nil)
	s.loads["lyrics:"+testTracks[0].ID].(*loaded[lyrics.Lyrics]).value.Lines = seoulLines
	st := s.svc.Preferences.Get()
	st.Layout = settings.LayoutBlend
	if _, err := s.svc.Preferences.Set(st); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	got := texts()
	for _, name := range []string{"Synced", "Translate", "Romanize"} {
		if !slices.Contains(got, name) {
			t.Errorf("%q doesn't show in Blend: %q", name, got)
		}
	}
	for _, name := range []string{"translate", "romanize"} {
		if slices.Contains(got, name) {
			t.Errorf("%q shows lowercase in Blend", name)
		}
	}
}

// TestLyricsTranslated shows each line's translation under it, and its
// romaji, under it or in its place, as the user chose for Japanese.
func TestLyricsTranslated(t *testing.T) {
	s, texts := lyricsIn(t, "ja", &loaded[translated]{done: true, value: kiteTranslation})
	if got := texts(); slices.Contains(got, "Paper kite") || slices.Contains(got, "kami no tako") {
		t.Errorf("translated while off: %q", got)
	}

	s.setPref(func(st *settings.Settings) { st.LyricsTranslate = []string{"ja"} })
	got := texts()
	if i := slices.Index(got, "紙の凧"); i < 0 || i+1 >= len(got) || got[i+1] != "Paper kite" || slices.Contains(got, "kami no tako") {
		t.Errorf("translated: %q", got)
	}

	s.setPref(func(st *settings.Settings) { st.LyricsRomanize = map[string]string{"ja": settings.RomanizeUnder} })
	got = texts()
	if i := slices.Index(got, "紙の凧"); i < 0 || i+2 >= len(got) || got[i+1] != "kami no tako" || got[i+2] != "Paper kite" {
		t.Errorf("romaji under: %q", got)
	}
	s.setPref(func(st *settings.Settings) { st.LyricsRomanize = map[string]string{"ja": settings.RomanizeOnly} })
	got = texts()
	if i := slices.Index(got, "kami no tako"); i < 0 || slices.Contains(got, "紙の凧") || got[i+1] != "Paper kite" {
		t.Errorf("romaji only: %q", got)
	}
	if !slices.Contains(got, "romaji under") || !slices.Contains(got, "romaji only") {
		t.Errorf("no choice of romaji under or only: %q", got)
	}

	// Translations of other lyrics of the track don't show on these.
	s.setPref(func(st *settings.Settings) { st.LyricsRomanize = nil })
	s.loads["lyrics-translation:"+testTracks[0].ID+":en"] = &loaded[translated]{done: true, value: translated{lyrics.Translation{Lines: kiteTranslation.Lines[:1]}, true}}
	if got := texts(); !slices.Contains(got, "紙の凧") || slices.Contains(got, "Paper kite") {
		t.Errorf("a translation of other lyrics: %q", got)
	}
}

// TestLyricsCreditTranslated keeps the credit Unison's lyrics ask for under
// them while they show translated, and in Latin letters in place of their
// words.
func TestLyricsCreditTranslated(t *testing.T) {
	s, texts := lyricsIn(t, "ja", &loaded[translated]{done: true, value: kiteTranslation})
	ly := &s.loads["lyrics:"+testTracks[0].ID].(*loaded[lyrics.Lyrics]).value
	ly.SourceURL, ly.By, ly.ByURL = lyrics.UnisonURL+"/song/abcdefghijk", "Harbour Keeper", lyrics.UnisonURL+"/curator/0f1e2d3c"
	s.setPref(func(st *settings.Settings) {
		st.LyricsTranslate = []string{"ja"}
		st.LyricsRomanize = map[string]string{"ja": settings.RomanizeOnly}
	})
	got := texts()
	if !slices.Contains(got, "kami no tako") || !slices.Contains(got, "Paper kite") || slices.Contains(got, "紙の凧") {
		t.Fatalf("not translated, in romaji only: %q", got)
	}
	if !slices.Contains(got, "lyrics from Unison · submitted by Harbour Keeper") {
		t.Errorf("Unison's credit: %q", got)
	}
}

// TestLyricsRomajiWithTranslation shows the romaji of Japanese lyrics that
// MixMusic makes, whether their translation brought romanized lines or
// not, as Unison's translations of Japanese bring none now; and asks
// Unison for nothing for romaji alone.
func TestLyricsRomajiWithTranslation(t *testing.T) {
	none := kiteTranslation
	none.Lines = []lyrics.TranslatedLine{{Text: "Paper kite"}, {Text: "To the sky"}}
	none.romanized = false
	s, texts := lyricsIn(t, "ja", &loaded[translated]{done: true, value: none})
	s.setPref(func(st *settings.Settings) {
		st.LyricsTranslate = []string{"ja"}
		st.LyricsRomanize = map[string]string{"ja": settings.RomanizeOnly}
	})
	if got := texts(); !slices.Contains(got, "romaji") || !slices.Contains(got, "Paper kite") || !slices.Contains(got, "kami no tako") || slices.Contains(got, "紙の凧") {
		t.Errorf("a translation without romaji: %q", got)
	}
	other := kiteTranslation
	other.Lines = []lyrics.TranslatedLine{{Text: "Paper kite", Romanized: "kaminotako"}, {Text: "To the sky", Romanized: "sorae"}}
	s.loads["lyrics-translation:"+testTracks[0].ID+":en"] = &loaded[translated]{done: true, value: other}
	if got := texts(); !slices.Contains(got, "kami no tako") || slices.Contains(got, "kaminotako") {
		t.Errorf("a translation with romaji: %q", got)
	}
	// Romaji of Japanese alone asks for nothing.
	s.setPref(func(st *settings.Settings) { st.LyricsTranslate = nil })
	delete(s.loads, "lyrics-translation:"+testTracks[0].ID+":en")
	if got := texts(); !slices.Contains(got, "kami no tako") || s.loads["lyrics-translation:"+testTracks[0].ID+":en"] != nil {
		t.Errorf("romaji alone: %q", got)
	}
}

// TestLyricsTranslateRemembered remembers the translate switch, and the
// romaji one, for the next song in the same language.
func TestLyricsTranslateRemembered(t *testing.T) {
	s, texts := lyricsIn(t, "ja", &loaded[translated]{done: true, value: kiteTranslation})
	texts()
	tt := testerOf(t, s, 1280, 900)
	tt.Frame()
	click(t, s, tt, "Translate lyrics")
	click(t, s, tt, "Show lyrics in Latin letters")
	saved := s.svc.Preferences.Get()
	if !slices.Equal(saved.LyricsTranslate, []string{"ja"}) || saved.LyricsRomanize["ja"] != settings.RomanizeUnder {
		t.Fatalf("saved %q, %v", saved.LyricsTranslate, saved.LyricsRomanize)
	}
	if got := texts(); !slices.Contains(got, "Paper kite") || !slices.Contains(got, "kami no tako") {
		t.Errorf("turned on: %q", got)
	}
	click(t, s, tt, "romaji only")
	if s.svc.Preferences.Get().LyricsRomanize["ja"] != settings.RomanizeOnly {
		t.Error("romaji only wasn't kept")
	}
	click(t, s, tt, "Translate lyrics")
	if got := s.svc.Preferences.Get().LyricsTranslate; len(got) != 0 {
		t.Errorf("turned off, translated: %q", got)
	}
}

// TestLyricsTranslationFails shows the lyrics untranslated when their
// translation fails, says so in one line, and offers to try again.
func TestLyricsTranslationFails(t *testing.T) {
	failed := &loaded[translated]{done: true, err: fmt.Errorf("Translation isn't available right now: %w", lyrics.ErrRateLimited)}
	s, texts := lyricsIn(t, "ja", failed)
	s.setPref(func(st *settings.Settings) { st.LyricsTranslate = []string{"ja"} })
	got := texts()
	if !slices.Contains(got, "Translation isn't available right now.") || !slices.Contains(got, "try again") || !slices.Contains(got, "紙の凧") {
		t.Fatalf("a failed translation: %q", got)
	}
	tt := testerOf(t, s, 1280, 900)
	tt.Frame()
	click(t, s, tt, "try again")
	if s.loads["lyrics-translation:"+testTracks[0].ID+":en"] == failed {
		t.Error("try again didn't ask for the translation again")
	}
	// Romanization alone, asked of Unison, says so of romanization: of
	// lyrics said to be in Arabic, which MixMusic can't romanize itself.
	s, texts = lyricsIn(t, "ar", failed)
	s.setPref(func(st *settings.Settings) { st.LyricsRomanize = map[string]string{"ar": settings.RomanizeUnder} })
	if got := texts(); !slices.Contains(got, "Romanization isn't available right now.") {
		t.Errorf("failed romanization: %q", got)
	}
}

// TestTranslateTo chooses the language lyrics translate to in Settings ›
// Playback, the system's by default.
func TestTranslateTo(t *testing.T) {
	s := newTestShell(t)
	// Another language chosen, the system's still names the first choice.
	s.setPref(func(st *settings.Settings) { st.LyricsTranslateTo = "ja" })
	if options := s.translateOptions(); options[0] != "System language (English)" {
		t.Errorf("first option %q", options[0])
	}
	s.setPref(func(st *settings.Settings) { st.LyricsTranslateTo = "" })
	if got := s.translateTarget(); got != "en" {
		t.Errorf("translate to %q by default", got)
	}
	if options := s.translateOptions(); options[0] != "System language (English)" || len(options) != len(translateLanguages)+1 {
		t.Errorf("options = %q", options[:3])
	}
	tt := testerOf(t, s, 1280, 1800)
	show(s, tt, "/settings/playback")
	if !tt.HasText("Translate lyrics to") {
		t.Fatalf("no setting: %q", tt.Texts())
	}
	s.setPref(func(st *settings.Settings) { st.LyricsTranslateTo = "ja" })
	if got := s.translateTarget(); got != "ja" {
		t.Errorf("translate to %q", got)
	}
}

// TestLyricsSettingsInBlend titles the lyrics' group of the settings as
// Blend sets titles, as written, where Tiles lowers them.
func TestLyricsSettingsInBlend(t *testing.T) {
	s := newTestShell(t)
	st := s.svc.Preferences.Get()
	st.Layout = settings.LayoutBlend
	if _, err := s.svc.Preferences.Set(st); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	tt := testerOf(t, s, 1280, 1800)
	show(s, tt, "/settings/playback")
	texts := tt.Texts()
	if i := slices.Index(texts, "Translate lyrics to"); i < 1 || texts[i-1] != "Lyrics" {
		t.Errorf("the group of Translate lyrics to isn't titled Lyrics: %q", texts)
	}
}

// TestLyricsSettingsEdited applies an edit of settings.json to how lyrics
// show while MixMusic runs: the language they translate to, and how the
// lyrics of each language show, a way MixMusic has no name for put back.
func TestLyricsSettingsEdited(t *testing.T) {
	s := fileShell(t)
	editSettings(t, s, `{"lyricsTranslateTo": "ja", "lyricsTranslate": ["ko"], "lyricsRomanize": {"ko": "only", "ru": "sideways"}}`)
	s.refresh()
	if got := s.translateTarget(); got != "ja" {
		t.Errorf("translate to %q", got)
	}
	if !slices.Equal(s.set.LyricsTranslate, []string{"ko"}) || len(s.set.LyricsRomanize) != 1 || s.set.LyricsRomanize["ko"] != settings.RomanizeOnly {
		t.Errorf("the window has %q, %v", s.set.LyricsTranslate, s.set.LyricsRomanize)
	}
	if n := s.svc.Preferences.File().Notice; !slices.Equal(n.Adjusted, []string{"lyricsRomanize.ru"}) || len(n.Unknown) != 0 {
		t.Errorf("the notice tells of %q, unknown %q", n.Adjusted, n.Unknown)
	}
	// A switch flipped after keeps the rest of the edit.
	s.setRomanize("ko", "")
	if got := s.svc.Preferences.Get(); got.LyricsTranslateTo != "ja" || !slices.Equal(got.LyricsTranslate, []string{"ko"}) || len(got.LyricsRomanize) != 0 {
		t.Errorf("saved %q, %q, %v", got.LyricsTranslateTo, got.LyricsTranslate, got.LyricsRomanize)
	}
}

// TestEmbeddedBilingualDisplayModes verifies embedded bilingual lyrics default
// on without asking Unison and switch cleanly between under, above, translation
// only, and original only across panel and stage.
func TestEmbeddedBilingualDisplayModes(t *testing.T) {
	refused := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(refused.Close)
	s := newTestShellOf(t, func(o *app.Options) { o.RomajiURL = refused.URL })
	ly := lyrics.Lyrics{
		Synced:   true,
		Source:   app.YouTubePageSource,
		Language: "ja",
		Lines: []lyrics.Line{
			{TimeMs: 0, Text: "Jimen ni hizamazuki, namida ni nureru,"},
			{TimeMs: 60000, Text: "Awaremi motome, jibun no kachi wo inoru,"},
		},
		Translation: &lyrics.Translation{
			From: "ja",
			To:   "en",
			Lines: []lyrics.TranslatedLine{
				{Text: "Kneeling on the ground, drenched in tears,"},
				{Text: "Seeking compassion, praying for my worth,"},
			},
		},
	}
	s.loads["lyrics:"+testTracks[0].ID] = &loaded[lyrics.Lyrics]{done: true, value: ly}
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := testerOf(t, s, 1280, 900)
	s.open("/lyrics")
	tt.Frame()
	texts := func() []string {
		s.drain()
		tt.Frame()
		return tt.Texts()
	}

	// Default mode ("under"): original above translation, no Unison call made.
	got := texts()
	if i := slices.Index(got, "Jimen ni hizamazuki, namida ni nureru,"); i < 0 || i+1 >= len(got) || got[i+1] != "Kneeling on the ground, drenched in tears," {
		t.Fatalf("embedded under: %q", got)
	}
	if s.loads["lyrics-translation:"+testTracks[0].ID+":en"] != nil {
		t.Errorf("embedded translation unexpectedly called Unison lookup")
	}

	// Switch to "above" (English above original).
	click(t, s, tt, "above")
	got = texts()
	if i := slices.Index(got, "Kneeling on the ground, drenched in tears,"); i < 0 || i+1 >= len(got) || got[i+1] != "Jimen ni hizamazuki, namida ni nureru," {
		t.Fatalf("embedded above: %q", got)
	}
	if s.svc.Preferences.Get().LyricsTranslateMode != settings.TranslateAbove {
		t.Errorf("mode not saved as above: %q", s.svc.Preferences.Get().LyricsTranslateMode)
	}

	// Switch to "only" (translation only).
	click(t, s, tt, "only")
	got = texts()
	if !slices.Contains(got, "Kneeling on the ground, drenched in tears,") || slices.Contains(got, "Jimen ni hizamazuki, namida ni nureru,") {
		t.Fatalf("embedded only: %q", got)
	}

	// Toggle translate off -> original only.
	click(t, s, tt, "Translate lyrics")
	got = texts()
	if !slices.Contains(got, "Jimen ni hizamazuki, namida ni nureru,") || slices.Contains(got, "Kneeling on the ground, drenched in tears,") {
		t.Fatalf("embedded off (original only): %q", got)
	}

	// 3-layer Kanji + embedded Romaji + embedded English without Kanji dict download.
	s.lyricsView.embeddedOff = nil
	s.setPref(func(st *settings.Settings) {
		st.LyricsTranslateMode = settings.TranslateUnder
		st.LyricsRomanize = map[string]string{"ja": settings.RomanizeUnder}
	})
	s.loads["lyrics:"+testTracks[0].ID] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{
		Synced:   true,
		Source:   app.YouTubePageSource,
		Language: "ja",
		Lines: []lyrics.Line{
			{TimeMs: 0, Text: "地面に跪き"},
			{TimeMs: 60000, Text: "涙に濡れる"},
		},
		Translation: &lyrics.Translation{
			From: "ja",
			To:   "en",
			Lines: []lyrics.TranslatedLine{
				{Text: "Kneeling on the ground", Romanized: "Jimen ni hizamazuki"},
				{Text: "Drenched in tears", Romanized: "Namida ni nureru"},
			},
		},
	}}
	got = texts()
	if i := slices.Index(got, "地面に跪き"); i < 0 || i+2 >= len(got) || got[i+1] != "Jimen ni hizamazuki" || got[i+2] != "Kneeling on the ground" {
		t.Fatalf("3-layer embedded lyrics: %q", got)
	}
}
