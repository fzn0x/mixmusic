package main

// Who translates lyrics, in Settings › Playback › Lyrics (#678): Unison, or
// a translator a plugin adds (api.lyrics.addTranslator), named with its
// plugin. The row shows only while a plugin has added one: until then,
// nothing is asked of any plugin and Unison translates as it always did.

import (
	"slices"

	"github.com/egoist/mygo/style"

	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(lyricsRows, 5, (*shell).lyricsTranslatorRow) }

// lyricsTranslatorRow chooses who translates the lyrics.
func (s *shell) lyricsTranslatorRow() {
	translators := s.svc.Catalog.LyricsTranslators()
	if len(translators) == 0 {
		return
	}
	s.row(locales.LyricsTranslatorRow(), locales.LyricsTranslatorRowDescription(), func() {
		options := []string{"Unison"}
		chosen := options[0]
		for _, t := range translators {
			options = append(options, t.Name)
			if t.Key == s.set.LyricsTranslator {
				chosen = t.Name
			}
		}
		// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.selectOf(&chosen, options).Style(style.Width(220)).Label(locales.LyricsTranslatorRow()).Changed() {
			s.set.LyricsTranslator = ""
			if i := slices.Index(options, chosen); i > 0 {
				s.set.LyricsTranslator = translators[i-1].Key
			}
			s.save()
		}
	}, "translation", "plugin", "deepl", "ai")
}
