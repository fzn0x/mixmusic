package lyrics

import (
	"net/url"
	"slices"
	"strings"
)

// Checked returns lyrics that come from outside MixMusic, as a plugin's
// source of lyrics gives them (#636), held to what MixMusic's own sources
// give, and credited to source. Their lines' text loses the spaces around
// it. Synced, their lines go in the order of their times, none before 0,
// and they stay synced only when they can be followed in time (Timed,
// #277). A line's words stay timed only when its text holds them, each the
// first found after the word before, none ending before it starts: else
// the line lights as a whole. A translation stays when it has a line for
// each of theirs. The addresses that credit them stay when they are of the
// web. ok is false for lyrics of no words, but for those of an
// instrumental track.
func Checked(l Lyrics, source string) (Lyrics, bool) {
	out := Lyrics{Source: source, Language: strings.TrimSpace(l.Language), SourceURL: webURL(l.SourceURL),
		By: strings.TrimSpace(l.By), ByURL: webURL(l.ByURL)}
	if l.Instrumental {
		out.Instrumental, out.Lines = true, []Line{}
		return out, true
	}
	type numbered struct {
		line Line
		tr   *TranslatedLine
	}
	tr := l.Translation
	if tr != nil && len(tr.Lines) != len(l.Lines) {
		tr = nil
	}
	lines := make([]numbered, len(l.Lines))
	worded := false
	for i, line := range l.Lines {
		n := numbered{line: Line{Text: strings.TrimSpace(line.Text)}}
		if l.Synced {
			n.line.TimeMs = max(line.TimeMs, 0)
			n.line.Words = checkedWords(n.line.Text, line.Words)
		}
		if tr != nil {
			n.tr = &tr.Lines[i]
		}
		worded = worded || n.line.Text != ""
		lines[i] = n
	}
	if !worded {
		return Lyrics{}, false
	}
	slices.SortStableFunc(lines, func(a, b numbered) int { return a.line.TimeMs - b.line.TimeMs })
	sorted := make([]Line, len(lines))
	for i, n := range lines {
		sorted[i] = n.line
	}
	out.Lines = sorted
	if l.Synced {
		timed := Timed(sorted, source)
		out.Synced, out.Lines = timed.Synced, timed.Lines
	}
	if tr != nil {
		t := &Translation{From: strings.TrimSpace(tr.From), To: strings.TrimSpace(tr.To), Lines: make([]TranslatedLine, len(lines))}
		for i, n := range lines {
			t.Lines[i] = *n.tr
		}
		out.Translation = t
	}
	return out, true
}

// checkedWords returns the words of a line of text, as Checked keeps them:
// nil when text doesn't hold them in their order, or one ends before it
// starts, or starts before 0.
func checkedWords(text string, words []Word) []Word {
	if len(words) == 0 {
		return nil
	}
	out := make([]Word, 0, len(words))
	for _, w := range words {
		if w.Text == "" || w.StartMs < 0 || w.EndMs < w.StartMs {
			return nil
		}
		out = append(out, w)
	}
	if !wordsIn(text, out) {
		return nil
	}
	return out
}

// webURL is address when it is of the web, http or https; else "".
func webURL(address string) string {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	return u.String()
}
