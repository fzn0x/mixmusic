package main

// The A-B loop (#921): Set loop start (A), Set loop end (B) and Clear loop
// are in the now playing page's More menu, in the command palette, as
// shortcuts that have no keys until the user gives them, and Esc on the
// now playing page clears it. The seek bars shade the part (seekparts.go),
// and those of the player bar and the now playing page have a handle at
// each end to drag. The engine plays the part (internal/audio/abloop.go),
// the player keeps it (internal/player/abloop.go).

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// loopDrag is the handle of the loop the user drags on a seek bar: grab is
// 1 for A and 2 for B, 0 for none, and part the loop as the handle is
// moved, which the bars show until the user lets go.
type loopDrag struct {
	grab int
	part player.Loop
}

// loopHandleReach is how far from a handle, in DIPs, a press takes hold of
// it rather than seeking.
const loopHandleReach = 8

// loopWhy tells why the current track can't loop, or "".
func loopWhy(b player.LoopBlock) string {
	switch b {
	case player.LoopLive:
		return locales.LoopLive()
	case player.LoopOnDevice:
		return locales.LoopOnDevice()
	}
	return ""
}

// loopCommands are the loop's commands, with no keys at first.
func (s *shell) loopCommands() []command {
	group := locales.CmdGroupPlayback()
	return []command{
		{"player.loopStart", locales.LoopSetStart(), "", group, func() { s.loopDo(s.p.SetLoopStart) }},
		{"player.loopEnd", locales.LoopSetEnd(), "", group, func() { s.loopDo(s.p.SetLoopEnd) }},
		{"player.loopClear", locales.LoopClear(), "", group, s.p.ClearLoop},
	}
}

// loopDo runs a command that marks the loop, or tells why the current
// track can't loop.
func (s *shell) loopDo(run func()) {
	if b := s.st.LoopBlock(); b != player.LoopAllowed {
		if why := loopWhy(b); why != "" {
			s.notes = append(s.notes, notice(why))
		}
		return
	}
	run()
}

// loopItems are the loop's items of a menu: set A, set B and clear it,
// greyed with the reason when the track can't loop.
func (s *shell) loopItems(m *ui.Menu) {
	block := s.st.LoopBlock()
	off := block != player.LoopAllowed
	if why := loopWhy(block); why != "" {
		m.Item(why).Disabled(true)
	}
	m.Item(locales.LoopSetStart()).Disabled(off).OnClick(func() {
		s.p.SetLoopStart()
	})
	m.Item(locales.LoopSetEnd()).Disabled(off).OnClick(func() {
		s.p.SetLoopEnd()
	})
	m.Item(locales.LoopClear()).Disabled(off || s.st.Loop == nil).OnClick(func() {
		s.p.ClearLoop()
	})
}

// nowMore is the More button of the now playing page, whose menu is the
// track's usual one, then the loop.
func (s *shell) nowMore(t media.Track) {
	s.iconButton("now-more", "more", locales.TracksMoreFor(t.Title), s.st.Loop != nil, 18).Menu(func(m *ui.Menu) {
		s.trackMenu(m, t)
		m.Separator()
		s.loopItems(m)
	})
}

// loopEscape has Esc clear the loop, on the now playing page.
func (s *shell) loopEscape() {
	c := ui.Current()
	// TODO(mygo 1.0): c.Shortcut is gone: use ui.Shortcut(mods, key, func() { … })
	if s.st.Loop != nil && c.Shortcut(0, ui.KeyEscape) {
		s.p.ClearLoop()
	}
}

// loopShown is the loop the seek bars show: the part as a handle is
// dragged, else the player's.
func (s *shell) loopShown() *player.Loop {
	if s.loopDrag.grab != 0 {
		return &s.loopDrag.part
	}
	return s.st.Loop
}

