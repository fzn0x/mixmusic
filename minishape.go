package main

import (
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(desktopRows, 11, (*shell).miniShapeRow) }

func init() { addSettings("appearance", 45, (*shell).miniSceneSettings) }

// miniSceneSettings are the mini player's rows on an iPad, whose Settings
// have no On the desktop for them (#913): its shape and its video, in a
// group of their own. A computer finds them in On the desktop.
func (s *shell) miniSceneSettings() {
	if !miniScene() {
		return
	}
	s.group(locales.CmdViewMini(), func() {
		s.miniShapeRow()
		s.miniVideoRow()
	})
}

// The shapes of the mini player (#608): a strip without the cover, the bar
// it always was, and a card led by the cover. The window takes the shape
// it is sized for: the shape goes by the size of the player's part of the
// window, never by the panel's, and the window snaps to the nearer shape
// as a drag of its edge ends. Every size here is at 100%; the zoom scales
// them as it does the rest.

const (
	// A strip is 200 by 56 at the least, and 80 high at the most.
	miniStripMinWidth, miniStripMinHeight, miniStripMaxHeight = 200, 56, 80
	// A bar is 180 high at the most (miniArt), from the least the mini
	// player always had, miniMinWidth by miniMinHeight.
	miniBarMaxHeight = miniArt
	// A card is 200 by 200 at the least, and no wider than miniCardRatio
	// times its height.
	miniCardMinWidth, miniCardMinHeight = 200, 200
	miniCardRatio                       = 1.3
	// miniCardInfo is the height of what a card shows under its cover:
	// the title, the artists, the line sung with its credit, the
	// transport and the progress.
	miniCardInfo = 156
	// The sizes a shape opens at, until it keeps its own: the bar's are
	// miniWidth by miniHeight.
	miniStripWidth, miniStripHeight = 360, 64
	miniCardWidth, miniCardHeight   = 280, 280 + miniCardInfo
	// miniCardArt is the size the card's artwork loads at: the cover of a
	// card is wider than a bar's, and resizing the window loads no other
	// image.
	miniCardArt = 360
)

// A size that is within these of a shape's least still fits it: on Windows
// the frameless window's borders take 8 DIPs of the content at each side
// and at the foot, so the window at its least is smaller than that.
const miniSlackWidth, miniSlackHeight = 16, 8

// miniSettle is how long the window's size stays the same before it snaps
// to a shape: a drag of its edge ends.
const miniSettle = 300 * time.Millisecond

// cleanShape is shape, when it is one of the mini player's, else a bar.
func cleanShape(shape string) string {
	switch shape {
	case settings.MiniStrip, settings.MiniCard:
		return shape
	}
	return settings.MiniBar
}

// miniShapeOf is the shape of a player w wide and h high, at 100%: a strip
// up to 80 high, a card from 200 high when it is no more than 1.3 times as
// wide as high, and else a bar. A size between two shapes takes the
// nearer.
func miniShapeOf(w, h float32) string {
	switch {
	case h < (miniStripMaxHeight+miniMinHeight)/2:
		return settings.MiniStrip
	case h >= (miniBarMaxHeight+miniCardMinHeight)/2 && w <= miniCardRatio*max(h, miniCardMinHeight):
		return settings.MiniCard
	}
	return settings.MiniBar
}

// miniFits reports whether a player w wide and h high, at 100%, is a size
// of the shape.
func miniFits(shape string, w, h float32) bool {
	switch cleanShape(shape) {
	case settings.MiniStrip:
		return w >= miniStripMinWidth-miniSlackWidth && h >= miniStripMinHeight-miniSlackHeight && h <= miniStripMaxHeight
	case settings.MiniCard:
		return w >= miniCardMinWidth-miniSlackWidth && h >= miniCardMinHeight-miniSlackHeight && w <= miniCardRatio*h+1
	}
	return w >= miniMinWidth-miniSlackWidth && h >= miniMinHeight-miniSlackHeight && h <= miniBarMaxHeight
}

// miniSnap is the size of the shape nearest to a player w wide and h high,
// at 100%.
func miniSnap(shape string, w, h float32) (float32, float32) {
	switch cleanShape(shape) {
	case settings.MiniStrip:
		return max(w, miniStripMinWidth), min(max(h, miniStripMinHeight), miniStripMaxHeight)
	case settings.MiniCard:
		w, h = max(w, miniCardMinWidth), max(h, miniCardMinHeight)
		if w > miniCardRatio*h {
			h = float32(math.Ceil(float64(w / miniCardRatio)))
		}
		return w, h
	}
	return max(w, miniMinWidth), min(max(h, miniMinHeight), miniBarMaxHeight)
}

