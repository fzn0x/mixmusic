package main

import (
	"cmp"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// A line's menu copies the line, or all of the lyrics (#1482), by
// right-click, or a finger that rests on the line, wherever lyricsBody shows
// them: the lyrics panel, the now playing page, a phone's sheet, the
// full-screen player and the full-screen lyrics. The words are those the
// lines show, as on Share lines' card: in Latin letters, or translated, where
// these show in the line's place, and without those shown under it.

// lyricsCopyItems fills the menu of line i of the lyrics ly, which show with
// x. A line without words, as a break, has only Copy lyrics.
func (s *shell) lyricsCopyItems(m *ui.Menu, ly lyrics.Lyrics, x lyricsExtra, i int) {
	line := shownWords(ly, x, i)
	s.menuHead(m, cmp.Or(line, "♪"), "")
	copies := func(label, text, copied string) {
		m.Item(label).OnClick(func() {
			copyText(withLyricsCredit(text, ly))
			s.tell(notice(copied))
		})
	}
	if line != "" {
		copies(locales.LyricsCopyLine(), line, locales.LyricsCopyLineCopied())
	}
	if all := lyricsText(ly, x); all != "" {
		copies(locales.LyricsCopyAll(), all, locales.LyricsCopyAllCopied())
	}
}

// shownWords are the words line i of ly shows, with its background vocals;
// "" for a line without any, which may show notes.
func shownWords(ly lyrics.Lyrics, x lyricsExtra, i int) string {
	text, _, _ := x.line(i, ly.Lines[i].Text)
	if app.Wordless(text) {
		return ""
	}
	return strings.TrimSpace(text)
}

// lyricsText are the words of all lines of ly, a line each, with one empty
// line wherever lines without words part them.
func lyricsText(ly lyrics.Lyrics, x lyricsExtra) string {
	var b strings.Builder
	parted := false
	for i := range ly.Lines {
		text := shownWords(ly, x, i)
		if text == "" {
			parted = b.Len() > 0
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		if parted {
			b.WriteByte('\n')
		}
		b.WriteString(text)
		parted = false
	}
	return b.String()
}

// withLyricsCredit is text, words of the lyrics ly, followed by where they
// come from and who gave them, with their addresses, if their source asks to
// be credited with the words (lyrics.AsksCredit).
func withLyricsCredit(text string, ly lyrics.Lyrics) string {
	if !ly.AsksCredit() || ly.Source == "" {
		return text
	}
	at := func(name, url string) string {
		if url == "" {
			return name
		}
		return name + " (" + url + ")"
	}
	source := at(lyricsSourceName(ly.Source), ly.SourceURL)
	if ly.By == "" {
		return text + "\n\n" + locales.LyricsShareCredit(source)
	}
	return text + "\n\n" + locales.LyricsShareCreditBy(source, at(ly.By, ly.ByURL))
}
