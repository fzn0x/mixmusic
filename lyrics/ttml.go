package lyrics

import (
	"cmp"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
)

// ParseTTML reads lyrics in TTML, the timed text XML that lyrics
// synchronized word by word, or line by line, come in. Each paragraph
// (<p>) is a line, sung at its begin time; the words of a line synced word
// by word, its spans with times, are read as its text and as its Words.
// Background vocals (spans of the role x-bg) follow the line's words, in
// parentheses, and are its Background too. The singer of each line, its
// agent, is its Singer, in lyrics sung by more than one, whose Singers
// are the agents the lyrics name.
//
// As ParseLRC, it leaves out lines without times in lyrics that have some.
// Lyrics without any times are plain. The Source of the lyrics is left
// for the caller to set.
func ParseTTML(ttml string) (Lyrics, error) {
	d := xml.NewDecoder(strings.NewReader(ttml))
	// Lyrics are typed by people: an ampersand or an entity of HTML, as
	// &nbsp;, shouldn't lose the whole song.
	d.Strict = false
	d.AutoClose = xml.HTMLAutoClose
	d.Entity = xml.HTMLEntity

	var (
		timed, untimed []Line
		in             bool // in a paragraph
		begin          string
		end            int // the paragraph's, -1 when it doesn't tell
		text, bg       lineText
		words          wordTimes
		// vocals are the paragraph's background vocals, as its text has
		// them, and agent its singer.
		vocals []lineText
		agent  string
		// singers are the agents the lyrics name, agentIn tells that one
		// is read, and named the one whose name is, -1 outside of one;
		// divAgent is the singer of the division read, which its
		// paragraphs take when they name none.
		singers  []Singer
		agentIn  bool
		named    = -1
		divAgent string
		// skip is the depth of an element whose text isn't sung, as a
		// translation, and bgAt the depth of a background vocal, 0
		// outside of them; depth counts the elements open in the
		// paragraph.
		depth, skip, bgAt int
	)
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return Lyrics{}, fmt.Errorf("lyrics: reading TTML: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if !in {
				switch t.Name.Local {
				case "agent":
					singers = append(singers, Singer{ID: attr(t, "id"), Kind: attr(t, "type")})
					agentIn = true
				case "name":
					if agentIn {
						named = len(singers) - 1
					}
				case "div":
					divAgent = attr(t, "agent")
				}
				if t.Name.Local == "p" {
					in, depth, skip, bgAt = true, 0, 0, 0
					agent, vocals = cmp.Or(attr(t, "agent"), divAgent), nil
					begin = attr(t, "begin")
					ms, ok := clockTime(begin)
					if !ok {
						ms = -1
					}
					end = endOf(t, ms)
					text.reset()
					bg.reset()
					words.reset()
				}
				continue
			}
			depth++
			words.enter(t)
			switch role := attr(t, "role"); {
			case skip > 0:
				continue
			case t.Name.Local == "metadata" || unsung[role]:
				skip = depth
				continue
			case role == "x-bg" && bgAt == 0:
				bgAt = depth
				bg.reset()
			case t.Name.Local == "br":
				write(&text, &bg, bgAt, " ", words.at())
			}
			// A paragraph without a time of its own is sung at its
			// first word's.
			if begin == "" {
				begin = attr(t, "begin")
			}
		case xml.EndElement:
			if !in {
				switch t.Name.Local {
				case "name":
					named = -1
				case "agent":
					agentIn, named = false, -1
				case "div":
					divAgent = ""
				}
				continue
			}
			if depth == 0 { // the paragraph's own end
				in = false
				said := text.collapsed()
				line := Line{Text: string(said.runes), Singer: agent}
				ms, ok := clockTime(begin)
				if !ok {
					untimed = append(untimed, line)
					continue
				}
				line.TimeMs = ms
				line.Words = words.words(said, end)
				for _, v := range vocals {
					line.Background = append(line.Background, Vocal{Text: string(v.runes), Words: words.words(v, end)})
				}
				timed = append(timed, line)
				continue
			}
			switch depth {
			case skip:
				skip = 0
			case bgAt:
				bgAt = 0
				if vocal := bg.collapsed(); len(vocal.runes) > 0 {
					p := vocal.parenthesized()
					text.write(" ", -1)
					text.add(p)
					vocals = append(vocals, p)
				}
			}
			words.leave()
			depth--
		case xml.CharData:
			switch {
			case in && skip == 0:
				write(&text, &bg, bgAt, string(t), words.at())
			case !in && named >= 0:
				singers[named].Name += strings.TrimSpace(string(t))
			}
		}
	}
	if len(timed) > 0 {
		slices.SortStableFunc(timed, func(a, b Line) int { return a.TimeMs - b.TimeMs })
		l := timedLyrics(timed, "")
		l.Singers = sungBy(l.Lines, singers)
		return l, nil
	}
	if untimed == nil {
		untimed = []Line{}
	}
	return Lyrics{Lines: untimed, Singers: sungBy(untimed, singers)}, nil
}