// miniShapeSize is the size a shape opens at, at 100%.
func miniShapeSize(shape string) (float32, float32) {
	switch cleanShape(shape) {
	case settings.MiniStrip:
		return miniStripWidth, miniStripHeight
	case settings.MiniCard:
		return miniCardWidth, miniCardHeight
	}
	return miniWidth, miniHeight
}

// miniMaxHeight is the tallest the player of a shape is, at 100%, 0 for no
// limit.
func miniMaxHeight(shape string) float32 {
	switch cleanShape(shape) {
	case settings.MiniStrip:
		return miniStripMaxHeight
	case settings.MiniCard:
		return 0
	}
	return miniBarMaxHeight
}

// miniShapeLabel is the name of a shape, as the menu, the palette and the
// settings call it.
func miniShapeLabel(shape string) string {
	switch cleanShape(shape) {
	case settings.MiniStrip:
		return locales.MiniShapeStrip()
	case settings.MiniCard:
		return locales.MiniShapeCard()
	}
	return locales.MiniShapeBar()
}

// intoWork moves the rectangle r, the window's content, the least that
// keeps it in the work area, where it can be.
func intoWork(r, work mygo.Rectangle) mygo.Rectangle {
	if work.Width <= 0 || work.Height <= 0 {
		return r
	}
	r.X = max(min(r.X, work.X+work.Width-r.Width), work.X)
	r.Y = max(min(r.Y, work.Y+work.Height-r.Height), work.Y)
	return r
}

// miniShapeNow is the shape the mini player's window is sized for: the one
// its frames took in, or the settings' before the first.
func (s *shell) miniShapeNow() string {
	if m := &s.mini; m.shape != "" {
		return m.shape
	}
	return cleanShape(s.set.MiniShape)
}

// miniShape is the shape the frame lays the mini player out in, for a
// window w wide and h high, the player part of it high, at 100%: the shape
// the window is sized for, or while it is dragged to a size that doesn't
// fit it, the shape that size is, which the window takes on as the drag
// ends (settleMini). The shape goes by the player's part of the window,
// not the panel's: a panel keeps the shape.
func (s *shell) miniShape(w, h, part float32) string {
	m := &s.mini
	s.followMiniShape()
	shape := s.miniShapeNow()
	if m.shown == "" && !miniFits(shape, w, part) {
		shape = miniShapeOf(w, part)
	}
	m.live, m.height = shape, h
	s.settleMini(shape, w, part)
	return shape
}

// miniPanelWidth is the width a player w wide takes in the shape with a
// panel beside it, whose player's height, part, stays: a shape's least
// width, and a card's most.
func miniPanelWidth(shape string, w, part float32) float32 {
	switch cleanShape(shape) {
	case settings.MiniStrip:
		return max(w, miniStripMinWidth)
	case settings.MiniCard:
		return max(min(w, float32(math.Floor(miniCardRatio*float64(part)))), miniCardMinWidth)
	}
	return max(w, miniMinWidth)
}

// settleMini ends a drag of the window's edge: once the player's size has
// stayed the same a moment, a size that doesn't fit the shape the window
// has is the shape it is nearest, which the window takes on, and the
// settings keep; sizes between shapes snap to the nearer one. A size that
// fits is kept as the shape's own. With a panel beside the player, only the
// width snaps, and the shape stays.
func (s *shell) settleMini(live string, w, part float32) {
	c := ui.Current()
	m := &s.mini
	if m.win == nil || m.move != nil || !m.begun {
		m.sized = [2]float32{}
		return
	}
	if size := [2]float32{w, part}; size != m.sized {
		m.sized, m.sizedAt = size, c.Now()
	}
	cur := m.shape
	nw, nh := w, part
	fits := false
	if m.shown != "" {
		nw = miniPanelWidth(cur, w, part)
		fits = w >= nw-miniSlackWidth && w <= nw+1
	} else {
		fits = live == cur && miniFits(cur, w, part)
	}
	left := miniSettle - c.Now().Sub(m.sizedAt)
	if fits {
		if left <= 0 {
			if kw, kh, ok := keptMiniSize(cur); !ok || kw != w || kh != part {
				keepMiniSize(cur, w, part)
			}
		}
		return
	}
	if left > 0 {
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(left)
		return
	}
	shape := cur
	if m.shown == "" {
		shape = miniShapeOf(w, part)
		nw, nh = miniSnap(shape, w, part)
	}
	if shape != cur {
		m.shape = shape
		s.set.MiniShape = shape
		s.save()
	}
	m.sized = [2]float32{}
	s.sizeMini(nw, nh)
}

