package main

import (
	"math"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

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
