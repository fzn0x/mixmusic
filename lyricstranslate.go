package main

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// translateLanguages are the languages Settings › Playback offers to
// translate lyrics to, by their codes of ISO 639-1 (639-2 for Cebuano and
// Hawaiian, and Hmong's of 639-3), in the order of their names in English:
// those of Google's translation Unison answers. Unison doesn't document its
// translation, which Google's translation of lyrics makes: on 2026-12-07 it
// answered 109 of the 194 languages of Google's list, and refused the
// others, as those Google added in 2024. TestTranslateLanguagesLive, run by
// hand, asks Unison for each again.
var translateLanguages = []struct {
	code string
	name func() string
}{
	{"af", locales.LyricsLangAfrikaans}, {"sq", locales.LyricsLangAlbanian}, {"am", locales.LyricsLangAmharic},
	{"ar", locales.LyricsLangArabic}, {"hy", locales.LyricsLangArmenian}, {"az", locales.LyricsLangAzerbaijani},
	{"eu", locales.LyricsLangBasque}, {"be", locales.LyricsLangBelarusian}, {"bn", locales.LyricsLangBengali},
	{"bs", locales.LyricsLangBosnian}, {"bg", locales.LyricsLangBulgarian}, {"my", locales.LyricsLangBurmese},
	{"ca", locales.LyricsLangCatalan}, {"ceb", locales.LyricsLangCebuano}, {"zh", locales.LyricsLangChineseSimplified},
	{"zh-Hant", locales.LyricsLangChineseTraditional}, {"co", locales.LyricsLangCorsican},
	{"hr", locales.LyricsLangCroatian}, {"cs", locales.LyricsLangCzech}, {"da", locales.LyricsLangDanish},
	{"nl", locales.LyricsLangDutch}, {"en", locales.LyricsLangEnglish}, {"eo", locales.LyricsLangEsperanto},
	{"et", locales.LyricsLangEstonian}, {"tl", locales.LyricsLangFilipino}, {"fi", locales.LyricsLangFinnish},
	{"fr", locales.LyricsLangFrench}, {"gl", locales.LyricsLangGalician}, {"ka", locales.LyricsLangGeorgian},
	{"de", locales.LyricsLangGerman}, {"el", locales.LyricsLangGreek}, {"gu", locales.LyricsLangGujarati},
	{"ht", locales.LyricsLangHaitianCreole}, {"ha", locales.LyricsLangHausa}, {"haw", locales.LyricsLangHawaiian},
	{"he", locales.LyricsLangHebrew}, {"hi", locales.LyricsLangHindi}, {"hmn", locales.LyricsLangHmong},
	{"hu", locales.LyricsLangHungarian}, {"is", locales.LyricsLangIcelandic}, {"ig", locales.LyricsLangIgbo},
	{"id", locales.LyricsLangIndonesian}, {"ga", locales.LyricsLangIrish}, {"it", locales.LyricsLangItalian},
	{"ja", locales.LyricsLangJapanese}, {"jv", locales.LyricsLangJavanese}, {"kn", locales.LyricsLangKannada},
	{"kk", locales.LyricsLangKazakh}, {"km", locales.LyricsLangKhmer}, {"rw", locales.LyricsLangKinyarwanda},
	{"ko", locales.LyricsLangKorean}, {"ku", locales.LyricsLangKurdish}, {"ky", locales.LyricsLangKyrgyz},
	{"lo", locales.LyricsLangLao}, {"la", locales.LyricsLangLatin}, {"lv", locales.LyricsLangLatvian},
	{"lt", locales.LyricsLangLithuanian}, {"lb", locales.LyricsLangLuxembourgish}, {"mk", locales.LyricsLangMacedonian},
	{"mg", locales.LyricsLangMalagasy}, {"ms", locales.LyricsLangMalay}, {"ml", locales.LyricsLangMalayalam},
	{"mt", locales.LyricsLangMaltese}, {"mi", locales.LyricsLangMaori}, {"mr", locales.LyricsLangMarathi},
	{"mn", locales.LyricsLangMongolian}, {"ne", locales.LyricsLangNepali}, {"no", locales.LyricsLangNorwegian},
	{"ny", locales.LyricsLangNyanja}, {"or", locales.LyricsLangOdia}, {"ps", locales.LyricsLangPashto},
	{"fa", locales.LyricsLangPersian}, {"pl", locales.LyricsLangPolish}, {"pt", locales.LyricsLangPortuguese},
	{"pa", locales.LyricsLangPunjabi}, {"ro", locales.LyricsLangRomanian}, {"ru", locales.LyricsLangRussian},
	{"sm", locales.LyricsLangSamoan}, {"gd", locales.LyricsLangScottishGaelic}, {"sr", locales.LyricsLangSerbian},
	{"sn", locales.LyricsLangShona}, {"sd", locales.LyricsLangSindhi}, {"si", locales.LyricsLangSinhala},
	{"sk", locales.LyricsLangSlovak}, {"sl", locales.LyricsLangSlovenian}, {"so", locales.LyricsLangSomali},
	{"st", locales.LyricsLangSouthernSotho}, {"es", locales.LyricsLangSpanish}, {"su", locales.LyricsLangSundanese},
	{"sw", locales.LyricsLangSwahili}, {"sv", locales.LyricsLangSwedish}, {"tg", locales.LyricsLangTajik},
	{"ta", locales.LyricsLangTamil}, {"tt", locales.LyricsLangTatar}, {"te", locales.LyricsLangTelugu},
	{"th", locales.LyricsLangThai}, {"tr", locales.LyricsLangTurkish}, {"tk", locales.LyricsLangTurkmen},
	{"uk", locales.LyricsLangUkrainian}, {"ur", locales.LyricsLangUrdu}, {"ug", locales.LyricsLangUyghur},
	{"uz", locales.LyricsLangUzbek}, {"vi", locales.LyricsLangVietnamese}, {"cy", locales.LyricsLangWelsh},
	{"fy", locales.LyricsLangWesternFrisian}, {"xh", locales.LyricsLangXhosa}, {"yi", locales.LyricsLangYiddish},
	{"yo", locales.LyricsLangYoruba}, {"zu", locales.LyricsLangZulu},
}

