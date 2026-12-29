package main

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

// The mini player's progress (#371): a line of the accent along the foot
// of the player, 2 DIPs high at rest, which seeks. A click or a drag on it
// seeks where it lets go, as do its arrow keys once Tab reaches it; under
// the pointer, or with the keyboard's focus, it thickens, shows its thumb,
// and the time where the pointer is shows above it.

// miniSeekRoom is the height of the strip along the player's foot that
// seeks.
const miniSeekRoom = 10

// miniWaveHeight is how far the wave of the mini player's progress rises
// above its line and falls below it at rest, and miniWaveHeightActive
// under the pointer or with the keyboard's focus, in DIPs: the wave stays
// within the strip.
const (
	miniWaveHeight       = 1
	miniWaveHeightActive = 1.5
)

// miniTip is the time shown above the mini player's progress: its text, its
// width and where it starts.
type miniTip struct {
	label string
	w, x  float32
}

// miniSeek is the progress along the foot of the player, w wide, which
// seeks.
func (s *shell) miniSeek(w float32) {
	k := &s.lk
	at := s.seekSig()
	dur := ui.NewMemo(func() time.Duration { return miniDurationOf(s.play.Get()) })
	hi := func() float64 { return max(dur.Get().Seconds(), 1) }
	loading := ui.NewMemo(func() bool { return s.play.Get().Loading })
	// held is whether a press holds the bar, over whether the pointer is on
	// it, and px where.
	held, over, px := ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal(float32(0))
	ui.Watch(s.pos.Get, func(v, _ time.Duration) {
		if !s.seeking {
			at.Set(v.Seconds())
		}
	})
	// A seek that waits for the track to sound outlives the bar, which is made
	// again as anything the window fetched lands (miniFrame).
	ui.OnCleanup(func() { s.seeking = s.seekLoad != "" })
	// A press holds the line, on an iPad until the finger lifts, and seeks
	// where it lets go.
	press := func(down, letGo bool) {
		held.Set(down)
		// A press takes the seek from one that waited (seekFrame).
		s.seeking, s.seekLoad = down, ""
		switch {
		case letGo:
			s.stepSeek() // the track may load, with the keyboard's focus on the bar
		case !down:
			// Back to where the track is: a paused one tells no new position.
			at.Set(s.pos.Peek().Seconds())
		}
	}
	along := []style.Attr{style.Position(style.Absolute), style.Left(0), style.Bottom(0), style.Width(w), style.Height(miniSeekRoom)}
	seek := s.fingerKeeps(at, slide{most: hi, press: press}, func() ui.Element {
		sl := s.tellsPlace(ui.SliderBase(at, 0, hi).Key("mini-seek").Style(along...).Style(style.Cursor(style.CursorPointer)).
			Label(locales.PlayerSeek()), at, hi, func(at float64) string { return seekWords(at, dur.Get()) })
		return sl.Disabled(offAsItLoads(sl, loading.Get))
	}, along...)
	seek.OnPointerMove(func(x, _ float32) { px.Set(x) })
	seek.OnHover(over.Set)
	// The keys step it, with no press on it.
	seek.OnChange(func() {
		if !held.Peek() {
			s.stepSeek()
		}
	})
	rtl := lineWay() == ui.RightToLeft
	rest, thick := k.accent, k.border
	// With Wavy progress bar on, the played part is a wave while the track
	// plays, and lies flat as it pauses, as the seek bar's does.
	rise := ui.AnimateTo(func() float32 {
		st := s.play.Get()
		return b2f(s.prefs.Get().WavyProgress && st.Playing && !st.Loading)
	}, ui.Animation{Duration: waveEase})
	points := new([][2]float32)
	ui.Effect(func() {
		at.Get()
		hi()
		held.Get()
		over.Get()
		rise.Get()
		s.loopTicks().Get()
		s.play.Get()
		s.prefs.Get()
		s.still()
		seek.Repaint()
	})
	seek.Draw(func(p *ui.Painter, r ui.Rect) {
		d := dur.Peek()
		done := float32(min(max(at.Peek()/hi(), 0), 1))
		active := held.Peek() || over.Peek() && !loading.Peek() || seek.FocusVisible()
		rise, still := rise.Peek(), s.still()
		x, part := r.X, r.W*done
		if rtl {
			x = r.X + r.W - part
		}
		line, amp := float32(2), float32(miniWaveHeight)
		if active {
			line, amp = 4, miniWaveHeightActive
		}
		// The wave is worked out left to right, and mirrored.
		mirror := func(x float32) float32 {
			if rtl {
				return r.X + r.W - (x - r.X)
			}
			return x
		}
		waving := rise > 0 && part > line
		y := r.Y + r.H - line
		if waving {
			// The track shows only where the wave isn't.
			rx := r.X + part - line/2
			if rtl {
				rx = r.X
			}
			if active {
				p.Fill(ui.Rect{X: rx, Y: y, W: r.W - part + line/2, H: line}, thick, 2)
			}
			strokeWave(p, points, r.X+line/2, r.X+part-line/2, y+line/2-amp, line, rise*amp, still, mirror, rest)
		}
		if !active {
			if !waving {
				p.Fill(ui.Rect{X: x, Y: y, W: part, H: 2}, rest, 0)
			}
			s.paintMarks(p, ui.Rect{X: r.X, Y: y, W: r.W, H: 2}, d, rtl)
			return
		}
		if !waving {
			p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: 4}, thick, 2)
			p.Fill(ui.Rect{X: x, Y: y, W: part, H: 4}, rest, 2)
		}
		s.paintMarks(p, ui.Rect{X: r.X, Y: y, W: r.W, H: line}, d, rtl)
		knob := r.X + part
		if rtl {
			knob = r.X + r.W - part
		}
		knob = min(max(knob, r.X+5), r.X+r.W-5)
		p.Fill(ui.Rect{X: knob - 5, Y: y - 3, W: 10, H: 10}, rest, 5)
	})
	// The time where the pointer is, or where the drag would seek.
	tip := ui.NewMemo(func() miniTip {
		s.play.Get()
		s.loopTicks().Get()
		d := dur.Get()
		t := time.Duration(at.Get() * float64(time.Second))
		x := px.Get()
		if !held.Get() {
			f := min(max(x/max(w, 1), 0), 1)
			if rtl {
				f = 1 - f
			}
			t = time.Duration(float64(f) * float64(d))
		}
		tw := k.wide(52)
		label := clock(t)
		// Over a part the player passes over, its kind too.
		if mark, ok := s.markAt(float64(t)/float64(max(d, 1)), d, float64(6/max(w, 1))); ok {
			label, tw = mark, max(min(k.wide(220), w-4), tw)
		}
		return miniTip{label, tw, min(max(x-tw/2, 2), w-tw-2)}
	})
	ui.Show(func() bool { return held.Get() || over.Get() && !loading.Get() }, func() {
		ui.Box().Key("mini-seek-time").Style(style.Position(style.Absolute), style.Left(func() float32 { return tip.Get().x }), style.Bottom(miniSeekRoom+2), style.Width(func() float32 { return tip.Get().w }), style.Height(k.tall(20, k.captionSize())), style.Radius(k.radiusSm), style.Background(k.raised), style.BorderWidth(k.line), style.BorderColor(k.border), style.Align(style.Center), style.Justify(style.Center)).PassThrough(true).AccessHidden(true).Children(func() {
			ui.Text(func() string { return tip.Get().label }).Style(style.FontSize(k.captionSize()), style.FontFeatures("tnum"), style.TextColor(k.text), style.SingleLine(true))
		})
	})
}
