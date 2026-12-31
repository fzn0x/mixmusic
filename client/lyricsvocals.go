package main

import (
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/lyrics"
)

// Background vocals (#604), which TTML marks with the role x-bg, show as a
// row of their own under their line in the panel, on the now playing page
// and in the full-screen lyrics: muted, at vocalScale of the line's size,
// lit word by word as their own times say. The mini player, the notch
// player and the cards of Share lines keep them in the line, in
// parentheses, as the line's text has them.

// vocalScale is the size of background vocals' row, against their line's.
const vocalScale = 0.75

// lineVocal is the background vocals of a line, shown as a row of their
// own: the text of each, one after another, and their words, with their
// times.
type lineVocal struct {
	text  string
	words []lyrics.Word
}

// leadOf splits line, which shows text, into its lead and its background
// vocals, when it shows its own words and has vocals: words, the line's
// words lit as they're sung, lose the vocals' too. The vocals are nil when
// the line isn't split, as one shown in Latin letters or translated in its
// place, whose vocals stay in it.
func leadOf(line lyrics.Line, text string, words []lyrics.Word) (string, []lyrics.Word, *lineVocal) {
	if text != line.Text || len(line.Background) == 0 {
		return text, words, nil
	}
	lead, leadWords := line.Lead()
	if lead == "" || lead == line.Text {
		return text, words, nil
	}
	v := &lineVocal{}
	parts := make([]string, len(line.Background))
	for i, b := range line.Background {
		parts[i] = b.Text
		v.words = append(v.words, b.Words...)
	}
	v.text = strings.Join(parts, " ")
	if words != nil {
		words = leadWords
	}
	return lead, words, v
}

// vocalRow shows a line's background vocals under it, at vocalScale of
// its size, in dim, lined up on its side: the words of those of the line
// sung now (lit) light in lit as they're sung, by the lyrics' time, which
// shift moves, and move as motion says, as the line's own words.
func (s *shell) vocalRow(v *lineVocal, size float32, lit bool, litInk, dim style.Color, family string, shift time.Duration, side style.Alignment, motion wordMotion) ui.Element {
	size *= vocalScale
	e := textAlign(ui.Text(v.text).Style(style.Font(family), style.FontSize(size), style.TextColor(dim)), v.text, side)
	if !lit || len(v.words) == 0 {
		return e
	}
	return s.sungTextWith(e, v.text, ui.Font{Family: family, Size: size, Weight: 400}, litInk, dim, v.words, 0, 0, sungOptions{shift: shift, look: sungLook{align: ownSide(v.text, side)}, motion: motion})
}