// romanizeNames are the names of the switch that shows lyrics in Latin
// letters, and of its ways, for Japanese (romaji) and for the other languages.
func romanizeNames(romaji bool) [3]string {
	if romaji {
		return [3]string{locales.LyricsRomaji(), locales.LyricsRomajiUnder(), locales.LyricsRomajiOnly()}
	}
	return [3]string{locales.LyricsRomanize(), locales.LyricsRomanizeUnder(), locales.LyricsRomanizeOnly()}
}

// translateTarget is the language lyrics translate to: the one chosen in
// Settings › Playback, else the system's.
func (s *shell) translateTarget() string {
	if s.set.LyricsTranslateTo != "" {
		return s.set.LyricsTranslateTo
	}
	return s.systemLanguage()
}

// systemLanguage is the system's language, asked for once.
func (s *shell) systemLanguage() string {
	ls := &s.lyricsView
	if ls.system == "" {
		ls.system = s.svc.System.Language()
	}
	return ls.system
}

// romanizedFirst are the languages whose lyrics Unison romanizes: Korean,
// Chinese, Russian and Arabic lines came back romanized on 2026-11-02, as
// Google's translation of lyrics romanizes them, and Japanese, Thai,
// Hebrew, Hindi, Greek and Ukrainian ones didn't. MixMusic romanizes all
// of these itself (lyricsromaji.go, lyricsromanize.go): Unison is asked
// only for Arabic's, which are better (unisonFirst), and, for lyrics in
// a script MixMusic doesn't romanize, its switch shows once a translation
// of them brought some Latin letters.
var romanizedFirst = map[string]bool{"ar": true}

// translated is the translation of lyrics, and whether any line of it came
// in Latin letters, found beside the main thread.
type translated struct {
	lyrics.Translation
	romanized bool
}

