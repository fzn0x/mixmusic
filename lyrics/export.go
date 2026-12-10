package lyrics

import (
	"slices"
	"strings"
)

// Lyrics in files (#679): an exported copy carries the lyrics of its song
// in its tags, and, when asked, in a .lrc file beside it. The tags hold
// clean lines, as TagText gives them; the file holds the words' times too,
// as FileLRC gives them. Neither holds an embedded translation or
// romanization.

// HasText reports whether the lyrics have a line with words in it: those
// of an instrumental, or of lines all blank, have none to write.
func (l Lyrics) HasText() bool {
	return !l.Instrumental && slices.ContainsFunc(l.Lines, func(line Line) bool {
		return strings.TrimSpace(line.Text) != ""
	})
}

// Span is a stretch of the track, from FromMs to ToMs, in milliseconds
// from its start.
type Span struct{ FromMs, ToMs int }

// Without returns the lyrics of a copy of the track that leaves the spans
// out: synchronized lines that start inside a span are left out, and the
// times after it move earlier by what the spans before them leave out.
// Plain lyrics have no times: they stay as they are.
func (l Lyrics) Without(spans []Span) Lyrics {
	spans = joined(spans)
	if !l.Synced || len(spans) == 0 {
		return l
	}
	inside := func(ms int) bool {
		return slices.ContainsFunc(spans, func(s Span) bool { return ms >= s.FromMs && ms < s.ToMs })
	}
	earlier := func(ms int) int {
		for _, s := range spans {
			ms -= max(0, min(ms, s.ToMs)-s.FromMs)
		}
		return ms
	}
	moved := func(words []Word) []Word {
		if words == nil {
			return nil
		}
		out := make([]Word, len(words))
		for i, w := range words {
			out[i] = Word{Text: w.Text, StartMs: earlier(w.StartMs), EndMs: earlier(w.EndMs)}
		}
		return out
	}
	total := len(l.Lines)
	var kept []int
	lines := make([]Line, 0, len(l.Lines))
	for i, line := range l.Lines {
		if inside(line.TimeMs) {
			continue
		}
		kept = append(kept, i)
		line.TimeMs = earlier(line.TimeMs)
		line.Words = moved(line.Words)
		if line.Background != nil {
			bg := make([]Vocal, len(line.Background))
			for j, v := range line.Background {
				bg[j] = Vocal{Text: v.Text, Words: moved(v.Words)}
			}
			line.Background = bg
		}
		lines = append(lines, line)
	}
	l.Lines = lines
	// A translation stays paired with its lines, line for line.
	if tr := l.Translation; tr != nil && len(tr.Lines) == total {
		cut := *tr
		cut.Lines = make([]TranslatedLine, len(kept))
		for j, i := range kept {
			cut.Lines[j] = tr.Lines[i]
		}
		l.Translation = &cut
	}
	return l
}

// joined returns the spans in order, those that overlap or touch joined,
// and those with nothing in them left out.
func joined(spans []Span) []Span {
	spans = slices.DeleteFunc(slices.Clone(spans), func(s Span) bool { return s.ToMs <= max(s.FromMs, 0) })
	slices.SortFunc(spans, func(a, b Span) int { return a.FromMs - b.FromMs })
	var out []Span
	for _, s := range spans {
		s.FromMs = max(s.FromMs, 0)
		if n := len(out); n > 0 && s.FromMs <= out[n-1].ToMs {
			out[n-1].ToMs = max(out[n-1].ToMs, s.ToMs)
			continue
		}
		out = append(out, s)
	}
	return out
}

// TagText returns the lyrics as a tag holds them in text: synchronized
// lyrics as LRC, each line after its time, "[mm:ss.xx]", without their
// words' times, so that tag readers show clean lines; plain lyrics a line
// each. It is "" for lyrics with no words.
func (l Lyrics) TagText() string { return l.text(false) }

// PlainText returns the lyrics' lines as plain text, a line each, without
// times.
func (l Lyrics) PlainText() string {
	if !l.HasText() {
		return ""
	}
	return l.Untimed().text(false)
}

// FileLRC returns the lyrics as the text of a .lrc file: synchronized
// lyrics as LRC, the words of a line timed word by word after their
// stamps, as enhanced LRC has them; plain lyrics a line each. It is "" for
// lyrics with no words.
func (l Lyrics) FileLRC() string { return l.text(true) }

// text writes the lines, with the words' times when words is set, a line
// each, the blank lines at the ends of plain lyrics left out.
func (l Lyrics) text(words bool) string {
	if !l.HasText() {
		return ""
	}
	lines := l.Lines
	if !l.Synced {
		for len(lines) > 0 && strings.TrimSpace(lines[0].Text) == "" {
			lines = lines[1:]
		}
		for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1].Text) == "" {
			lines = lines[:len(lines)-1]
		}
	}
	var b strings.Builder
	for _, line := range lines {
		text := line.Text
		if words {
			text = stampedWords(line)
		}
		if l.Synced {
			b.WriteString("[" + lrcStamp(line.TimeMs) + "]")
		}
		b.WriteString(oneLine(text))
		b.WriteByte('\n')
	}
	return b.String()
}

// oneLine is s with its line breaks as spaces.
func oneLine(s string) string {
	return strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ").Replace(s)
}
