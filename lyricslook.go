package main

import (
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

// lineSide is the side line, of the lyrics ly, which shows text, lines up
// on in a view of the direction dir: its singer's, in a duet whose singers
// are set apart, else Settings', which a line that reads right to left in a
// view that reads left to right mirrors.
func (s *shell) lineSide(ly lyrics.Lyrics, line lyrics.Line, text string, dir ui.Direction) style.Alignment {
	if s.set.LyricsDuets {
		if side, ok := duetSide(ly, line.Singer); ok {
			return side
		}
	}
	return alignedSide(s.set.LyricsAlign, text, dir)
}

// alignedSide is the side a line of text lines up on in a view of the
// direction dir, as Settings' Alignment a says: a line that reads right to
// left in a view that reads left to right mirrors Start and End.
func alignedSide(a settings.LyricAlign, text string, dir ui.Direction) style.Alignment {
	side := style.Start
	switch a {
	case settings.LyricAlignCenter:
		return style.Center
	case settings.LyricAlignEnd:
		side = style.End
	}
	if dir != ui.RightToLeft && readsRightToLeft(text) {
		if side == style.Start {
			return style.End
		}
		return style.Start
	}
	return side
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

// textAlign has e, a text, line up on side, as its line does: at the side
// it starts from, as text does, unless told otherwise.
func textAlign(e ui.Element, side style.Alignment) ui.Element {
	if side != style.Start {
		// TODO(mygo 1.0): .TextAlign is an attribute now: put s.TextAlign(…) in the element's Style, given a signal or a function of the state
		e.TextAlign(side)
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
}

// draw returns how line i is drawn.
func (l lineLook) draw(i int) lineDraw {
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
// says, moving there over rankMotion rather than jumping: scaled about the
// start of its words, their middle or their end, as side says, so that the
// lines keep their places as the song moves on. A line that blurs is drawn
// once into a layer of its own, which it holds while it waits.
func drawLine(line ui.Element, d lineDraw, side style.Alignment, padX float32) {
	c := ui.Current()
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	scale := line.Animate("rank-scale", d.scale, rankMotion)
	opacity := line.Animate("rank-opacity", d.opacity, rankMotion)
	blur := line.Animate("rank-blur", d.blur, rankMotion)
	if scale != 1 {
		x, dx := float32(0), padX*(1-scale)
		switch side {
		case style.Center:
			x, dx = 0.5, 0
		case style.End:
			x, dx = 1, -dx
		}
		if c.Direction() == ui.RightToLeft {
			x, dx = 1-x, -dx
		}
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		// TODO(mygo 1.0): a transform's origin is an attribute in 1.0 (s.Origin(x, y), fractions of the box, its center when not set)
		line.TransformOrigin(x, 0.5).Scale(scale, scale).Translate(dx, 0)
	}
	if opacity != 1 {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		line.Style(ui.LiveOpacity(opacity))
	}
	if blur > 0.05 {
		line.Blur(blur)
		if d.blur == blur {
			line.Cache()
		}
	}
}

// lyricsGlide is how the lyrics glide to the line sung, as the song goes on
// to it from a line near: the full-screen lyrics' glide. From afar they
// jump, and while the system asks for less motion.
var lyricsGlide = stageGlide

// glides tells whether a view of lyrics that last scrolled to line was,
// and follows the song, glides to line to rather than jumps: from a line
// near, but not at first.
func glides(was, to int, reading bool) bool {
	d := to - was
	return to >= 0 && was >= 0 && d != 0 && d >= -4 && d <= 4 && !reading
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// glideTo has the lyrics' list, whose scrolling st keeps, glide to show
// line, the row of the line they go to, in its middle, where the frame
// before laid them out: the list alone, never the page it's on, which a
// ScrollIntoView would move too. It tells whether it glides: a row the
// frame before didn't lay out is jumped to.
func glideTo(st *ui.ScrollState, list, line ui.Element) bool {
	r, l := line.LayoutBounds(), list.LayoutBounds()
	if r.H <= 0 || l.H <= 0 {
		return false
	}
	y := st.Y + (r.Y + r.H/2) - (l.Y + l.H/2)
	st.ScrollTo(st.X, min(max(y, 0), st.MaxY), lyricsGlide)
	return true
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
	c := readableAt(nrgba(k.accent), bg, 4.5)
	return col(readableAt(c, over(nrgba(k.surface), bg), 4.5))
}

// lyricsDimInk returns the subordinate ink for unsung words and upcoming
// synced lines, keeping them softer than lyricsLitInk (#1245).
func (k *look) lyricsDimInk() style.Color { return k.text.Alpha(0.38) }

// lyricsPastInk returns the subordinate ink for past and resting synced
// lines, balanced with lyricsDimInk under restOpacity on phones and tablets (#1245).
func (k *look) lyricsPastInk() style.Color { return k.text.Alpha(0.32) }

// lyricsTextWith is lyricsText for the options o: the words given, of the
// line sung now, light up as they are sung, from the side its rows line
// up on.
func (s *shell) lyricsTextWith(text string, words []lyrics.Word, o lyricsTextOptions) ui.Element {
	k := &s.lk
	s.seeLetters(text)
	// TODO(mygo 1.0): .FontSize(o.size) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(o.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(o.padY) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	e := textAlign(ui.Text(text).Style(style.FontSize(o.size), style.FontWeight(style.Weight(k.leadWeight())), style.TextColor(o.ink), style.Padding(o.padY, o.padX)), o.side)
	if len(words) == 0 {
		return e
	}
	font := ui.Font{Family: k.body, Size: o.size, Weight: k.leadWeight()}
	return s.sungTextWith(e, text, font, o.ink, k.lyricsDimInk(), words, o.padX, o.padY, sungOptions{shift: o.shift, look: sungLook{align: o.side}})
}
