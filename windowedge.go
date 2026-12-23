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
	shown       func() float32
	lo, hi, def float32
	grows       func() float32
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

// edgeMoved tells the window that an edge was moved, as it is dragged, which
// the widths of the parts it sizes follow (paneWidths).
func (s *shell) edgeMoved() {
	v := s.edgeSig()
	v.Set(v.Peek() + 1)
}

// edgeSig counts the moves of the edges.
func (s *shell) edgeSig() *ui.Signal[int] {
	if s.edgeVer == nil {
		s.edgeVer = ui.NewSignal(0)
	}
	return s.edgeVer
}

// edge builds the strip of e, in the element el, which the caller placed
// just inside the part it sizes, at its side of the main pane.
func (s *shell) edge(el ui.Element, e sizeEdge) {
	// Moving the pointer toward the right widens the part where the line
	// reads that way, and e.grows says toward its end.
	c := ui.Current()
	toRight := func() float32 {
		if c.Direction() == ui.RightToLeft {
			return -e.grows()
		}
		return e.grows()
	}
	held, hovered := ui.NewSignal(false), ui.NewSignal(false)
	el.Style(style.Cursor(style.CursorResizeEW)).Focusable().Role(ui.RoleSplitter).Label(e.label).Range(float64(e.lo), float64(e.hi), func() float64 { return float64(e.shown()) })
	// The pointer's press captures it: its moves come as the pointer
	// goes, wherever it is, and tell where it is in the window.
	var from, at float32
	d := &s.edgeGrab
	el.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			if ev.Clicks == 2 {
				e.keep(0)
				s.edgeMoved()
				s.save()
				return
			}
			from, at = e.shown(), ev.Window.X
			*d = edgeDrag{key: e.key, from: from}
			held.Set(true)
		case ui.PointerMove:
			if held.Peek() && d.key == e.key {
				d.moved = ev.Window.X - at
				e.keep(e.width(from + toRight()*d.moved))
				s.edgeMoved()
			}
		case ui.PointerRelease, ui.PointerCancel:
			if held.Peek() {
				// The pointer let go: the width it chose is kept in the file.
				held.Set(false)
				*d = edgeDrag{}
				s.save()
			}
		}
	})
	el.OnHover(func(in bool) { hovered.Set(in) })
	to := func(v float32) {
		e.keep(e.width(v))
		s.edgeMoved()
		s.save()
	}
	el.OnShortcut(0, ui.KeyRight, func() { to(e.shown() + toRight()*edgeStep) })
	el.OnShortcut(0, ui.KeyLeft, func() { to(e.shown() - toRight()*edgeStep) })
	el.OnShortcut(0, ui.KeyHome, func() { to(e.lo) })
	el.OnShortcut(0, ui.KeyEnd, func() { to(e.hi) })
	k := &s.lk
	// The line shows while the strip is held, hovered or focused by keys.
	hot := false
	ui.Effect(func() {
		hot = held.Get() || hovered.Get() || el.FocusVisible()
		el.Repaint()
	})
	// The line shows on the strip's outer side, where the part meets the
	// main pane: toward the end of the line, or its start.
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		if !hot {
			return
		}
		x := r.X
		if toRight() > 0 {
			x = r.X + r.W - 2
		}
		p.Fill(ui.Rect{X: x, Y: r.Y, W: 2, H: r.H}, k.accent, 0)
	})
}

// sidebarEdge is the strip the pointer drags to resize the sidebar, at its
// inner side, over the pane that holds the rail (the window's body), for a
// sidebar that isn't folded.
func (s *shell) sidebarEdge() {
	shown := func() bool {
		s.railWidth()
		return !s.phone.on && !s.railFolded()
	}
	ui.Show(shown, func() {
		// The rail is at the start of the line, and at its end swapped.
		swapped := func() bool { return s.prefs.Get().SwapSides }
		el := ui.Box().Key("rail-edge").Style(style.Position(style.Absolute), style.Top(0), style.Height(style.Fill), style.Width(edgeHold),
			style.Dynamic(func() style.Attr {
				x := s.railWidth() - edgeHold
				if swapped() {
					return style.InsetEnd(x)
				}
				return style.InsetStart(x)
			}))
		s.edge(el, sizeEdge{key: "rail", label: locales.ArrangeResizeSidebar(), shown: s.railWidth,
			lo: settings.MinSidebarWidth, hi: settings.MaxSidebarWidth, def: s.lk.rail,
			grows: func() float32 {
				if s.set.SwapSides {
					return -1
				}
				return 1
			},
			keep: func(w int) { s.set.SidebarWidth = w }})
	})
}

// panelEdge is the strip the pointer drags to resize the side panel, at
// its inner side, over the row that holds it and the main pane.
func (s *shell) panelEdge() {
	// The panel is at the end of the line, and at its start swapped.
	swapped := func() bool { return s.prefs.Get().SwapSides }
	el := ui.Box().Key("panel-edge").Style(style.Position(style.Absolute), style.Top(0), style.Height(style.Fill), style.Width(edgeHold),
		style.Dynamic(func() style.Attr {
			margin := float32(0)
			if s.lk.floating {
				margin = floatMargin
			}
			x := s.panelWidth() + margin - edgeHold
			if swapped() {
				return style.InsetStart(x)
			}
			return style.InsetEnd(x)
		}))
	s.edge(el, sizeEdge{key: "panel", label: locales.ArrangeResizePanel(), shown: s.panelWidth,
		lo: settings.MinPanelWidth, hi: settings.MaxPanelWidth, def: s.lk.panel,
		grows: func() float32 {
			if s.set.SwapSides {
				return 1
			}
			return -1
		},
		keep: func(w int) { s.set.PanelWidth = w }})
}