// sungBy returns the singers of lines sung by more than one: those the
// lyrics name, declared, in their order, then those only lines name, in
// the order they first sing. Lines all sung by one, or by none named, have
// nobody's: their Singer is cleared, and sungBy returns nil.
func sungBy(lines []Line, declared []Singer) []Singer {
	var ids []string
	for _, l := range lines {
		if l.Singer != "" && !slices.Contains(ids, l.Singer) {
			ids = append(ids, l.Singer)
		}
	}
	if len(ids) < 2 {
		for i := range lines {
			lines[i].Singer = ""
		}
		return nil
	}
	var out []Singer
	for _, s := range declared {
		if s.ID != "" && slices.Contains(ids, s.ID) && !slices.ContainsFunc(out, func(o Singer) bool { return o.ID == s.ID }) {
			out = append(out, s)
		}
	}
	for _, id := range ids {
		if !slices.ContainsFunc(out, func(o Singer) bool { return o.ID == id }) {
			out = append(out, Singer{ID: id})
		}
	}
	return out
}

// unsung are the roles of spans that hold what isn't sung, as the
// translation or the romanization of a line.
var unsung = map[string]bool{"x-translation": true, "x-roman": true, "x-transliteration": true}

// write adds s, of the word owner, to the line's text, or to its
// background vocal when in one.
func write(text, bg *lineText, bgAt int, s string, owner int) {
	if bgAt > 0 {
		bg.write(s, owner)
	} else {
		text.write(s, owner)
	}
}

// attr returns the attribute of e named local, in any namespace.
func attr(e xml.StartElement, local string) string {
	for _, a := range e.Attr {
		if a.Name.Local == local {
			return a.Value
		}
	}
	return ""
}

// clockTime reads a time of TTML in milliseconds: a clock time, as
// "1:02.5" or "00:01:02.500", or an offset with its unit, as "62.5s",
// "62500ms", "1.5m" or "1h". A number without a unit is in seconds.
func clockTime(s string) (int, bool) {
	s = strings.TrimSpace(s)
	if strings.Contains(s, ":") {
		parts := strings.Split(s, ":")
		if len(parts) > 3 {
			return 0, false // frames, which need the frame rate
		}
		secs := 0.0
		for i, p := range parts {
			n, ok := number(p)
			// Only the seconds have a fraction.
			if !ok || i < len(parts)-1 && strings.Contains(p, ".") {
				return 0, false
			}
			secs = secs*60 + n
		}
		return millis(secs * 1000)
	}
	unit := 1000.0
	for _, u := range []struct {
		suffix string
		ms     float64
	}{{"ms", 1}, {"s", 1000}, {"m", 60_000}, {"h", 3_600_000}} {
		if rest, ok := strings.CutSuffix(s, u.suffix); ok {
			s, unit = rest, u.ms
			break
		}
	}
	n, ok := number(s)
	if !ok {
		return 0, false
	}
	return millis(n * unit)
}

// number reads a number of a time: decimal digits, with a fraction.
func number(s string) (float64, bool) {
	if s == "" || strings.Trim(s, "0123456789.") != "" {
		return 0, false
	}
	n, err := strconv.ParseFloat(s, 64)
	return n, err == nil
}

// millis rounds ms to an int, refusing times past a day, which no song
// lasts.
func millis(ms float64) (int, bool) {
	if ms > 24*3_600_000 {
		return 0, false
	}
	return int(math.Round(ms)), true
}
