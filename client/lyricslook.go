package main

import (
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

// The lyrics' own look (#604), which Settings › Playback › Lyrics sets: the
// size of their text in the panel, on the now playing page and in the mini
// player, over Text size and Zoom; the side their lines line up on, and the
// room between them, there and in the full-screen lyrics; how the lines
// away from the line sung show; and a duet's singers set apart, each on a
// side of their own. Background vocals have a row of their own under their
// line (lyricsvocals.go), and a break in the singing its dots
// (lyricsbreaks.go).

// lyricsTextScale is how many times larger the lyrics' text is than the
// panel's, the now playing page's and the mini player's own: Settings'
// Lyrics size.
func (s *shell) lyricsTextScale() float32 {
	if s.set.LyricsTextSize <= 0 {
		return 1
	}
	return float32(s.set.LyricsTextSize)
}

// lyricsSpacing is how many times the room lines of lyrics keep between
// them they have at first: Settings' Line spacing.
func (s *shell) lyricsSpacing() float32 { return float32(max(s.set.LyricsSpacing, 1)) }

// lineSide is the side of a view of the direction dir that line, of the
// lyrics ly, which shows text, lines up on: its singer's, in a duet whose
// singers are set apart, else Settings'. A line that reads right to left in
// a view that reads left to right mirrors Settings', and lyrics that do, by
// the lines shown says the view shows, mirror the singers', who stay apart
// where each sings in a language of their own. A line without letters, as
// the ♪ of a break, is with the lyrics' lines.
func (s *shell) lineSide(ly lyrics.Lyrics, line lyrics.Line, text string, shown func(i int) string, dir ui.Direction) style.Alignment {
	if s.set.LyricsDuets {
		if side, ok := duetSide(ly, line.Singer); ok {
			return mirrored(side, firstWords(len(ly.Lines), shown), dir)
		}
	}
	if !hasLetters(text) {
		text = firstWords(len(ly.Lines), shown)
	}
	return alignedSide(s.set.LyricsAlign, text, dir)
}

// firstWords is the first of the n lines of lyrics, as shown says them, that
// has letters, "" for none: the lyrics read the way it does.
func firstWords(n int, shown func(i int) string) string {
	for i := range n {
		if text := shown(i); hasLetters(text) {
			return text
		}
	}
	return ""
}

// hasLetters tells whether text has a letter, which it reads by.
func hasLetters(text string) bool { return strings.ContainsFunc(text, unicode.IsLetter) }

// alignedSide is the side of a view of the direction dir that a line of
// text lines up on, as Settings' Alignment a says: a line that reads right
// to left in a view that reads left to right mirrors Start and End.
func alignedSide(a settings.LyricAlign, text string, dir ui.Direction) style.Alignment {
	side := style.Start
	switch a {
	case settings.LyricAlignCenter:
		return style.Center
	case settings.LyricAlignEnd:
		side = style.End
	}
	return mirrored(side, text, dir)
}

// mirrored swaps the sides Start and End for a text that reads right to
// left in a view of the direction dir, where that reads left to right.
//
// It turns a side of the text into the view's, as rows and a line's scale
// take it, and back: MyGo starts a text in such a view where the text
// itself reads from, so what lays out a text takes its own side (ownSide).
func mirrored(side style.Alignment, text string, dir ui.Direction) style.Alignment {
	if dir == ui.RightToLeft || !readsRightToLeft(text) {
		return side
	}
	switch side {
	case style.Start:
		return style.End
	case style.End:
		return style.Start
	}
	return side
}

// ownSide is side, a side of the view being built, as text has it.
func ownSide(text string, side style.Alignment) style.Alignment {
	return mirrored(side, text, lineWay())
}

// readsRightToLeft tells whether text starts in a script read right to
// left, by its first letter.
func readsRightToLeft(text string) bool {
	for _, r := range text {
		switch {
		case unicode.In(r, unicode.Hebrew, unicode.Arabic, unicode.Syriac, unicode.Thaana, unicode.Nko, unicode.Samaritan, unicode.Mandaic, unicode.Adlam):
			return true
		case unicode.IsLetter(r):
			return false
		}
	}
	return false
}

// duetSide is the side the lines of the singer id line up on in lyrics ly
// sung by more than one: the first singer's on the start side, the
// second's on the end side, the others' by turns, and a group's, which
// sings with them, in the middle. It is false for lyrics of one singer, and
// for lines of none.
func duetSide(ly lyrics.Lyrics, id string) (style.Alignment, bool) {
	if id == "" || len(ly.Singers) < 2 {
		return style.Start, false
	}
	n := 0
	for _, sg := range ly.Singers {
		if sg.Kind == "group" || sg.Kind == "organization" {
			if sg.ID == id {
				return style.Center, true
			}
			continue
		}
		if sg.ID == id {
			if n%2 == 0 {
				return style.Start, true
			}
			return style.End, true
		}
		n++
	}
	return style.Start, false
}

// duetVoice is the voice of a duet that the singer id sings in, as duetSide
// sets the singers apart: the first singer's, the second's, or theirs
// together; noVoice for lyrics that don't tell.
func duetVoice(ly lyrics.Lyrics, id string) int {
	side, ok := duetSide(ly, id)
	switch {
	case !ok:
		return noVoice
	case side == style.Center:
		return bothVoices
	case side == style.End:
		return secondVoice
	}
	return firstVoice
}

// lineVoice is the voice of a duet line sings in, where Settings sets a duet's
// singers apart: a theme's style of the lyrics may give each its ink.
func (s *shell) lineVoice(ly lyrics.Lyrics, line lyrics.Line) int {
	if !s.set.LyricsDuets {
		return noVoice
	}
	return duetVoice(ly, line.Singer)
}

// textAlign has e, which shows text, line up on side, a side of the view,
// as its line does: at the side it starts from, as text does, unless told
// otherwise.
func textAlign(e ui.Element, text string, side style.Alignment) ui.Element {
	if side = ownSide(text, side); side != style.Start {
		e.Style(style.TextAlign(side))
	}
	return e
}

// lineDraw is how a line of synced lyrics is drawn by where it lies from
// the line sung: the size it's drawn at, how opaque it is, and how much it
// blurs, in DIPs.
type lineDraw struct{ scale, opacity, blur float32 }

// asItIs is a line drawn as it is.
var asItIs = lineDraw{scale: 1, opacity: 1}

// othersAt returns how a line dist lines from the line sung is drawn in
// the way way: as it is; faded, to 60%, 40% and 20% the farther it lies,
// and shrunk, down to 60%; or blurred, 1, 2 and 3 DIPs. While the system
// asks for less motion (still), nothing shrinks or blurs.
func othersAt(way settings.LyricOthers, dist int, still bool) lineDraw {
	d := asItIs
	if dist <= 0 {
		return d
	}
	switch way {
	case settings.LyricOthersDim:
		d.opacity = max(0.6-0.2*float32(dist-1), 0.2)
		if !still {
			d.scale = max(1-0.1*float32(dist), 0.6)
		}
	case settings.LyricOthersBlur:
		if !still {
			d.blur = float32(min(dist, 3))
		}
	}
	return d
}

// lineLook says how lyricsWith draws a line of synced lyrics away from the
// line sung, in its view.
type lineLook struct {
	// on tells that lines are set apart from the one sung, focus: the
	// lyrics are synced, a line is sung or a break is under way, no line is
	// found or chosen to share.
	on    bool
	focus int
	// way is Settings' Other lines, still set while the system asks for
	// less motion, reading while the user scrolled the lyrics to read
	// them, and sheet in the phone's now playing sheet, where the line sung
	// stands out by its size as it always did (rankAt).
	way                   settings.LyricOthers
	still, reading, sheet bool
	// strong is set in the high contrast form, whose lines are neither faded nor
	// blurred: their size and their ink tell them from the one sung.
	strong bool
}

// draw returns how line i is drawn.
func (l lineLook) draw(i int) lineDraw {
	d := l.drawn(i)
	if l.strong {
		d.opacity, d.blur = 1, 0
	}
	return d
}

func (l lineLook) drawn(i int) lineDraw {
	if !l.on {
		return asItIs
	}
	dist := i - l.focus
	if dist < 0 {
		dist = -dist
	}
	if l.way == settings.LyricOthersSame || l.way == "" {
		if l.sheet {
			return rankAt(i, l.focus)
		}
		return asItIs
	}
	d := othersAt(l.way, dist, l.still)
	if l.way == settings.LyricOthersBlur && l.sheet {
		r := rankAt(i, l.focus)
		d.scale, d.opacity = r.scale, r.opacity
	}
	if l.reading {
		// The user reads: every line is whole, and reads.
		d = lineDraw{scale: 1, opacity: max(d.opacity, 0.7)}
	}
	return d
}

// rankAt is how the phone's and tablet's now playing sheet draws line i of
// synced lyrics, the line sung active (#1057): smaller, and fainter when
// it's still to come, as the line sung grows back to its size.
func rankAt(i, active int) lineDraw {
	d := asItIs
	if i != active {
		d.scale = restScale
		if i > active {
			d.opacity = restOpacity
		}
	}
	return d
}

// drawLine draws line, a row of the lyrics padX in from its edges, as d
// says: scaled about the start of its words, their middle or their end, as
// side says, so that the lines keep their places as the song moves on. A
// line made again with a look of its own moves to it over rankMotion, from
// the look of the line it takes the place of, given as from: nil for none,
// when it shows as it is at once. A line that blurs is drawn once into a
// layer of its own, which it holds while it waits.
func drawLine(line ui.Element, d lineDraw, side style.Alignment, padX float32) {
	drawLineFrom(line, d, nil, side, padX)
}

// rankMove is how a line of the lyrics moves to the look its distance from
// the line sung gives it (drawLineFrom).
var rankMove = &ui.Transition{Opacity: true, Pose: true, Animation: ui.Animation{Duration: rankMotion}}

// drawLineFrom is drawLine for a line coming from the look from.
func drawLineFrom(line ui.Element, d lineDraw, from *lineDraw, side style.Alignment, padX float32) {
	x, way := sideOf(side)
	moving := from != nil && *from != d
	var attrs []style.Attr
	if d.scale != 1 || moving && from.scale != 1 {
		attrs = append(attrs, style.Origin(x, 0.5))
	}
	if d.scale != 1 {
		attrs = append(attrs, style.Scale(d.scale), style.X(way*padX*(1-d.scale)))
	}
	if d.opacity != 1 {
		attrs = append(attrs, style.Opacity(d.opacity))
	}
	if d.blur > 0.05 {
		attrs = append(attrs, style.Blur(d.blur))
	}
	if moving {
		attrs = append(attrs, ui.Animate(rankMove), style.Enter(style.Scale(from.scale), style.X(way*padX*(1-from.scale)),
			style.Opacity(from.opacity), style.Blur(from.blur)))
	}
	line.Style(attrs...)
	if d.blur > 0.05 {
		line.Cache()
	}
}

// sideOf is where a line that lines up on side scales about, as a fraction of
// its width, and the way its words move back toward their side as it shrinks.
func sideOf(side style.Alignment) (x, way float32) {
	x, way = 0, 1
	switch side {
	case style.Center:
		x, way = 0.5, 0
	case style.End:
		x, way = 1, -1
	}
	if lineWay() == ui.RightToLeft {
		x, way = 1-x, -way
	}
	return x, way
}

// lyricsGlide is how the lyrics glide to the line sung, as the song goes on
// to it from a line near: the full-screen lyrics' glide. From afar they
// jump, and while the system asks for less motion.
var lyricsGlide = stageGlide

// glides tells whether a view of lyrics that last scrolled to line was,
// and follows the song, glides to line to rather than jumps: from a line
// near, but not at first, nor with still set.
func glides(was, to int, still bool) bool {
	d := to - was
	return to >= 0 && was >= 0 && d != 0 && d >= -4 && d <= 4 && !still
}

// lyricsTextOptions say how lyricsTextWith sets a line of lyrics: the
// size of its text, its ink, how far the lyrics' time moved from the
// song's (lyricsShift), the room around it, and the side its rows line up
// on.
type lyricsTextOptions struct {
	size       float32
	ink        style.Color
	shift      time.Duration
	padX, padY float32
	side       style.Alignment
}

// lyricsLitInk returns the active lyrics accent ink guaranteed to read at
// 4.5:1 against both the ground and surface, so sung words never drop below
// inactive ones on light themes, panels, or dynamic artwork accents (#1245).
func (k *look) lyricsLitInk() style.Color {
	bg := nrgba(k.bg)
	c := readableAt(nrgba(k.accentRaw), bg, 4.5)
	return col(readableAt(c, over(nrgba(k.surface), bg), 4.5))
}

// sungNow is the line of synced lyrics sung now, as a view of one line
// follows it: its index at, and its ink, which follows the accent.
type sungNow struct {
	at  int
	ink style.Color
}

// sungNow follows the line sung now, which at finds in the lyrics.
func (s *shell) sungNow(at func() int) *ui.Memo[sungNow] {
	return ui.NewMemo(func() sungNow {
		s.pos.Get()
		return sungNow{at(), s.look.Get().lyricsLitInk()}
	})
}

// lyricsDimInk returns the subordinate ink for unsung words and upcoming
// synced lines, keeping them softer than lyricsLitInk (#1245).
func (k *look) lyricsDimInk() style.Color { return k.lyricsFaint(0.38) }

// lyricsPastInk returns the subordinate ink for past and resting synced
// lines, balanced with lyricsDimInk under restOpacity on phones and tablets (#1245).
func (k *look) lyricsPastInk() style.Color { return k.lyricsFaint(0.32) }

// lyricsFaint is the text's ink at a, or, in the high contrast form, as strong
// as it takes to read, still fainter than the words sung.
func (k *look) lyricsFaint(a float64) style.Color {
	if k.strong {
		return k.faint(a, strongText)
	}
	return k.text.Alpha(float32(a))
}

// lyricsTextWith is lyricsText for the options o: the words given, of the
// line sung now, light up as they are sung, from the side its rows line
// up on.
func (s *shell) lyricsTextWith(text string, words []lyrics.Word, o lyricsTextOptions) ui.Element {
	k := &s.lk
	s.seeLetters(text)
	e := textAlign(ui.Text(text).Style(style.Font(k.lyricsFace()), style.FontSize(o.size), style.FontWeight(style.Weight(k.leadWeight())), style.TextColor(o.ink), style.Padding(o.padY, o.padX)), text, o.side)
	if len(words) == 0 {
		return e
	}
	font := ui.Font{Family: k.lyricsFace(), Size: o.size, Weight: k.leadWeight()}
	return s.sungTextWith(e, text, font, o.ink, k.lyricsDimInk(), words, o.padX, o.padY, sungOptions{shift: o.shift, look: sungLook{align: ownSide(text, o.side)}})
}