// lyricsExtra is what the lines of lyrics show besides their words, as
// the user chose for their language: their translation (under, above, or
// on its own), and their words in Latin letters, under them or in their
// place.
type lyricsExtra struct {
	translate     bool
	translateMode string
	embedded      bool
	romanize      string
	// tr is the translation of the lyrics, once it came or embedded in the
	// lyrics themselves; nil while neither shows.
	tr *lyrics.Translation
	// ja is set for lyrics in Japanese, whose words in Latin letters are
	// their romaji, made on the computer: nil until made, with the romaji
	// of the words of each line synced word by word.
	ja          bool
	romaji      []string
	romajiWords [][]string
	// local is the language of lyrics romanized on the computer
	// (lyricsromanize.go), and roman their lines romanized: nil until made.
	local string
	roman *romanizedLines
}

// line returns what line i of the lyrics shows: its words (or translation
// when showing above/only), then those in Latin letters under it, and
// the secondary line below (translation when under, original when above).
func (x lyricsExtra) line(i int, words string) (text, roman, meaning string) {
	orig := words
	latin := ""
	switch {
	case x.embedded && x.tr != nil && i < len(x.tr.Lines) && x.tr.Lines[i].Romanized != "":
		latin = x.tr.Lines[i].Romanized
	case x.ja:
		if x.romaji != nil {
			latin = x.romaji[i]
		}
	case x.local != "":
		// Unison's, where it is better, once it came.
		if x.tr != nil && !x.embedded && unisonFirst[x.local] && i < len(x.tr.Lines) {
			latin = x.tr.Lines[i].Romanized
		}
		if latin == "" && x.roman != nil {
			latin = x.roman.lines[i]
		}
	case x.tr != nil && i < len(x.tr.Lines):
		latin = x.tr.Lines[i].Romanized
	}
	subRoman := ""
	switch {
	case latin == "":
	case x.romanize == settings.RomanizeOnly:
		orig = latin
	case x.romanize == settings.RomanizeUnder:
		subRoman = latin
	}
	if x.translate && x.tr != nil && i < len(x.tr.Lines) {
		if trText := x.tr.Lines[i].Text; trText != "" {
			switch x.translateMode {
			case settings.TranslateAbove:
				return trText, subRoman, orig
			case settings.TranslateOnly:
				return trText, "", ""
			default:
				return orig, subRoman, trText
			}
		}
	}
	return orig, subRoman, ""
}

// embeddedParts reports whether ly already carries a line-aligned embedded
// translation matching target language to, and/or embedded romanization.
func embeddedParts(ly lyrics.Lyrics, to string) (hasTrans, hasRoman bool) {
	if ly.Translation == nil || len(ly.Translation.Lines) != len(ly.Lines) || len(ly.Lines) == 0 {
		return false, false
	}
	matchesTarget := ly.Translation.To == "" || strings.EqualFold(ly.Translation.To, to)
	for _, tl := range ly.Translation.Lines {
		if tl.Romanized != "" {
			hasRoman = true
		}
		if matchesTarget && tl.Text != "" {
			hasTrans = true
		}
	}
	return hasTrans, hasRoman
}

// lyricsChoices shows how lyrics show, above them: synced or as plain
// text, translated, and in Latin letters, each where it can; and, while
// their translation loads or when it fails, says so. It tells what their
// lines show besides their words.
func (s *shell) lyricsChoices(t media.Track, ly lyrics.Lyrics, where string) lyricsExtra {
	return s.lyricsChoicesWith(t, ly, where, lyricsChoiceOptions{})
}

// lyricsChoiceOptions say what lyricsChoicesWith shows. Its zero value
// shows what lyricsChoices does.
type lyricsChoiceOptions struct {
	// quiet tells what the lines show without drawing the switches and the
	// notes above them, as the full-screen lyrics (lyricsstage.go) have
	// none: they show what the user chose in the panel.
	quiet bool
}

