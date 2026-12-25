package main

// The A-B loop (#921): Set loop start (A), Set loop end (B) and Clear loop
// are in the now playing page's More menu, in the command palette, as
// shortcuts that have no keys until the user gives them, and Esc on the now
// playing page clears it. The seek bars shade the part (seekparts.go), and
// those of the player bar, the now playing page and the full-screen lyrics
// have a handle at each end to drag. The engine plays the part
// (internal/audio/abloop.go), the player keeps it
// (internal/player/abloop.go).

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
			s.tell(notice(why))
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

// loopWords tells the loop l, or A alone where it has no end yet; nothing
// without a loop.
func loopWords(l *player.Loop) string {
	switch {
	case l == nil:
		return ""
	case !l.Active():
		return locales.LoopStartTip(clock(l.From))
	}
	return locales.LoopTip(clock(l.From), clock(l.To))
}

// nowMore is the More button of the now playing page, whose menu is the
// track's usual one, then the loop. It has the accent while a loop is set,
// which it tells.
func (s *shell) nowMore(t media.Track) {
	b := s.iconButtonLive("now-more", is("more"), is(locales.TracksMoreFor(t.Title)), func() bool { return s.play.Get().Loop != nil }, 18)
	b.Description(func() string { return loopWords(s.play.Get().Loop) })
	s.menuOn(b, func(m *ui.Menu) {
		s.trackMenu(m, t)
		m.Separator()
		s.loopItems(m)
	})
}

// loopEscape has Esc clear the loop, on the now playing page: only while
// a loop is marked, as the shortcut lasts as long as the branch that makes
// it, so that Esc goes on to what else takes it otherwise, as leaving full
// screen.
func (s *shell) loopEscape() {
	ui.Show(func() bool { return s.play.Get().Loop != nil }, func() {
		ui.Shortcut(0, ui.KeyEscape, s.p.ClearLoop)
	})
}

// loopShown is the loop the seek bars show: the part as a handle is
// dragged, else the player's.
func (s *shell) loopShown() *player.Loop {
	if s.loopDrag.grab != 0 {
		return &s.loopDrag.part
	}
	return s.st.Loop
}

// grabLoop takes in a press at x of the seek bar of a track of a length of
// dur: one that starts at a handle of the loop moves that handle, as the
// slider moves with the pointer (moveLoop), and sets the loop once the user
// lets go (dropLoop), in place of the seek the bar would make.
func (s *shell) grabLoop(seek ui.Element, x float32, dur time.Duration) {
	d := &s.loopDrag
	d.grab = s.handleAt(seek, x, dur)
	if d.grab != 0 && s.st.Loop != nil {
		d.part = *s.st.Loop
	}
	s.loopTicks().Set(s.loopTicks().Peek() + 1)
}

// moveLoop moves the handle the press took, as the slider moves to at
// seconds.
func (s *shell) moveLoop(at float64) {
	d := &s.loopDrag
	t := time.Duration(at * float64(time.Second))
	switch d.grab {
	case 1:
		d.part.From = max(t, 0)
		if d.part.Active() {
			d.part.From = min(d.part.From, d.part.To-audio.MinLoop)
		}
	case 2:
		d.part.To = max(t, d.part.From+audio.MinLoop)
	default:
		return
	}
	s.loopTicks().Set(s.loopTicks().Peek() + 1)
}

// dropLoop ends the drag of a handle: it sets the loop where the handle was
// let go, unless given up (set false). It reports whether a handle was
// taken, which took the release in place of a seek.
func (s *shell) dropLoop(set bool) bool {
	d := &s.loopDrag
	if d.grab == 0 {
		return false
	}
	part := d.part
	d.grab = 0
	s.loopTicks().Set(s.loopTicks().Peek() + 1)
	if set && part.Active() {
		s.p.SetLoop(part.From, part.To)
	}
	return true
}

// handleAt returns the handle of the loop at x of seek, a bar of a track of
// a length of dur: 1 for A, 2 for B, 0 for none. A handle of a loop that
// isn't repeating, with A alone marked, is A's.
func (s *shell) handleAt(seek ui.Element, x float32, dur time.Duration) int {
	c := ui.Current()
	l := s.st.Loop
	pad := c.Theme().Space(5) / 2
	w := seek.Bounds().W - 2*pad
	if l == nil || dur <= 0 || w <= 0 {
		return 0
	}
	// The bars run left to right in every language (rtl.go).
	f := float64(min(max((x-pad)/w, 0), 1))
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
			return loopWords(l), true
		}
	case t >= l.From && t < l.To:
		return loopWords(l), true
	}
	return "", false
}
