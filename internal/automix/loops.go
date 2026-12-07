package automix

// Loop mixes (#653): two songs whose beats are both clear, but too far
// apart in tempo for the next to reach the other's by playing a little
// slower or faster, are bridged on loops. The song ending hands over to a
// loop of whole bars without singing from its last minute, of 4 bars, or
// 2, or 1, and the next song comes in on a loop of its own from its first
// 45 seconds. Both play at one tempo, which glides from the one's to the
// other's by at most glideStep a bar: the next song enters over
// LoopEnter bars, the tempo glides, the song ending leaves over
// LoopLeave, and the next one settles over LoopSettle, then plays on from
// the end of its loop at its own speed. A bar is without singing when the
// lyrics have at most sungMost of it sung, and no run over sungRun; only
// songs whose lyrics tell when they sing, synced or marked instrumental,
// loop.

import (
	"cmp"
	"math"
	"slices"
	"time"
)

const (
	// LoopEnter is the bars the next song enters over, under the song
	// ending's loop; LoopLeave those the song ending's loop leaves over,
	// once the tempo glided; and LoopSettle those the next one plays on
	// its loop alone, after.
	LoopEnter  = 4
	LoopLeave  = 2
	LoopSettle = 2
	// loopSpan is how far before the end of its sound the song ending's
	// loop starts at most.
	loopSpan = 60 * time.Second
	// glideStep is how far the tempo glides a bar at most, in beats a
	// minute, over glideLeast bars at least and glideMost at most.
	glideStep  = 2.5
	glideLeast = 2
	glideMost  = 24
	// sungMost is the share of a bar sung at most for it to count as
	// without singing, and sungRun the longest run sung in it.
	sungMost = 0.03
	sungRun  = 200 * time.Millisecond
)

// loopBars are the loops' lengths tried, in bars, longest first.
var loopBars = []int{4, 2, 1}

// Loop is how a loop mix (Loops) bridges two songs: the song ending loops
// Bars of its bars from the plan's Out, the next song NextBars of its own
// from its In, while the tempo glides over Glide bars.
type Loop struct {
	// Bars and NextBars are the loops' bars, of four of their song's
	// beats.
	Bars, NextBars int
	// NextBeat is the time between two of the next song's beats, in its
	// time.
	NextBeat time.Duration
	// Per is how many of the song ending's beats each of the next song's
	// counts as: 1, or 0.5 or 2 when its tempo is taken as double or half
	// its own.
	Per float64
	// Glide is the bars, of the song ending's beats, the tempo glides
	// over, from LoopEnter bars into the blend.
	Glide int
}

// loops plans a loop mix, when the settings let one, the songs' lyrics
// tell when they sing, and each has a loop of bars without singing: of
// whole bars of both, its tempo gliding over glideMost bars at most, each
// song within the speeds the engine plays at throughout.
func (b *blender) loops() (Plan, bool) {
	if !b.o.Loops || !b.out.VocalsKnown || !b.next.VocalsKnown {
		return Plan{}, false
	}
	out, bars, ok := b.outLoop()
	if !ok {
		return Plan{}, false
	}
	ga, gb := b.out.Edge.Grid, b.next.Edge.Grid
	ta := ga.Tempo() * b.sa
	// The next song's tempo, heard, taken as Per times its own, nearest
	// the song ending's.
	per, tb := 1.0, gb.Tempo()*b.sb
	for _, f := range []float64{0.5, 2} {
		if t := gb.Tempo() * b.sb * f; math.Abs(t-ta) < math.Abs(tb-ta) {
			per, tb = f, t
		}
	}
	// Each song plays at a speed the engine plays: the song ending from
	// its own to the next one's tempo, the next from the song ending's to
	// its own.
	for _, v := range []float64{b.sa * tb / ta, b.sb * ta / tb} {
		if v < minSpeed || v > maxSpeed {
			return Plan{}, false
		}
	}
	// A thousandth of a bar spares the grids' rounding a bar.
	glide := max(glideLeast, int(math.Ceil(math.Abs(tb-ta)/glideStep-1e-3)))
	for _, nextBars := range loopBars {
		in, ok := b.inLoop(nextBars)
		if !ok {
			continue
		}
		// The next song leaves its loop as the blend ends, at the end of a
		// pass: the blend is whole loops of it.
		g := glide
		if m := float64(nextBars) * per; m >= 1 {
			whole := int(math.Round(m))
			g = (g + whole - 1) / whole * whole
		}
		if g > glideMost {
			continue
		}
		p := b.base
		p.Kind, p.Why = Loops, Planned
		p.Out, p.End = out, out+time.Duration(4*bars)*ga.Period
		p.In = in
		p.Beats, p.Beat = 4*(LoopEnter+g+LoopLeave+LoopSettle), ga.Period
		p.Fade = loopHeard(ta, tb, g)
		p.Loop = Loop{Bars: bars, NextBars: nextBars, NextBeat: gb.Period, Per: per, Glide: g}
		return p, true
	}
	return Plan{}, false
}