// lyricsChoicesWith is lyricsChoices for the options o.
func (s *shell) lyricsChoicesWith(t media.Track, ly lyrics.Lyrics, where string, o lyricsChoiceOptions) lyricsExtra {
	lang, to := ly.Language, s.translateTarget()
	hasEmbeddedTrans, hasEmbeddedRoman := embeddedParts(ly, to)
	// Lyrics of a language MixMusic can't tell may be in another.
	canTranslate := lang != to || hasEmbeddedTrans
	translateOn := false
	if hasEmbeddedTrans {
		translateOn = !s.lyricsView.embeddedOff[t.ID]
	} else if canTranslate {
		translateOn = slices.Contains(s.set.LyricsTranslate, lang)
	}
	tMode := s.set.LyricsTranslateMode
	if tMode == "" {
		tMode = settings.TranslateUnder
	}
	x := lyricsExtra{
		translate:     translateOn,
		translateMode: tMode,
		embedded:      hasEmbeddedTrans || hasEmbeddedRoman,
		ja:            s.japanese(ly),
		local:         s.romanizeLanguage(ly),
	}
	// Lyrics in another script show in Latin letters made on the computer,
	// which asks Unison for nothing: Japanese in romaji, and the others
	// as their scripts are romanized, but Arabic, as Unison has it once it
	// came. Lyrics in a script MixMusic doesn't romanize show as Unison
	// has them, with their translation, if it brought them so.
	romanize := ""
	switch {
	case x.ja || (hasEmbeddedRoman && lang == "ja"):
		romanize = s.set.LyricsRomanize["ja"]
	case x.local != "":
		romanize = s.set.LyricsRomanize[x.local]
	case lyrics.Romanizable(lang) || hasEmbeddedRoman:
		romanize = s.set.LyricsRomanize[lang]
	}
	// A translator a plugin adds, when the user chose it, translates in
	// Unison's place (#678): Unison is asked only for what it alone gives,
	// Arabic's Latin letters.
	by := s.activeTranslator()
	byPlugin := by != "" && x.translate && !hasEmbeddedTrans
	byUnison := x.translate && !byPlugin
	needUnison := (byUnison && !hasEmbeddedTrans) ||
		(!hasEmbeddedRoman && !x.ja && romanize != "" && (x.local == "" && romanizedFirst[lang] || unisonFirst[x.local] && romanizedFirst[x.local]))
	var tr *loaded[translated]
	if hasEmbeddedTrans || (hasEmbeddedRoman && !needUnison) {
		x.tr = ly.Translation
	}
	if needUnison {
		tr = s.translation(t, ly, to, byUnison && !hasEmbeddedTrans)
		if tr.done && tr.err == nil && len(tr.value.Lines) == len(ly.Lines) {
			x.tr = &tr.value.Translation
			x.embedded = false
		}
	}
	var pt *loaded[lyrics.Translation]
	if byPlugin {
		pt = s.pluginTranslation(t, ly, to, by)
		if pt.done && pt.err == nil && len(pt.value.Lines) == len(ly.Lines) {
			x.tr = withRomanized(pt.value, x.tr)
		}
	}
	canRomanize := hasEmbeddedRoman || x.ja || x.local != "" || lyrics.Romanizable(lang) && (romanizedFirst[lang] || x.translate && x.tr != nil && tr != nil && tr.value.romanized)
	if canRomanize {
		x.romanize = romanize
	}
	if !o.quiet {
		s.lyricsSwitches(t, ly, lang, where, canTranslate, canRomanize, hasEmbeddedTrans, &x)
	}
	if x.ja && !hasEmbeddedRoman && x.romanize != "" {
		x.romaji, x.romajiWords = s.lyricsRomaji(t, ly, where, o.quiet)
	}
	if x.local != "" && !hasEmbeddedRoman && x.romanize != "" {
		x.roman = s.lyricsRomanized(t, ly, x.local)
	}
	if o.quiet {
		return x
	}
	if pt != nil {
		s.translatorNote(t, ly, to, by, where, pt)
	}
	if tr == nil {
		return x
	}
	waiting, failed := locales.LyricsRomanizationWaiting(), locales.LyricsRomanizationFailed()
	if byUnison {
		waiting, failed = locales.LyricsTranslationWaiting(), locales.LyricsTranslationFailed()
	}
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case !tr.done && (byUnison || x.roman == nil):
		s.lyricsNote(waiting)
	case tr.err != nil && (byUnison || x.local == ""):
		// One quiet line; the lyrics show all the same.
		k := &s.lk
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		ui.Row().Padding(0, 24, 8).Style(style.Gap(12), style.Align(style.Center), style.NoShrink(true)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(failed).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			if s.link("lyrics-translate-again-"+where, locales.WidgetsTryAgain()) {
				s.svc.Catalog.TranslateAgain()
				s.forget(translationKey(t, translationInto(ly, to, byUnison)))
			}
		})
	}
	return x
}

