package main

// Find in the lyrics (#603). A search button in the lyrics panel's head,
// beside Close, and beside Share lines on the now playing page, opens a box
// above the lyrics, with the focus; the palette's Find in the lyrics opens
// it too, with no keys of its own: Ctrl+F stays the music search. A line
// matches when its words as written, or as they show in Latin letters or
// translated, hold what is typed, as lyricsFold reads both. The lines found
// show tinted, the current one more, and no line dims; while the box holds
// text, synced lyrics stop following the song, so that the line found stays
// in view. Up and Down step through the lines found, and wrap. Enter plays
// the song from the current one, as a click on it does, or chooses it while
// lines are chosen to share; lyrics shown without times only scroll to it.
// Escape clears the box, then closes it. The full-screen lyrics, the mini
// player and the notch have no box.

import (
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/text/unicode/norm"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// lyricsFind is the box that finds lines of a lyrics view by their words.
// Its signals, which the lyrics follow, are made as it is first asked for
// (ready).
type lyricsFind struct {
	// open is set while the box shows, and focus has it take the focus once
	// it does.
	open  *ui.Signal[bool]
	focus bool
	query *ui.Signal[string]
	// steps counts the steps to another line found, and the lines chosen
	// from the box, which the lyrics are made again for.
	steps *ui.Signal[int]
	// matches are the lines that hold the words typed, as worked out for
	// key, in order, and at which of them is the current one (current).
	key     lyricsFindKey
	matches []int
	at      int
	// moved has the lyrics scroll the current line found into view, and
	// stepped has screen readers hear it, after a step to it.
	moved, stepped bool
	// finding is whether the box held text as the lyrics were made last:
	// once it doesn't, synced lyrics follow the song again.
	finding bool
	// typed is the text the box held as the lyrics were made last, which
	// changed at typedAt, and told the text whose count screen readers
	// heard.
	typed   string
	typedAt time.Time
	told    string
}

// ready makes the box's signals, once.
func (f *lyricsFind) ready() {
	if f.open == nil {
		f.open, f.query, f.steps = ui.NewSignal(false), ui.NewSignal(""), ui.NewSignal(0)
	}
}

// show opens the box, which takes the focus: made again for it, if it
// shows already.
func (f *lyricsFind) show() {
	f.ready()
	f.focus = true
	if f.open.Peek() {
		f.remake()
		return
	}
	f.open.Set(true)
}

// remake has the lyrics made again, with the box, for a step to another
// line found.
func (f *lyricsFind) remake() { f.steps.Set(f.steps.Peek() + 1) }

// lyricsFindKey is what the lines found are worked out from: the text
// typed, the lyrics, and what their lines show besides their words. The
// lyrics and what they show are kept as they came: the same lyrics are the
// same lines.
type lyricsFindKey struct {
	query, track  string
	lines         *lyrics.Line
	n             int
	translate     bool
	translateMode string
	romanize      string
	tr            *lyrics.Translation
	romaji        *string
	roman         *romanizedLines
}

// findKeyOf is the key of the lines found of the lyrics ly of track, which
// show what x says besides their words, for the text query.
func findKeyOf(query, track string, ly lyrics.Lyrics, x lyricsExtra) lyricsFindKey {
	k := lyricsFindKey{query: query, track: track, n: len(ly.Lines), translate: x.translate, translateMode: x.translateMode, romanize: x.romanize, tr: x.tr, roman: x.roman}
	if len(ly.Lines) > 0 {
		k.lines = &ly.Lines[0]
	}
	if len(x.romaji) > 0 {
		k.romaji = &x.romaji[0]
	}
	return k
}

// lyricsFindOf is the box of the lyrics view where: the panel's, the now
// playing page's, or the phone's now playing sheet's.
func (s *shell) lyricsFindOf(where string) *lyricsFind {
	f := &s.lyricsView.panel.find
	switch where {
	case "page":
		f = &s.lyricsView.page.find
	case "sheet":
		f = &s.lyricsView.sheet.find
	}
	f.ready()
	return f
}

// close closes the box, and lets its text and its lines found go.
func (f *lyricsFind) close() {
	f.ready()
	f.focus, f.key, f.matches, f.at = false, lyricsFindKey{}, nil, 0
	f.moved, f.stepped, f.typed, f.typedAt, f.told = false, false, "", time.Time{}, ""
	f.query.Set("")
	f.open.Set(false)
}

// sync works the lines found out again, by match, when the key changed:
// the current one stays while only what the lines show besides their words
// changed, as when a translation comes, and is otherwise the first at or
// after active, the line sung now, else the first.
func (f *lyricsFind) sync(key lyricsFindKey, match func() []int, active int) {
	if key == f.key {
		return
	}
	was := -1
	if f.at >= 0 && f.at < len(f.matches) && key.query == f.key.query && key.track == f.key.track && key.lines == f.key.lines {
		was = f.matches[f.at]
	}
	f.key, f.matches, f.at = key, match(), -1
	if len(f.matches) == 0 {
		return
	}
	if i := slices.Index(f.matches, was); was >= 0 && i >= 0 {
		f.at = i
		return
	}
	f.at = 0
	for i, m := range f.matches {
		if m >= active {
			f.at = i
			break
		}
	}
	f.moved = true
}

// step goes on to the next line found, by 1, or back, by -1, wrapping at
// the ends.
func (f *lyricsFind) step(by int) {
	n := len(f.matches)
	if n == 0 {
		return
	}
	f.at = ((f.at+by)%n + n) % n
	f.moved, f.stepped = true, true
}

// current is the line found now, and whether there is one.
func (f *lyricsFind) current() (int, bool) {
	if f.at < 0 || f.at >= len(f.matches) {
		return 0, false
	}
	return f.matches[f.at], true
}

// tint is how strongly line i shows the accent behind it: some for a line
// found, more for the current one, none for the others.
func (f *lyricsFind) tint(i int) float32 {
	n, ok := slices.BinarySearch(f.matches, i)
	switch {
	case !ok:
		return 0
	case n == f.at:
		return 0.3
	}
	return 0.12
}

// lyricsMatching returns the lines of the lyrics ly whose words, as written
// or as x shows them, in Latin letters or translated, hold query, as
// lyricsFold reads both.
func lyricsMatching(ly lyrics.Lyrics, x lyricsExtra, query string) []int {
	q := lyricsFold(query)
	if q == "" {
		return nil
	}
	out := []int{}
	for i, line := range ly.Lines {
		text, roman, meaning := x.line(i, line.Text)
		for _, words := range [...]string{line.Text, text, roman, meaning} {
			if words != "" && strings.Contains(lyricsFold(words), q) {
				out = append(out, i)
				break
			}
		}
	}
	return out
}

// lyricsFold reads text as Find in the lyrics compares it: in lowercase,
// with curly quotes straight, the spaces between words one, and Latin,
// Greek and Cyrillic letters without their accents, so that "cafe" finds
// "café", "Ελλαδα" "Ελλάδα" and "ежик" "ёжик". Other scripts keep their
// marks, which make other letters there: か doesn't find が, and a Hangul
// syllable stays whole. Arabic and Hebrew drop the vowel signs and the
// hamza and maddah of their letters, which lines may or may not be written
// with, and Arabic its tatweel, which only stretches words. Some letters
// fold as their languages read them: German ß as ss, the Greek final ς as
// σ, the Turkish dotless ı as i, and ł, ø, đ, ħ, æ and œ as their Latin
// letters; Cyrillic й and ў, letters of their own wherever they're used,
// keep their breve. Width folds too: a full-width A is an A.
func lyricsFold(text string) string {
	text = norm.NFKC.String(text)
	var b strings.Builder
	b.Grow(len(text))
	space, strip := false, false
	put := func(r rune) {
		if space && b.Len() > 0 {
			b.WriteByte(' ')
		}
		space = false
		switch r = unicode.ToLower(r); r {
		case 'ß':
			b.WriteString("ss")
		case 'ς':
			b.WriteRune('σ')
		case 'ı':
			b.WriteByte('i')
		case 'ł':
			b.WriteByte('l')
		case 'ø':
			b.WriteByte('o')
		case 'đ':
			b.WriteByte('d')
		case 'ħ':
			b.WriteByte('h')
		case 'æ':
			b.WriteString("ae")
		case 'œ':
			b.WriteString("oe")
		case '‘', '’', '‚', '‛', 'ʼ':
			b.WriteByte('\'')
		case '“', '”', '„', '‟':
			b.WriteByte('"')
		default:
			b.WriteRune(r)
		}
	}
	for _, r := range text {
		switch {
		case unicode.IsSpace(r):
			space, strip = true, false
		case unicode.In(r, unicode.Mn, unicode.Me):
			// A mark that no letter took in: those of the letters whose marks
			// go, go too.
			if !strip {
				b.WriteRune(r)
			}
		case r == 'ـ', unicode.Is(unicode.Cf, r):
			// Tatweel, and the marks of direction and joiners that don't show.
		case r == 'й', r == 'Й', r == 'ў', r == 'Ў':
			put(r)
			strip = true
		case unicode.In(r, unicode.Latin, unicode.Greek, unicode.Cyrillic, unicode.Arabic, unicode.Hebrew):
			for _, d := range norm.NFD.String(string(r)) {
				if !unicode.In(d, unicode.Mn, unicode.Me) {
					put(d)
				}
			}
			strip = true
		default:
			put(r)
			strip = false
		}
	}
	return b.String()
}

// findableLyrics tells whether the lyrics of t came, with lines to find.
func (s *shell) findableLyrics(t media.Track) bool {
	l, ok := s.loads[lyricsKey(t)].(*loaded[lyrics.Lyrics])
	return ok && l.done && l.err == nil && !l.value.Instrumental && len(l.value.Lines) > 0
}

// lyricsFindButton opens the box that finds lines of the lyrics of where,
// focused, or closes it, as it shows on.
func (s *shell) lyricsFindButton(where string, size float32) {
	f := s.lyricsFindOf(where)
	s.iconButtonLive("lyrics-find-button-"+where, is("search"), is(locales.LyricsFind()), f.open.Get, size).OnClick(func() {
		if f.open.Peek() {
			f.close()
		} else {
			f.show()
		}
	})
}

// findInLyrics is the palette's Find in the lyrics: it focuses the box of
// the now playing page, there, and else opens the lyrics panel with its
// box, or, where the lyrics are the now playing sheet's, the sheet at
// them. The full-screen lyrics, which have none, close.
func (s *shell) findInLyrics() {
	cur, ok := s.st.Current()
	switch {
	case !ok:
		s.tell(notice(locales.CmdPlayFirst()))
		return
	case cur.Track.IsEpisode():
		s.tell(notice(locales.LyricsStagePodcast()))
		return
	}
	s.stageOpen().Set(false)
	where := "page"
	switch {
	case s.router.Path() == "/now-playing":
	case s.sheetPanels():
		where = "sheet"
		if !s.panelOpen(panelLyrics) {
			s.toggleSheetPage(panelLyrics)
		}
	default:
		where = "panel"
		if s.panel.Peek() != panelLyrics {
			s.showPanel(panelLyrics)
		}
	}
	s.lyricsFindOf(where).show()
}

// lyricsFindIn is what the box of a lyrics view finds in: the view's key;
// the track t, and its lyrics ly, whose lines show what x says besides
// their words; whether they show synced; the line sung now, active; and
// how far they show moved, shift (lyricsShift).
type lyricsFindIn struct {
	where  string
	t      media.Track
	ly     lyrics.Lyrics
	x      lyricsExtra
	synced bool
	active int
	shift  time.Duration
}

// text is what line i of the lyrics shows, in Latin letters in its place
// where they show so.
func (in lyricsFindIn) text(i int) string {
	text, _, _ := in.x.line(i, in.ly.Lines[i].Text)
	if text == "" {
		text = "♪"
	}
	return text
}

// lyricsFindOn shows the box of a lyrics view, view, while it's open, and
// tells whether it holds words: while it does, the lines found show tinted,
// none dims, and the lyrics don't follow the song. Once it holds none again,
// synced lyrics follow it again, at once. The lyrics, which call it as they
// are made, are made again as the box opens or closes, as what it holds
// changes, and for a step to another line found.
func (s *shell) lyricsFindOn(view *lyricsScroll, in lyricsFindIn) bool {
	f := &view.find
	f.ready()
	open, query := f.open.Get(), f.query.Get()
	f.steps.Get()
	if query != f.typed {
		f.typed, f.typedAt = query, ui.Current().Now()
	}
	if open {
		s.lyricsFindBox(f, in)
	}
	finding := open && strings.TrimSpace(query) != ""
	if f.finding && !finding {
		view.scrolled = -1
	}
	f.finding = finding
	return finding
}

// findEnter is Enter in the box, on line i, the line found, as a click on
// it: it plays the song from there, at its time less the lyrics' timing,
// unless the track still loads, and a song paused stays paused. While lines
// are chosen to share, it chooses the line. Lyrics shown without times only
// scroll to it.
func (s *shell) findEnter(in lyricsFindIn, i int) {
	switch {
	case s.lyricPick.picking(in.t.ID):
		s.lyricPick.toggle(i, in.text(i))
	case in.synced && !s.st.Loading:
		s.seekLine(in.ly.Lines[i], in.shift)
	}
}

// lyricsFindBox is the box above the lyrics that finds lines by their words,
// while it's open, as lyricsFind says: what is typed, then how many lines
// hold it and which is current, "2 of 5", or that none does. Screen readers
// hear the count once typing pauses, as in the search of the settings, and
// each line Up or Down goes to. Under lyrics shown without times, it says
// that Enter only scrolls.
func (s *shell) lyricsFindBox(f *lyricsFind, in lyricsFindIn) {
	c := ui.Current()
	k := &s.lk
	query := f.query.Peek()
	// The lines found, of what the box holds now.
	f.sync(findKeyOf(query, in.t.ID, in.ly, in.x), func() []int { return lyricsMatching(in.ly, in.x, query) }, in.active)
	// Up and Down step through the lines found, and screen readers hear the
	// line each goes to.
	step := func(by int) {
		f.step(by)
		if line, ok := f.current(); ok && f.stepped {
			c.Announce(locales.LyricsFindAt(f.at+1, len(f.matches), in.text(line)))
		}
		f.stepped = false
		f.remake()
	}
	ui.Column().Key("lyrics-find-"+in.where).Style(style.Padding(0, 24, 8), style.Gap(6), style.NoShrink(true)).Children(func() {
		ui.Row().Style(style.GapX(12), style.GapY(6), style.Wrap(true), style.Align(style.Center)).Children(func() {
			focus := f.focus
			f.focus = false
			box := s.filterBox("lyrics-find-input-"+in.where, locales.LyricsFindPlaceholder(), locales.LyricsFind(), f.query, focus, func() { f.query.Set("") })
			if focus {
				c.Post(func() { box.ScrollIntoView(ui.ScrollIntoViewOptions{}) })
			}
			box.OnSubmit(func() {
				if line, ok := f.current(); ok {
					s.findEnter(in, line)
					f.moved = true
					f.remake()
				}
			})
			// Escape, once the box is clear, closes it: the box clears it first
			// (filterBox).
			box.OnKey(func(ev ui.KeyEvent) bool {
				if ev.Mods != 0 {
					return false
				}
				switch ev.Key {
				case ui.KeyEscape:
					if f.query.Peek() != "" {
						return false
					}
					f.close()
				case ui.KeyDown:
					step(1)
				case ui.KeyUp:
					step(-1)
				default:
					return false
				}
				return true
			})
			if strings.TrimSpace(query) == "" {
				return
			}
			count := locales.LyricsFindNone()
			if _, ok := f.current(); ok {
				count = locales.LyricsFindCount(f.at+1, len(f.matches))
			}
			ui.Text(count).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.FontFeatures("tnum"))
		})
		if !in.synced && !s.lyricPick.picking(in.t.ID) {
			ui.Text(locales.LyricsFindPlain()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		}
	})
	s.lyricsFindTell(f)
}

// lyricsFindTell tells screen readers how many lines hold the words typed,
// once the typing pauses for tellAfter: "3 lines hold these words", or that
// none does. The box made again for what is typed next tells nothing of
// this.
func (s *shell) lyricsFindTell(f *lyricsFind) {
	c := ui.Current()
	q := strings.TrimSpace(f.typed)
	if f.told == q {
		return
	}
	tell := func() {
		f.told = q
		switch {
		case q == "":
		case len(f.matches) == 0:
			c.Announce(locales.LyricsFindNone())
		default:
			c.Announce(locales.LyricsFindSpoken(len(f.matches)))
		}
	}
	if wait := tellAfter - c.Now().Sub(f.typedAt); wait > 0 {
		ui.OnCleanup(c.After(wait, tell))
		return
	}
	tell()
}