// loopHeard returns how long a loop mix lasts, heard, from tempo ta to
// tb, in beats a minute, gliding over glide bars: the tempo glides evenly
// by the beat.
func loopHeard(ta, tb float64, glide int) time.Duration {
	beats := func(n int, t float64) float64 { return float64(4*n) * 60 / t }
	s := beats(LoopEnter, ta) + beats(LoopLeave+LoopSettle, tb)
	if g := float64(4 * glide); math.Abs(tb-ta) < 1e-9 {
		s += g * 60 / ta
	} else {
		s += g * 60 * math.Log(tb/ta) / (tb - ta)
	}
	return time.Duration(s * float64(time.Second))
}

// outLoop returns where the song ending's loop starts, on a downbeat
// within its beats measured, and its bars: the latest loop of the most
// bars without singing in the last loopSpan of its sound.
func (b *blender) outLoop() (time.Duration, int, bool) {
	e, g := b.out.Edge, b.out.Edge.Grid
	end := b.base.End
	earliest := max(e.From, end-loopSpan, g.First-g.Period/2)
	for _, bars := range loopBars {
		beats := 4 * bars
		for k := g.Beats + 4; k >= 0; k-- {
			start, stop := g.Beat(k), g.Beat(k+beats)
			if !g.IsDownbeat(k) || stop > end+g.Period/2 || stop > g.Last()+g.Period {
				continue
			}
			if start < earliest {
				break
			}
			if unsungBars(b.out.Vocals, g, k, bars) {
				return start, bars, true
			}
		}
	}
	return 0, 0, false
}

// inLoop returns where the next song's loop of bars starts: on its
// earliest downbeat past its silence from which bars of it within its
// beats measured, in its first StartSpan, are without singing.
func (b *blender) inLoop(bars int) (time.Duration, bool) {
	e, g := b.next.Edge, b.next.Edge.Grid
	beats := 4 * bars
	latest := min(e.To, g.Last()+g.Period)
	for k := 0; k < g.Beats; k++ {
		start, stop := g.Beat(k), g.Beat(k+beats)
		if stop > latest {
			break
		}
		if !g.IsDownbeat(k) || start < e.Sound-10*time.Millisecond || start < e.From {
			continue
		}
		if unsungBars(b.next.Vocals, g, k, bars) {
			return start, true
		}
	}
	return 0, false
}

// unsungBars reports whether bars of the grid g from its beat k are each
// without singing, as vocals tell.
func unsungBars(vocals []Span, g Grid, k, bars int) bool {
	for j := range bars {
		if !unsung(vocals, g.Beat(k+4*j), g.Beat(k+4*j+4)) {
			return false
		}
	}
	return true
}

// unsung reports whether the stretch from from to to is without singing:
// at most sungMost of it sung, in no run over sungRun.
func unsung(vocals []Span, from, to time.Duration) bool {
	var in []Span
	for _, v := range vocals {
		if a, z := max(v.From, from), min(v.To, to); z > a {
			in = append(in, Span{a, z})
		}
	}
	slices.SortFunc(in, func(x, y Span) int { return cmp.Compare(x.From, y.From) })
	var sung time.Duration
	for i := 0; i < len(in); {
		run := in[i]
		for i++; i < len(in) && in[i].From <= run.To; i++ {
			run.To = max(run.To, in[i].To)
		}
		if run.To-run.From > sungRun {
			return false
		}
		sung += run.To - run.From
	}
	return float64(sung) <= sungMost*float64(to-from)
}