// translation fetches the translation of a track's lyrics into the
// language to, as translationInto has it.
func (s *shell) translation(t media.Track, ly lyrics.Lyrics, to string, translate bool) *loaded[translated] {
	to = translationInto(ly, to, translate)
	return fetch(s, translationKey(t, to), func(ctx context.Context) (translated, error) {
		tr, err := s.svc.Catalog.TranslateLyrics(ctx, t, ly, to)
		return translated{tr, slices.ContainsFunc(tr.Lines, func(l lyrics.TranslatedLine) bool { return l.Romanized != "" })}, err
	})
}

// activeTranslator is the key of the translator a plugin adds that the user
// chose in Settings › Playback › Lyrics, while its plugin runs; "" for
// Unison, which translates as long as no such translator is chosen.
func (s *shell) activeTranslator() string {
	if key := s.set.LyricsTranslator; key != "" && s.svc.Catalog.LyricsTranslatorName(key) != "" {
		return key
	}
	return ""
}

// pluginTranslation fetches the translation of a track's lyrics into the
// language to by the translator by a plugin adds.
func (s *shell) pluginTranslation(t media.Track, ly lyrics.Lyrics, to, by string) *loaded[lyrics.Translation] {
	return fetch(s, pluginTranslationKey(t, to, by), func(ctx context.Context) (lyrics.Translation, error) {
		return s.svc.Catalog.TranslateLyricsBy(ctx, t, ly, to, by)
	})
}

// pluginTranslationKey is the key pluginTranslation fetches under.
func pluginTranslationKey(t media.Track, to, by string) string {
	return translationKey(t, to) + ":" + by
}

// withRomanized is the translation tr of lyrics with the lines in Latin
// letters of other, where it has them: a plugin's translator gives none, and
// Unison's, or those the lyrics came with, do.
func withRomanized(tr lyrics.Translation, other *lyrics.Translation) *lyrics.Translation {
	if other == nil || len(other.Lines) != len(tr.Lines) {
		return &tr
	}
	tr.Lines = slices.Clone(tr.Lines)
	for i := range tr.Lines {
		tr.Lines[i].Romanized = other.Lines[i].Romanized
	}
	return &tr
}

// translatorNote says above the lyrics that the translator by a plugin adds
// translates them, while it does, and, once it failed, why, naming it, with
// a link to try again.
func (s *shell) translatorNote(t media.Track, ly lyrics.Lyrics, to, by, where string, pt *loaded[lyrics.Translation]) {
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case !pt.done:
		s.lyricsNote(locales.LyricsTranslatorWaiting(s.svc.Catalog.LyricsTranslatorName(by)))
	case pt.err != nil:
		k := &s.lk
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		ui.Row().Padding(0, 24, 8).Style(style.Gap(12), style.Align(style.Center), style.NoShrink(true)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(pt.err.Error()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			if s.link("lyrics-translator-again-"+where, locales.WidgetsTryAgain()) {
				s.forget(pluginTranslationKey(t, to, by))
			}
		})
	}
}

// translationInto is the language to ask a translation of lyrics into,
// for their translation into to: to, but, for their romanization alone,
// translate false, English when to is their own language, as Unison
// translates nothing into the language lyrics are in.
func translationInto(ly lyrics.Lyrics, to string, translate bool) string {
	if !translate && ly.Language == to {
		return "en"
	}
	return to
}