// dragLoop takes in a press on the seek bar of a track of a length of dur:
// one that starts at a handle of the loop moves that handle, as the slider
// moves with the pointer, and sets the loop once the user lets go, in
// place of the seek the bar would make. It reports whether it took the
// release. held is whether the pointer is down, and at where the slider is.
func (s *shell) dragLoop(seek ui.Element, held bool, dur time.Duration, at float64) bool {
	d := &s.loopDrag
	if held && !s.seeking {
		d.grab = s.handleAt(seek, dur)
		if d.grab != 0 && s.st.Loop != nil {
			d.part = *s.st.Loop
		}
	}
	t := time.Duration(at * float64(time.Second))
	switch {
	case held && d.grab == 1:
		d.part.From = max(t, 0)
		if d.part.Active() {
			d.part.From = min(d.part.From, d.part.To-audio.MinLoop)
		}
	case held && d.grab == 2:
		d.part.To = max(t, d.part.From+audio.MinLoop)
	case !held && d.grab != 0:
		part := d.part
		d.grab = 0
		if part.Active() {
			s.p.SetLoop(part.From, part.To)
		}
		return true
	}
	return false
}

// handleAt returns the handle of the loop under the pointer on seek, a bar
// of a track of a length of dur: 1 for A, 2 for B, 0 for none. A handle of
// a loop that isn't repeating, with A alone marked, is A's.
func (s *shell) handleAt(seek ui.Element, dur time.Duration) int {
	c := ui.Current()
	l := s.st.Loop
	// TODO(mygo 1.0): PointerPosition is gone: .OnPointerMove(func(x, y float32) { … }), or X and Y of .OnPointer's ui.PointerEvent
	x, _, over := seek.PointerPosition()
	pad := c.Theme().Space(5) / 2
	w := seek.Bounds().W - 2*pad
	if l == nil || dur <= 0 || !over || w <= 0 {
		return 0
	}
	f := float64(min(max((x-pad)/w, 0), 1))
	if c.Direction() == ui.RightToLeft {
		f = 1 - f
	}
	reach := float64(loopHandleReach / w)
	near := func(t time.Duration) float64 { return math.Abs(f - float64(t)/float64(dur)) }
	a := near(l.From)
	if !l.Active() {
		if a <= reach {
			return 1
		}
		return 0
	}
	b := near(l.To)
	switch {
	case a <= reach && a <= b:
		return 1
	case b <= reach:
		return 2
	}
	return 0
}

// paintLoop paints the loop on a seek bar whose time runs along line, as
// at gives the x of a time: the part from A to B shaded, and a handle at
// each end, or at A alone while only A is marked.
func (m seekMarks) paintLoop(p *ui.Painter, k *look, line ui.Rect, at func(time.Duration) float32) {
	l := m.loop
	if l == nil {
		return
	}
	handle := func(t time.Duration) {
		p.Fill(ui.Rect{X: at(t) - 1.5, Y: line.Y - 5, W: 3, H: line.H + 10}, k.text, 1.5)
	}
	if l.Active() {
		x0, x1 := at(l.From), at(l.To)
		if x1 < x0 {
			x0, x1 = x1, x0
		}
		p.Fill(ui.Rect{X: x0, Y: line.Y - 2, W: max(x1-x0, 2), H: line.H + 4}, k.accent.Alpha(0.4), 2)
		handle(l.To)
	}
	handle(l.From)
}

// loopTip tells the loop under the pointer, at t of a seek bar of a track
// of a length of dur, near of the bar from a handle: the part, or A alone.
func (m seekMarks) loopTip(t, dur time.Duration, near float64) (string, bool) {
	l := m.loop
	switch {
	case l == nil:
		return "", false
	case !l.Active():
		if (t - l.From).Abs() <= time.Duration(near*float64(dur)) {
			return locales.LoopStartTip(clock(l.From)), true
		}
	case t >= l.From && t < l.To:
		return locales.LoopTip(clock(l.From), clock(l.To)), true
	}
	return "", false
}