// sizeMini has the window take the player's size w by h at 100%, once this
// frame is drawn, where it stands, kept in the work area, with the panel
// where it is.
func (s *shell) sizeMini(w, h float32) {
	m := &s.mini
	m.win.later(func() {
		z := float64(s.zoomOf())
		r := m.win.content()
		if m.move != nil {
			return
		}
		// With a panel, only the player's width changes: its height stays.
		height := int(math.Round(float64(h) * z))
		if m.shown != "" {
			height = r.Height
		}
		g := intoWork(mygo.Rectangle{X: r.X, Y: r.Y, Width: int(math.Round(float64(w) * z)), Height: height}, m.win.workArea(r))
		s.limitMini()
		if g != r {
			m.win.place(g)
		}
		m.win.invalidate()
	})
}

// followMiniShape has the window take on the shape the settings name, as
// it changes anywhere: from the mini player's menu, the command palette,
// Settings or settings.json.
func (s *shell) followMiniShape() {
	m := &s.mini
	if m.win == nil || !m.begun {
		return
	}
	if want := cleanShape(s.set.MiniShape); want != m.shape {
		s.reshapeMini(want)
	}
}

// reshapeMini has the window take the shape to where it stands, at the
// size that shape was given last, or opens at: the panel, where one shows,
// stays on its side of the player.
func (s *shell) reshapeMini(to string) {
	m := &s.mini
	m.shape = to
	w, h := miniShapeSize(to)
	if kw, kh, ok := keptMiniSize(to); ok {
		w, h = miniSnap(to, kw, kh)
	}
	m.sized = [2]float32{}
	m.win.later(func() {
		z := float64(s.zoomOf())
		r := m.win.content()
		if m.move != nil {
			// Its panel was on its way: where it was asked to be goes.
			r = m.move.placed
			if m.panel == "" {
				m.shown = ""
			}
			m.move = nil
		}
		panel := 0
		if m.shown != "" {
			m.part = h
			panel = int(math.Round(miniPanelHeight * z))
		}
		g := mygo.Rectangle{X: r.X, Y: r.Y, Width: int(math.Round(float64(w) * z)), Height: int(math.Round(float64(h)*z)) + panel}
		if m.shown != "" && !m.below {
			g.Y = r.Y + r.Height - g.Height
		}
		g = intoWork(g, m.win.workArea(r))
		s.limitMini()
		m.win.place(g)
		m.win.invalidate()
	})
}

// pickMiniShape sets the mini player's shape: its window, where it is open,
// takes it on at its next frame (followMiniShape).
func (s *shell) pickMiniShape(shape string) {
	shape = cleanShape(shape)
	if cleanShape(s.set.MiniShape) == shape && !s.set.MiniVideoWindow {
		return
	}
	// A shape is another mode than the video window (#685): picking one
	// turns the window back into the mini player.
	s.set.MiniShape = shape
	s.set.MiniVideoWindow = false
	s.save()
	if s.win != nil && !s.main {
		// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
		s.win.Invalidate()
	}
}

// miniShapeItems are the mini player's menu's choice of its shape.
func (s *shell) miniShapeItems(m *ui.Menu) {
	m.Separator()
	m.Submenu(locales.MiniShape(), func(m *ui.Menu) {
		for _, shape := range settings.MiniShapes {
			m.Item(miniShapeLabel(shape)).Radio(!s.miniVideoNow() && s.mini.live == shape).OnClick(func() {
				s.pickMiniShape(shape)
			})
		}
	})
}

// miniShapeCommands are the command palette's commands that set the mini
// player's shape, and show the mini player where it is closed, so that it
// opens in that shape.
func (s *shell) miniShapeCommands() []command {
	if !hasMini() {
		return nil
	}
	var cmds []command
	for _, shape := range settings.MiniShapes {
		cmds = append(cmds, command{"view.miniShape." + shape, locales.CmdMiniShape(miniShapeLabel(shape)), "", locales.CmdGroupView(), func() {
			s.pickMiniShape(shape)
			s.showMini()
		}})
	}
	return cmds
}

// miniShapeRow is Settings › On the desktop's choice of the mini player's
// shape.
func (s *shell) miniShapeRow() {
	if !hasMini() {
		return
	}
	title := locales.DesktopSettingsMiniShapeTitle()
	s.row(title, locales.DesktopSettingsMiniShapeAbout(), func() {
		labels := make([]string, len(settings.MiniShapes))
		for i, shape := range settings.MiniShapes {
			labels[i] = miniShapeLabel(shape)
		}
		at := slices.Index(settings.MiniShapes, cleanShape(s.set.MiniShape))
		if s.segmented("mini-shape", title, &at, labels...) && at >= 0 {
			s.pickMiniShape(settings.MiniShapes[at])
		}
	}, "mini player shape strip bar card compact cover")
}
