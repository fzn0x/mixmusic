package main

import (
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/ripple"
)

// The lines of the full-screen lyrics ripple into place as the song goes on to
// another (#1477): the list scrolls there at once, and each line, painted from
// where it was, moves to its place on a spring of its own, the farther ones a
// little later. internal/ripple has the springs. The frames between only paint
// the lines again: nothing is made again or laid out for them. While the system
// asks for less motion, the list goes there as it did (stageGlide).

// linesOnGPU tells whether p draws on a GPU, which the blur of the lines away
// from the one sung needs. It is a variable for tests, whose windows draw on
// none.
var linesOnGPU = (*ui.Painter).Accelerated

// stageEdges fades the lyrics out at the top and the foot of their column.
var stageEdges = ui.Mask{Image: ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
	{Color: style.Transparent, At: 0}, {Color: style.RGB(0, 0, 0), At: 0.12},
	{Color: style.RGB(0, 0, 0), At: 0.86}, {Color: style.Transparent, At: 1},
}}}

// stageRows is how many lines the list makes over the line sung, and under it,
// in a window h high, for lines at least row high: enough to fill it, for the
// user to read back, and in plain lyrics.
func stageRows(h, row float32) int {
	return max(8, int(math.Ceil(float64((1-ripple.Middle)*h/max(row, 1))))+1)
}

// stageRoom is the room the list leaves over and under the line sung, in a
// column h high: its own view is no more than a strip around ripple.Middle,
// where any line, the first and the last too, can come to rest.
func stageRoom(h float32) style.Edges {
	const strip = 0.005
	return style.Pad((ripple.Middle-strip)*h, 0, (1-ripple.Middle-strip)*h, 0)
}

// stageRipple moves the lines of a list of lyrics.
type stageRipple struct {
	moves ripple.Moves
	// rows are the lines made, by their place, and now is the time of the frame
	// their places follow, which loop sets while they move.
	rows map[int]ui.Element
	now  *ui.Signal[time.Time]
	loop *ui.FrameLoop
	// c is the window's context, which tells the size of a pixel.
	c *ui.Context
}

// newStageRipple makes the ripple of the list being made.
func newStageRipple() *stageRipple {
	w := &stageRipple{rows: map[int]ui.Element{}, now: ui.NewSignal(time.Time{}), c: ui.Current()}
	w.loop = ui.OnFrame(func(f ui.Frame) bool {
		w.moves = w.moves.Step(f.Now)
		w.now.Set(f.Now)
		return len(w.moves) > 0
	})
	return w
}

// add has row, line of the lyrics, move with the others.
func (w *stageRipple) add(line int, row ui.Element) {
	w.rows[line] = row
	// The width is set for to, which measures the row in it: left to fit, a row
	// with a word wider than it measures as wide as the word, and so too low.
	row.Style(style.Width(style.Fill), ui.LivePose(func() style.Transform {
		// By whole pixels, as a list scrolls: a line kept as it shows (Cache)
		// moves as it is then, and else is painted and blurred again in every
		// frame.
		px := w.c.Scale().Get() * w.c.Zoom()
		return style.Transform{Y: float32(math.Round(float64(w.moves.Offset(line, w.now.Get())*px))) / px}
	}))
}

// to readies the lines for list to scroll to line at once, by which each goes
// on from where it shows, and reports whether it did: not for a line out of
// sight. A move no frame started yet is part of this one, which is measured
// from the same places: a window out of sight draws no frames, and the song
// goes on.
func (w *stageRipple) to(list ui.Element, line int) bool {
	w.moves = w.moves.Started()
	row, at := w.rows[line].LayoutBounds(), list.LayoutBounds()
	if row.H <= 0 || row.Y+row.H < at.Y || row.Y > at.Y+at.H {
		return false
	}
	// Where the lines come to lie, one under the other, as high as each is
	// now: those a break's dots stood under are lower, and those past them
	// have less far to go.
	high := func(e ui.Element, w float32) float32 { _, h := e.MeasureWithin(w, 1e30); return h }
	top := at.Y + ripple.Middle*at.H - high(w.rows[line], row.W)/2
	mv := ripple.Move{By: row.Y - top, Line: line, Lines: map[int]float32{}}
	for i, y := line, top; ; i++ {
		was := w.rows[i].LayoutBounds()
		if was.H <= 0 {
			break
		}
		mv.Lines[i] = was.Y - y
		y += high(w.rows[i], was.W)
	}
	for i, y := line-1, top; i >= 0; i-- {
		was := w.rows[i].LayoutBounds()
		if was.H <= 0 {
			break
		}
		y -= high(w.rows[i], was.W)
		mv.Lines[i] = was.Y - y
	}
	w.moves = append(w.moves, mv)
	w.place()
	return true
}

// stop has every line in its place at once, as the lyrics jump.
func (w *stageRipple) stop() {
	w.moves = nil
	w.place()
}

// place has the lines ask for their places in the frame the list scrolls in,
// before the loop's first, which any other time does, and starts the loop.
func (w *stageRipple) place() {
	w.now.Set(w.now.Peek().Add(1))
	w.loop.Start()
}