// translationKey is the key translation fetches the translation of a
// track's lyrics into the language into under.
func translationKey(t media.Track, into string) string {
	return "lyrics-translation:" + lyricsTrackKey(t) + ":" + into
}

// lyricsSwitches shows the choices above the lyrics ly of t, in the
// language lang: synced or as plain text, when they are synced; their
// source (lyricspick.go); translated, when they can be; and in Latin
// letters, under each line or in its place, when they can be. It changes
// x as the user chooses.
func (s *shell) lyricsSwitches(t media.Track, ly lyrics.Lyrics, lang, where string, canTranslate, canRomanize, hasEmbeddedTrans bool, x *lyricsExtra) {
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	ui.Row().Padding(0, 24, 8).Style(style.GapX(16), style.GapY(8), style.Wrap(true), style.Align(style.Center), style.NoShrink(true)).Children(func() {
		if ly.Synced {
			mode := 0
			if s.set.LyricsPlain {
				mode = 1
			}
			if s.segmented("lyrics-mode-"+where, locales.LyricsShowAs(), &mode, locales.LyricsSynced(), locales.LyricsPlainText()) {
				s.set.LyricsPlain = mode == 1
				s.save()
			}
			s.songTiming(ly, where)
		}
		s.lyricsSourceButton(t, &ly, where)
		if canTranslate {
			tip := locales.LyricsTranslateTip()
			switch by := s.activeTranslator(); {
			case hasEmbeddedTrans:
				tip = locales.LyricsTranslateEmbeddedTip()
			case by != "":
				tip = locales.LyricsTranslatorTip(s.svc.Catalog.LyricsTranslatorName(by))
			}
			ui.Row().Style(style.Gap(12), style.Align(style.Center), style.NoShrink(true)).Children(func() {
				on := x.translate
				if s.lyricsSwitch("lyrics-translate-"+where, locales.LyricsTranslate(), locales.LyricsTranslateLyrics(), tip, &on) {
					x.translate = on
					if hasEmbeddedTrans {
						if s.lyricsView.embeddedOff == nil {
							s.lyricsView.embeddedOff = map[string]bool{}
						}
						if on {
							delete(s.lyricsView.embeddedOff, t.ID)
						} else {
							s.lyricsView.embeddedOff[t.ID] = true
						}
					} else {
						s.set.LyricsTranslate = slices.DeleteFunc(slices.Clone(s.set.LyricsTranslate), func(l string) bool { return l == lang })
						if on {
							s.set.LyricsTranslate = append(s.set.LyricsTranslate, lang)
						}
						s.save()
					}
				}
				if !x.translate {
					return
				}
				tMode := 0
				switch x.translateMode {
				case settings.TranslateAbove:
					tMode = 1
				case settings.TranslateOnly:
					tMode = 2
				}
				if s.segmented("lyrics-translate-mode-"+where, locales.LyricsTranslateHow(), &tMode,
					locales.LyricsTranslateUnder(), locales.LyricsTranslateAbove(), locales.LyricsTranslateOnly()) {
					switch tMode {
					case 1:
						x.translateMode = settings.TranslateAbove
					case 2:
						x.translateMode = settings.TranslateOnly
					default:
						x.translateMode = settings.TranslateUnder
					}
					s.set.LyricsTranslateMode = x.translateMode
					s.save()
				}
			})
		}
		if !canRomanize {
			return
		}
		// The switch and its ways go on one line. Japanese is romaji, kept
		// as "ja" though MixMusic couldn't tell the lyrics' language.
		ui.Row().Style(style.Gap(16), style.Align(style.Center), style.NoShrink(true)).Children(func() {
			as, tip := lang, locales.LyricsRomanizeTip()
			switch {
			case x.ja:
				as, tip = "ja", deviceWords(locales.LyricsRomajiTip, locales.LyricsRomajiTipDevice)
			case unisonFirst[x.local]:
				as, tip = x.local, deviceWords(locales.LyricsUnisonFirstTip, locales.LyricsUnisonFirstTipDevice)
			case x.local != "":
				as, tip = x.local, deviceWords(locales.LyricsLocalTip, locales.LyricsLocalTipDevice)
			}
			names := romanizeNames(as == "ja")
			on := x.romanize != ""
			if s.lyricsSwitch("lyrics-romanize-"+where, names[0], locales.LyricsShowInLatin(), tip, &on) {
				x.romanize = ""
				if on {
					x.romanize = settings.RomanizeUnder
				}
				s.setRomanize(as, x.romanize)
			}
			if x.romanize == "" {
				return
			}
			mode := 0
			if x.romanize == settings.RomanizeOnly {
				mode = 1
			}
			if s.segmented("lyrics-romanize-mode-"+where, locales.LyricsShowInLatin(), &mode, names[1], names[2]) {
				x.romanize = settings.RomanizeUnder
				if mode == 1 {
					x.romanize = settings.RomanizeOnly
				}
				s.setRomanize(as, x.romanize)
			}
		})
	})
}

