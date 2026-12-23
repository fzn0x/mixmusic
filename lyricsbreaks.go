package main

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/lyrics"
)

// A break in the singing (#604): where more than breakGap passes between
// the end of a line's words and the next line, the line sung goes out, as
// one sung, breakHold after its words end, and three dots under it fill one
// after another until the next starts; before the first line, they show
// over it from the song's start. A line's words end as
// their times say: lines timed line by line have no end to tell, and stay
// lit until the next starts, but the song's start is the start of the
// break before the first line. The full-screen lyrics keep the line lit,
// as the ball waits on its last word.

// dotSteps is how many steps each dot of a break fills in.
const dotSteps = 8

// breakGap is the shortest break in the singing that shows its dots, and
// breakHold how long the line before stays lit, its words sung, as a note
// sung may last past the end its words' times give.
const (
	breakGap  = 4 * time.Second
	breakHold = time.Second
)

// lyricsBreak is a break in the singing: the line it comes before, and the
// times it lasts from and to, in the lyrics' time.
type lyricsBreak struct {
	before   int
	from, to time.Duration
}

// lineEnd is when the words of line end: the last of their ends, its
// background vocals' with them, which its Words hold. It is false for a
// line whose words have no times.
func lineEnd(line lyrics.Line) (time.Duration, bool) {
	if len(line.Words) == 0 {
		return 0, false
	}
	end := 0
	for _, w := range line.Words {
		end = max(end, w.EndMs)
	}
	return ms(end), true
}

// breakBefore returns the break before line i of lines, when one longer
// than breakGap comes before it: from breakHold after the end of the words
// of the line before, or from the song's start for the first line, to its
// time.
func breakBefore(lines []lyrics.Line, i int) (lyricsBreak, bool) {
	if i < 0 || i >= len(lines) {
		return lyricsBreak{}, false
	}
	from := time.Duration(0)
	if i > 0 {
		end, ok := lineEnd(lines[i-1])
		if !ok {
			return lyricsBreak{}, false
		}
		from = end
	}
	to := ms(lines[i].TimeMs)
	if to-from <= breakGap {
		return lyricsBreak{}, false
	}
	if i > 0 {
		from += breakHold
	}
	return lyricsBreak{before: i, from: from, to: to}, true
}

// breakNow returns the break under way in the lyrics ly of the track t, in
// the frame c builds, whose line sung is active (sungAt): the one before
// the next line, once the song is past its start. While the song plays,
// the view is built again as a break starts.
func (s *shell) breakNow(t media.Track, ly lyrics.Lyrics, active int) (lyricsBreak, bool) {
	c := ui.Current()
	b, ok := breakBefore(ly.Lines, active+1)
	if !ok {
		return lyricsBreak{}, false
	}
	// The words light at the lyrics' time, with no lead: so does the break,
	// as the last of them ends.
	clock := s.songNow(c.Now())
	pos := clock.at(c.Now()) + s.lyricsShift(t, ly)
	if pos < b.from {
		if clock.moving {
			// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
			c.After(clock.wall(b.from - pos))
		}
		return lyricsBreak{}, false
	}
	return b, true
}

// breakDots are the dots of the break b, size across each, in ink, lined up
// on side, padX in from the edges: each fills in turn over a third of the
// break, by the lyrics' time, which shift moves, in dotSteps steps, in
// frames that only paint, so that a long break asks for few of them. While
// the system asks for less motion, each lights whole as its third starts.
func (s *shell) breakDots(b lyricsBreak, shift time.Duration, size float32, ink style.Color, side style.Alignment, padX float32) ui.Element {
	c := ui.Current()
	clock := s.songNow(c.Now())
	clock.pos += shift
	still := s.still()
	gap := 0.6 * size
	w := 3*size + 2*gap
	row := ui.Row().Style(style.Justify(side), style.Padding(0, padX, 0, padX), style.NoShrink(true))
	row.Children(func() {
		// TODO(mygo 1.0): .Size(w) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(w), style.Height(size), style.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
			at := clock.at(p.Now())
			steps := 3 * dotSteps
			if still {
				// Each lights whole as its third starts.
				steps = 3
			}
			step := max((b.to-b.from)/time.Duration(steps), time.Millisecond)
			done := min(max(int((at-b.from)/step), 0), steps)
			next := time.Duration(-1)
			if done < steps {
				next = b.from + time.Duration(done+1)*step - at
			}
			for i := range 3 {
				fill := min(max(float32(done)/float32(steps)*3-float32(i), 0), 1)
				dot := ui.Rect{X: r.X + float32(i)*(size+gap), Y: r.Y, W: size, H: size}
				p.Fill(dot, ink.Alpha(0.25), size/2)
				if fill > 0 {
					p.Fill(dot, ink.Alpha(fill), size/2)
				}
			}
			if clock.moving && next > 0 {
				p.RepaintAfter(clock.wall(next))
			}
		})
	})
	return row
}
