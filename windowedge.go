package main

// The edges the user drags to resize the sidebar and the side panel (#588):
// a strip just inside each, which a pointer drags, which the arrow keys
// move by 16 DIPs once it has the focus, whose Home and End go to the
// limits, and whose double click puts it back at the layout's width. The
// width kept is settings.json's sidebarWidth and panelWidth, 0 while the
// edge is where its layout puts it.

import (
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// edgeStep is how far an arrow key moves an edge, and edgeHold how wide
// the strip that takes the pointer is.
const (
	edgeStep = 16
	edgeHold = 6
)

// edgeDrag is the drag of an edge going on: the edge's key, the width it
// had as the pointer pressed it, and how far the pointer went since.
type edgeDrag struct {
	key   string
	from  float32
	moved float32
}

// sizeEdge is an edge the user drags: its key and label, the width of the
// part it sizes as it shows now, its limits and the width its layout gives
// it, which way moving toward the end of the line widens it (+1 or -1),
// and what keeps the width the user chose, 0 for the layout's.
type sizeEdge struct {
	key, label  string
	shown       float32
	lo, hi, def float32
	grows       float32
	keep        func(width int)
}

// width returns v within the edge's limits, as the whole DIPs it keeps:
// 0 where that is the layout's own width.
func (e sizeEdge) width(v float32) int {
	v = min(max(v, e.lo), e.hi)
	if int(math.Round(float64(v))) == int(math.Round(float64(e.def))) {
		return 0
	}
	return int(math.Round(float64(v)))
}

// edge builds the strip of e, in the element el, which the caller placed
// just inside the part it sizes, at its side of the main pane.
func (s *shell) edge(el ui.Element, e sizeEdge) {
	// Moving the pointer toward the right widens the part where the line
	// reads that way, and e.grows says toward its end.
	c := ui.Current()
	toRight := e.grows
	if c.Direction() == ui.RightToLeft {
		toRight = -toRight
	}
	// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
	el.Cursor(style.CursorResizeEW).Focusable().Role(ui.RoleSplitter).Label(e.label).Range(float64(e.lo), float64(e.hi), float64(e.shown))
	// TODO(mygo 1.0): Dragged is gone: .OnPointer gets the moves of a press on the element (Kind ui.PointerMove, X and Y in its box) wherever the pointer goes; .Draggable(offset, ui.DraggableOptions{…}) moves it with a *ui.Signal[ui.Point]
	dx, _, held := el.Dragged()
	d := &s.edgeGrab
	switch {
	case held && d.key != e.key:
		*d = edgeDrag{key: e.key, from: e.shown}
	case !held && d.key == e.key:
		// The pointer let go: the width it chose is kept in the file.
		*d = edgeDrag{}
		s.save()
	}
	if held && dx != 0 {
		d.moved += dx
		e.keep(e.width(d.from + toRight*d.moved))
	}
	to := func(v float32) {
		e.keep(e.width(v))
		s.save()
	}
	el.OnShortcut(0, ui.KeyRight, func() { to(e.shown + toRight*edgeStep) })
	el.OnShortcut(0, ui.KeyLeft, func() { to(e.shown - toRight*edgeStep) })
	el.OnShortcut(0, ui.KeyHome, func() { to(e.lo) })
	el.OnShortcut(0, ui.KeyEnd, func() { to(e.hi) })
	// TODO(mygo 1.0): DoubleClicked() is gone: use .OnPointer and the event's click count
	if el.DoubleClicked() {
		e.keep(0)
		s.save()
	}
	k := &s.lk
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hot := held || el.Hovered() || el.FocusVisible()
	// The line shows on the strip's outer side, where the part meets the
	// main pane: toward the end of the line, or its start.
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		if !hot {
			return
		}
		x := r.X
		if toRight > 0 {
			x = r.X + r.W - 2
		}
		p.Fill(ui.Rect{X: x, Y: r.Y, W: 2, H: r.H}, k.accent, 0)
	})
}

// sidebarEdge is the strip the pointer drags to resize the sidebar, at its
// inner side, over the pane that holds the rail (the window's body), for a
// sidebar that isn't folded.
func (s *shell) sidebarEdge() {
	if s.phone.on || s.railFolded() {
		return
	}
	swapped := s.set.SwapSides
	x := s.railWidth() - edgeHold
	el := ui.Box().Key("rail-edge").Style(style.Position(style.Absolute), style.Top(0), style.Height(style.Fill), style.Width(edgeHold))
	// The rail is at the start of the line, and at its end swapped.
	grows := float32(1)
	if swapped {
		// TODO(mygo 1.0): .End is an attribute now: put s.InsetEnd(…) in the element's Style, given a signal or a function of the state
		el.End(x)
		grows = -1
	} else {
		// TODO(mygo 1.0): .Start is an attribute now: put s.InsetStart(…) in the element's Style, given a signal or a function of the state
		el.Start(x)
	}
	s.edge(el, sizeEdge{key: "rail", label: locales.ArrangeResizeSidebar(), shown: s.railWidth(),
		lo: settings.MinSidebarWidth, hi: settings.MaxSidebarWidth, def: s.lk.rail, grows: grows,
		keep: func(w int) { s.set.SidebarWidth = w }})
}

// panelEdge is the strip the pointer drags to resize the side panel, at
// its inner side, over the row that holds it and the main pane.
func (s *shell) panelEdge() {
	if !s.sidePanelShown() {
		return
	}
	margin := float32(0)
	if s.lk.floating {
		margin = floatMargin
	}
	x := s.panelWidth() + margin - edgeHold
	el := ui.Box().Key("panel-edge").Style(style.Position(style.Absolute), style.Top(0), style.Height(style.Fill), style.Width(edgeHold))
	// The panel is at the end of the line, and at its start swapped.
	grows := float32(-1)
	if s.set.SwapSides {
		// TODO(mygo 1.0): .Start is an attribute now: put s.InsetStart(…) in the element's Style, given a signal or a function of the state
		el.Start(x)
		grows = 1
	} else {
		// TODO(mygo 1.0): .End is an attribute now: put s.InsetEnd(…) in the element's Style, given a signal or a function of the state
		el.End(x)
	}
	s.edge(el, sizeEdge{key: "panel", label: locales.ArrangeResizePanel(), shown: s.panelWidth(),
		lo: settings.MinPanelWidth, hi: settings.MaxPanelWidth, def: s.lk.panel, grows: grows,
		keep: func(w int) { s.set.PanelWidth = w }})
}