// lyricsSwitch is a switch above the lyrics with its label, and tip,
// which tells what it does: it tells whether the user flipped it.
func (s *shell) lyricsSwitch(key, label, name, tip string, on *bool) bool {
	changed := false
	ui.Row().Style(style.Gap(8), style.Align(style.Center), style.NoShrink(true)).Children(func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		changed = s.switchOf(on).Label(name).Tooltip(tip).Changed()
		// TODO(mygo 1.0): .FontSize(s.lk.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(s.lk.sentence(label)).Style(style.FontSize(s.lk.smallSize()))
	})
	return changed
}

// setRomanize shows the lyrics of the language lang in Latin letters as
// how says, or as they are written when how is "".
func (s *shell) setRomanize(lang, how string) {
	m := maps.Clone(s.set.LyricsRomanize)
	if m == nil {
		m = map[string]string{}
	}
	if how == "" {
		delete(m, lang)
	} else {
		m[lang] = how
	}
	s.set.LyricsRomanize = m
	s.save()
}

func (s *shell) lyricsNote(text string) {
	// TODO(mygo 1.0): .FontSize(s.lk.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(s.lk.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	ui.Text(text).Style(style.FontSize(s.lk.smallSize()), style.TextColor(s.lk.muted), style.NoShrink(true)).Padding(0, 24, 8)
}

// translateOptions are the choices of "Translate lyrics to", the system's
// language first. They are built on each frame: the language may change.
func (s *shell) translateOptions() []string {
	system := s.systemLanguage()
	for _, l := range translateLanguages {
		if l.code == system {
			system = l.name()
		}
	}
	options := []string{locales.LyricsSettingsSystemLanguage(system)}
	for _, l := range translateLanguages {
		options = append(options, l.name())
	}
	return options
}

// lyricsRows are the rows of Settings › Playback › Lyrics after
// Translate lyrics to, which register from their features' files.
const lyricsRows = "playback › Lyrics"

func init() { addSettings("playback", 60, (*shell).lyricsSettings) }

// lyricsSettings chooses the language lyrics translate to, and shows the
// other rows of the lyrics.
func (s *shell) lyricsSettings() {
	s.group(locales.LyricsSettingsGroup(), func() {
		s.row(locales.LyricsSettingsTranslate(), deviceWords(locales.LyricsSettingsDesc, locales.LyricsSettingsDescDevice), func() {
			options := s.translateOptions()
			chosen := options[0]
			for i, l := range translateLanguages {
				if l.code == s.set.LyricsTranslateTo {
					chosen = options[i+1]
				}
			}
			// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.selectOf(&chosen, options).Style(style.Width(220)).Label(locales.LyricsSettingsTranslate()).Changed() {
				s.set.LyricsTranslateTo = ""
				if i := slices.Index(options, chosen); i > 0 {
					s.set.LyricsTranslateTo = translateLanguages[i-1].code
				}
				s.save()
			}
		})
		s.settingsOf(lyricsRows)
	})
}
