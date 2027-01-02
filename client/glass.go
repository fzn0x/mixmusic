package main

// The Glass layout (#1479): one ground behind the whole window, the
// theme's, or the moving cover, and glass over it (#1716). The panels that
// stay lie on the ground, which is soft already, and take a little light and a
// rim, which cost nothing. On a computer the pages run under the top bar and
// the player bar: the player bar is a lens, which bends what is at its edge and
// blurs the rest, as the menus the app draws, the toasts and the dialogs are
// over what they open on. Phones, tablets and computers without a GPU have the
// tints alone, nearly solid, and Reduce transparency and Lighter on
// battery make them solid.
//
// The radii, the gaps and the top bar's blur are after Lyric Glow's, by
// MatiuxXcd, which builds on Lucid, by drago-oo, and the player bar's shadow
// after Clarity's, by Al Farrizi, themes under the MIT license
// (docs/license.md). The lens is MyGo's glass effect.

import (
	"image/color"
	"math"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
)

const (
	// glassMargin is the room around the Glass layout's player bar.
	glassMargin = 16
	// barBlur, menuBlur and topBlur are how far the glass of the player
	// bar, of what opens over the window, and of the top bar blur what is
	// under them.
	barBlur, menuBlur, topBlur = 9, 14, 24
	// topFade is how far under the top bar a page fades.
	topFade = 20
	// glassLeast is the least opaque a pane's tint is, and glassNoBlur the
	// least where nothing blurs what is under it.
	glassLeast, glassNoBlur = 0.72, 0.94
	// glassBarRadius is the radius of the player bar.
	glassBarRadius = 26
	// barFoot is the room under a page's last row (pageScroll).
	barFoot = 64
	// focusRoom is the room a control that takes the focus keeps from the
	// bars.
	focusRoom = 12
)

// glassSurfaces makes p's surfaces sheets of clear glass, for the ground of the
// Glass layout to show through with its own colours: a little of the ink's
// light on a dark ground, and white with a dark edge on a light one, or a little
// of the ink on a white one. The muted
// text comes nearer the text, to read on a ground with more light, and the
// colours of words and marks as far as they take to read on the worst of it. It
// returns the lens of the panes, and that worst.
func (p *palette) glassSurfaces(dark bool) (l lens, worst color.NRGBA) {
	p.muted = mix(p.muted, p.text, 0.5)
	if dark {
		p.surface2 = p.glassFill(dark, 0.11, p.muted)
		p.surface = alpha(p.text, 0.6*float64(p.surface2.A)/255)
		p.border = alpha(p.text, 0.13)
	} else {
		p.surface, p.surface2 = alpha(white, 0.42), alpha(white, 0.62)
		if luminance(p.bg) > 0.945 { // with all of Material's, which follow the cover
			// White on white shows nothing: a little of the ink instead.
			p.surface, p.surface2 = p.glassFill(dark, 0.035, p.muted), p.glassFill(dark, 0.055, p.muted)
		}
		p.border = alpha(p.text, 0.14)
	}
	l = lensOf(over(p.text, p.bg), over(p.muted, p.bg), dark)
	worst = p.glassWorst(dark, l)
	p.danger = readableAt(p.danger, worst, 4.5)
	p.youtube, p.spotify = readableAt(p.youtube, worst, 3), readableAt(p.spotify, worst, 3)
	return l, worst
}

// glassVeil is how much of the ground's colour lies over the cover behind the
// pages.
func glassVeil(dark bool) float64 {
	if dark {
		return 0.2
	}
	return 0.4
}

// glassGround is the lightest that the cover gets behind the pages in a dark
// theme, and the darkest in a light one: a white cover, or a black one, as far
// as the inks read on it (groundReadable), under the veil.
func (p *palette) glassGround(dark bool) color.NRGBA {
	cover := black
	if dark {
		cover = white
	}
	return over(alpha(p.bg, glassVeil(dark)), groundReadable(cover, groundInks{bg: p.bg, text: p.text, muted: p.muted}))
}

// glassWorst is the least that p's inks read on: glassGround, a dark theme's
// sheet on it, which is lighter, or the panes, of the glass l.
func (p *palette) glassWorst(dark bool, l lens) color.NRGBA {
	worst := p.glassGround(dark)
	if dark {
		worst = over(p.surface2, worst)
	}
	l.each(func(c color.NRGBA) bool {
		if (luminance(c) > luminance(worst)) == dark {
			worst = c
		}
		return true
	})
	return worst
}

// glassFill is a sheet of most of the ink, light on a dark ground and dark on a
// light one, or as much of it as lets the text and sub read on the sheet over
// the worst ground.
func (p *palette) glassFill(dark bool, most float64, sub color.NRGBA) color.NRGBA {
	ground := p.glassGround(dark)
	for a := most; ; a -= 0.005 {
		fill := alpha(p.text, max(a, 0))
		if a <= 0 || (groundInks{text: p.text, muted: sub}).readOn(over(fill, ground)) {
			return fill
		}
	}
}

// glassChosen is the sheet that what is chosen lies on, its ink and its quieter
// one: lighter than the others in a dark theme. In a light one, where white
// sheets lie on a ground that may be white, it is darker, and its ink the
// accent's.
func (p *palette) glassChosen(dark bool) (fill, ink, sub color.NRGBA) {
	sub = mix(p.muted, p.text, 0.75)
	if dark {
		return p.glassFill(dark, 0.22, sub), p.text, sub
	}
	fill = p.glassFill(dark, 0.14, sub)
	return fill, readableAt(p.accent, over(fill, p.glassGround(dark)), 4.5), sub
}

// glassTonal is the sheet of the buttons and the chips.
func (p *palette) glassTonal(dark bool) color.NRGBA {
	if dark {
		return p.surface2
	}
	return p.glassFill(dark, 0.06, p.muted)
}

// rimmed gives e the light that a sheet of glass catches along its edge, in the
// Glass layout: a line at its top, and a fainter one all around. In the high
// contrast form it has a border.
func (k *look) rimmed(e ui.Element) {
	k.outlined(e)
	if k.glass {
		e.Style(glassRim(k.dark))
	}
}

// glassRim is that light, on a dark ground or a light one.
func glassRim(dark bool) style.Attr {
	top, around := style.RGBA(255, 255, 255, 0.2), style.RGBA(255, 255, 255, 0.07)
	if !dark {
		// On a white ground, only its dark edge shows.
		top, around = style.RGBA(255, 255, 255, 0.9), style.RGBA(0, 0, 0, 0.1)
	}
	return style.Shadow(style.BoxShadow{Y: 1, Color: top, Inset: true}, style.BoxShadow{Spread: 1, Color: around, Inset: true})
}

// glassTint is face as the tint of a pane: as translucent as lets text and
// muted read on it at 4.5:1 whatever shows through it, a white cover or a
// black one.
func glassTint(face, text, muted color.NRGBA) color.NRGBA {
	g := groundInks{text: text, muted: muted}
	for a := int(math.Ceil(255 * glassLeast)); a < 255; a++ {
		face.A = uint8(a)
		if g.readOn(over(face, white)) && g.readOn(over(face, black)) {
			return face
		}
	}
	face.A = 255
	return face
}

// paneBlurs tells whether the glass p paints blurs what is under it, which
// takes a GPU, and more of a phone's than it is worth. It is a variable for
// tests, whose windows draw on none.
var paneBlurs = func(p *ui.Painter) bool { return !onPhone && p.Accelerated() }

// pane is the glass of the Glass layout: a lens over what is under it, or a
// tint where nothing blurs, solid while the computer asks for less transparency,
// or saves its battery.
type pane struct {
	s    *shell
	blur float32
	tint style.Color
}

// PaintMaterial paints the pane over box, rounded by radii.
func (g pane) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	tint := g.tint
	switch {
	case p.Preferences().ReduceTransparency || ui.Untrack(g.s.saving):
		tint.A = 255
	case !paneBlurs(p):
		tint.A = max(tint.A, uint8(math.Round(255*glassNoBlur)))
	default:
		g.s.lk.lens.paint(p, box, radii, g.blur)
		return
	}
	p.FillRadii(box, radii, tint)
}

// lens is the glass of the panes: what is under one shows blurred, bent along
// its edge as through the rim of a lens, its lights brought between low and
// high and its colours kept, for the text on it to read whatever passes under.
type lens struct {
	low, high, curve, colour float32
	rim, sheen               float32
}

const (
	// lensEdge is how much of a pane's edge bends what is under it, in DIPs,
	// and lensBends how far, in shares of that.
	lensEdge, lensBends = 26, 1.7
)

// lensOf is the clearest glass that text and muted read on at 4.5:1, over
// every colour.
func lensOf(text, muted color.NRGBA, dark bool) lens {
	l := lens{low: 0.08, high: 0.6, rim: 0.55, sheen: 0.03}
	if !dark {
		l = lens{low: 0.4, high: 0.97, rim: 0.5, sheen: 0.3}
	}
	g := groundInks{text: text, muted: muted}
	for {
		// The narrower it is, the steeper: what is dark, or light on a light
		// ground, keeps its own light and colours through the glass, and only
		// the rest comes nearer to it.
		wide := l.high - l.low
		if l.curve, l.colour = 0.9/wide, 0.5/wide; !dark {
			l.curve = 1
		}
		if wide <= 0.03 || l.reads(g) {
			return l
		}
		if dark {
			l.high -= 0.01
		} else {
			l.low += 0.01
		}
	}
}

// reads tells whether g's inks read on the glass over every colour.
func (l lens) reads(g groundInks) bool { return l.each(g.readOn) }

// each calls fn with what the glass makes of colours from all over, without its
// sheen and under the most of it, until fn returns false, which it tells.
func (l lens) each(fn func(c color.NRGBA) bool) bool {
	const steps = 6
	sheen := alpha(white, float64(l.sheen))
	for i := range steps + 1 {
		for j := range steps + 1 {
			for k := range steps + 1 {
				c := l.shows([3]float32{float32(i) / steps, float32(j) / steps, float32(k) / steps})
				if !fn(c) || !fn(over(sheen, c)) {
					return false
				}
			}
		}
	}
	return true
}

// shows is what the glass makes of c, as glass.Effect draws it, under the sheen
// that lies over it (paint).
func (l lens) shows(c [3]float32) color.NRGBA {
	y := 0.2126*c[0] + 0.7152*c[1] + 0.0722*c[2]
	light := l.low + (l.high-l.low)*(1-float32(math.Pow(float64(max(1-y, 0)), float64(l.curve))))
	by := (l.high - l.low) * l.colour
	at := func(v float32) uint8 { return uint8(math.Round(255 * float64(min(max(light+(v-y)*by, 0), 1)))) }
	return color.NRGBA{R: at(c[0]), G: at(c[1]), B: at(c[2]), A: 255}
}

// paint paints the glass over box, rounded by radii.
func (l lens) paint(p *ui.Painter, box ui.Rect, radii [4]float32, blur float32) {
	k := p.Scale()
	edge := min(lensEdge, box.H/2, box.W/2) * k
	const light = 1.15 // radians: from above, a little from the left
	p.Effect(glass.Effect, box, radii, blur*k, [5][4]float32{
		{edge, lensBends * edge, l.rim, 1.1 * k},
		{},
		{l.low, l.high, l.curve, l.colour},
		{float32(math.Cos(light)), float32(math.Sin(light))},
		{},
	})
	p.FillGradient(box, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{Color: style.RGBA(255, 255, 255, l.sheen), At: 0}, {Color: style.RGBA(255, 255, 255, 0.15*l.sheen), At: 0.45}, {Color: style.RGBA(255, 255, 255, 0), At: 1},
	}}, radii[0])
}

// railFill is the fill of the rail: the ground's, or none in the Glass
// layout, whose ground lies behind it.
func (k *look) railFill() style.Color {
	if k.glass {
		return k.surface
	}
	return k.bg
}

// veiled is paint, the moving cover, under a veil of the ground's colour, for
// the pages, whose lists and links ask for a calmer ground than Now playing's.
func (s *shell) veiled(paint func(p *ui.Painter, r ui.Rect)) func(p *ui.Painter, r ui.Rect) {
	veil := s.lk.bg.Alpha(float32(glassVeil(s.lk.dark)))
	return func(p *ui.Painter, r ui.Rect) {
		paint(p, r)
		p.Fill(r, veil, 0)
	}
}

// menuFace is the face of the menus the app draws, and of what else floats
// over the page: the theme's raised surface, or the Glass layout's pane.
func (s *shell) menuFace(e ui.Element) {
	k := &s.lk
	if !k.glass {
		e.Style(style.Radius(k.radiusSm), style.Background(k.raised), style.BorderWidth(k.line), style.BorderColor(k.border))
		return
	}
	e.Style(style.Radius(k.radiusMd)).Material(pane{s: s, blur: menuBlur, tint: k.pane})
}

// glassBar has bar, the player bar, float over the foot of the window as a
// pane, which the page passes under.
func (s *shell) glassBar(bar ui.Element) {
	k := &s.lk
	shade := float32(0.16)
	if k.dark {
		shade = 0.45
	}
	bar.Style(style.Radius(glassBarRadius),
		style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 40, Spread: -8, Color: style.RGBA(0, 0, 0, shade)}))
	if s.underBars() {
		bar.Style(style.Position(style.Absolute), style.Bottom(k.margin),
			style.Left(func() float32 { left, _ := s.railSide(); return left + k.margin }),
			style.Right(func() float32 { _, right := s.railSide(); return right + k.margin }))
	} else {
		bar.Style(style.Margin(0, k.margin, k.margin))
	}
	takesPresses(bar)
	bar.Material(pane{s: s, blur: barBlur, tint: k.pane})
	s.repaintGlass(bar, nil)
}

// takesPresses has bar, which lies over the page, take the presses and the
// wheel on its empty parts: MyGo gives those of what takes no pointer to what
// is under it, a track of the page.
func takesPresses(bar ui.Element) { bar.OnHover(func(bool) {}) }

// repaintGlass paints e, a pane that stays, again as what it follows, if
// anything, changes, and as the computer starts or stops saving its battery.
func (s *shell) repaintGlass(e ui.Element, follows func() bool) {
	ui.Effect(func() {
		if follows != nil {
			follows()
		}
		s.saving()
		e.Repaint()
	})
}

// underBars tells whether the pages run under the top bar and the player
// bar: in the Glass layout, on a computer, in a window as wide as the whole
// layout takes. A phone's screen has bars of its own, and in two panes
// (tablet.go) the pages have no room to give.
func (s *shell) underBars() bool {
	return s.lk.glass && !onPhone && !s.lk.phone && !s.twoPanes
}

// topRoom is how much of the top of a page the top bar lies over, and
// footRoom how much of its foot the player bar does, with the room around
// it. A binding follows them.
func (s *shell) topRoom() float32 {
	if !s.underBars() {
		return 0
	}
	return s.topBarHeight()
}

func (s *shell) footRoom() float32 {
	if !s.underBars() {
		return 0
	}
	return s.lk.barRoom()
}

// pageInsets is how much of the box of a page the bars lie over: its whole
// top and foot room, or none while something is dragged (dragged). MyGo scrolls
// a page as a drag nears the edges of its box, which run under the bars: the
// box is between them then, and what it shows stays where it is.
func (s *shell) pageInsets() style.Edges {
	if s.draggedSig().Get() {
		return style.Edges{}
	}
	return style.Pad(s.topRoom(), 0, s.footRoom())
}

// draggedSig is whether something in the window is dragged (dragged).
func (s *shell) draggedSig() *ui.Signal[bool] {
	if s.draggedOn == nil {
		s.draggedOn = ui.NewSignal(false)
	}
	return s.draggedOn
}

// dragged notes that a row of the app starts being dragged, or stops, for the
// page to scroll under the drag (pageInsets).
func (s *shell) dragged(on bool) { s.draggedSig().Set(on) }

// hoverDrags has the hover follow the pointer while something is dragged, in
// every frame that shows it at a new place. MyGo's beta.20 leaves the hover on
// the item dragged until the drag ends (egoist/mygo#5172): its buttons and its
// tint stay, and no other item gets them. It looks for what is under the pointer
// anew as an element starts or stops letting the pointer through, which an empty
// box of no size does here, and which asks for no frame.
func (s *shell) hoverDrags() {
	if onPhone {
		return
	}
	box, through := ui.Box().Key("drag-hover").Style(style.Position(style.Absolute)), false
	ui.AfterFrame(func() {
		if s.draggedSig().Peek() {
			through = !through
			box.PassThrough(through)
		}
	})
}

// topBarHeight is how high the top bar is: as the window's own bar, where
// it lies over the content, or 48.
func (s *shell) topBarHeight() float32 {
	return max(ui.Current().TitleBar().Get().Height, s.lk.topTall())
}

// clearBars has page, a page's scroll container, start under the top bar and
// end above the player bar, and its scroll bar run between them.
func (s *shell) clearBars(page ui.Element) {
	if !s.underBars() {
		return
	}
	s.turnsPage(page)
	page.Style(style.Padding(s.pageInsets), style.Margin(func() style.Edges {
		if !s.draggedSig().Get() {
			return style.Edges{}
		}
		return style.Pad(s.topRoom(), 0, s.footRoom())
	}))
	ui.Effect(func() { page.ScrollbarInsets(s.pageInsets()) })
}

// pageUnderTop is how much of the glass under the top bar shows, from none
// at the page's top to all of it once the page scrolled topFade.
func (s *shell) pageUnderTop() float32 {
	return min(max(s.shownScroll().Y()/topFade, 0), 1)
}

// shownScroll is where the page shown scrolled, as a binding follows it.
func (s *shell) shownScroll() *ui.ScrollState {
	if pg := s.hereOf(""); pg != nil {
		return s.scrollOf(pg)
	}
	return s.pageScrolled()
}

// rowPinned tells whether a row is pinned under the top bar on the page
// shown: it is solid, and nothing fades under it.
func (s *shell) rowPinned() bool {
	s.shownScroll().Y() // which pins them, those made since too
	if pg := s.hereOf(""); pg != nil {
		for _, p := range pg.pins {
			if p.pinned.Get() {
				return true
			}
		}
	}
	return false
}

// topBlursSig is whether the glass under the top bar blurs the pages.
func (s *shell) topBlursSig() *ui.Signal[bool] {
	if s.topBlurs == nil {
		s.topBlurs = ui.NewSignal(false)
	}
	return s.topBlurs
}

// topGlass is the glass between the pages and the top bar: it blurs what
// scrolls under the bar, and lies the window's ground over it (topVeil).
func (s *shell) topGlass() {
	c := ui.Current()
	depth := ui.NewMemo(s.pageUnderTop)
	e := s.overPages("top-glass").Style(style.Height(s.topRoom))
	e.Draw(func(p *ui.Painter, r ui.Rect) {
		blurs := paneBlurs(p) && !p.Preferences().ReduceTransparency && !ui.Untrack(s.saving)
		if blurs != s.topBlursSig().Peek() {
			c.Post(func() { s.topBlursSig().Set(blurs) })
		}
		if blurs && ui.Untrack(depth.Get) > 0 {
			glass.Blur{Radius: topBlur}.PaintMaterial(p, r, [4]float32{})
		}
	})
	s.repaintGlass(e, func() bool { return depth.Get() > 0 })
	ui.Show(func() bool { return depth.Get() > 0 && s.pageInsets().Top > 0 }, func() { s.topVeil(depth.Get) })
}

// overPages is a box across the top of the pages, beside the side panel, which
// starts under the top bar.
func (s *shell) overPages(key string) ui.Element {
	k := &s.lk
	return ui.Box().Key(key).PassThrough(true).Style(style.Position(style.Absolute), style.Top(0),
		style.Dynamic(func() style.Attr {
			side := float32(0)
			if s.sidePanelShown() {
				side = s.panelWidth() + k.margin
			}
			if s.prefs.Get().SwapSides {
				return style.Of(style.InsetStart(side), style.InsetEnd(0))
			}
			return style.Of(style.InsetStart(0), style.InsetEnd(side))
		}))
}

// topVeil lies the window's ground over what scrolled under the top bar, as
// far as depth goes: as much of the page shows through as the text of the bar
// lets, or none of it where the glass can't blur it, without a GPU or while the
// computer asks for less transparency or saves its battery. It fades out under
// the bar, but over a pinned row, which is solid.
//
// The ground lies over the page, rather than a tint, which would be a box over
// a cover that moves. And the page isn't masked to fade by itself: MyGo draws
// the corners of each card in a masked page on the CPU, again in every frame
// that moves it. The veil's mask holds none, and stays as it is. The ground is
// a group of its own in it, as a mask fades each thing painted, and what lies
// over another in the ground would hide more of the page.
func (s *shell) topVeil(depth func() float32) {
	k := &s.lk
	under := 1 - float32(glassTint(nrgba(k.bg), nrgba(k.text), nrgba(k.muted)).A)/255
	pinned := ui.NewMemo(s.rowPinned)
	height := func() float32 {
		if pinned.Get() {
			return s.topRoom()
		}
		return s.topRoom() + topFade
	}
	// Under the bar's edge, the page takes the wheel, presses and touch.
	veil := s.overPages("top-veil").IgnoreInput(true).Style(style.Height(height))
	ui.Effect(func() {
		solid, bar := style.RGB(0, 0, 0), s.topRoom()/max(height(), 1)
		veil.Mask(ui.Mask{Image: ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: solid, At: 0}, {Color: solid, At: bar}, {Color: solid.Alpha(0), At: 1},
		}}})
	})
	veil.Children(func() {
		// Kept as one picture (Cache), for the mask to fade it as one: an
		// opacity groups what a box holds too, but not once it is 1, as where
		// nothing blurs the page. Neither groups what the box paints itself:
		// the ground is in one of its own.
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Opacity(func() float32 {
			if s.topBlursSig().Get() {
				return depth() * (1 - under)
			}
			return depth()
		})).Children(func() { s.groundOn(ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill))) }).Cache()
	})
}

// glassGround tells whether the moving cover lies behind the whole window,
// on every page: in the Glass layout, while it is the ground chosen there
// for Now playing, and no picture of the user's own is.
func (s *shell) glassGround() bool {
	return s.lk.glass && s.set.GlassGround == settings.GroundMoving && !s.set.Background.Shows()
}

// keepsClear has e, a control of a page, or a text with links, come out from
// under the bars as the keyboard's focus reaches it, or a link in it: MyGo
// scrolls it into the page's box, which runs under them. It follows the focus
// within e, as OnFocus tells of e's own, not of a link's.
func (s *shell) keepsClear(e ui.Element) ui.Element {
	s.notesPlace(e)
	if !s.underBars() {
		return e
	}
	c := ui.Current()
	made := s.frames
	ui.Effect(func() {
		if !e.FocusWithin() {
			return
		}
		s.focused = e
		// Only as a key moves the focus there: not as a click does, which found
		// it, nor as a page made again, wherever it scrolled since, gives the
		// focus back to it, before the frame that shows it.
		if s.keyed && s.frames != made {
			c.Post(s.bringFocusClear)
		}
	})
	return e
}

// clearFrames is how many frames what MyGo scrolls to is brought clear after:
// it scrolls there in the first, and the second knows where that left the page,
// and how much a new page shows.
const clearFrames = 2

// bringFocusClear brings what has the focus (keepsClear) out from under the
// bars: unless it is beside the page, or in what shows over it, as a menu made
// in it.
func (s *shell) bringFocusClear() {
	pg := s.hereOf("")
	if pg == nil || !s.focused.Valid() || !pg.content.FocusWithin() || ui.Current().FocusInOverlay() {
		return
	}
	if top, bottom, ok := downPageOf(pg, s.focused); ok {
		s.bringClear(pg, top, bottom)
	}
}

// focusMoved has e, a part of a page being made, as a row that a key moved down
// a list or a field to type in, take the focus, and come out from under the
// bars.
func (s *shell) focusMoved(e ui.Element) {
	e.AutoFocus()
	s.clearsFocus(e)
}

// focusOn gives the focus to e, a part of the page shown that a command goes
// to, out from under the bars.
func (s *shell) focusOn(e ui.Element, options ...ui.FocusOptions) {
	e.Focus(options...)
	s.clearsFocus(e)
}

// clearsFocus has e, which takes the focus, or what a page made again gives it
// to in its place, come out from under the bars once it is laid out.
func (s *shell) clearsFocus(e ui.Element) {
	if s.underBars() {
		s.focused, s.focusLeft = e, clearFrames
		e.Repaint()
	}
}

// linkedText is a text of a page with links in it, which come out from under
// the bars as the text does: MyGo tells the text's focus, not a link's.
func (s *shell) linkedText(fill func()) ui.Element { return s.keepsClear(ui.RichText(fill)) }

// scrollTo scrolls the page to e, a part of it, as o says, and out from under
// the bars, once it is laid out: to where it was, if the page was made again
// by then.
func (s *shell) scrollTo(e ui.Element, o ui.ScrollIntoViewOptions) {
	e.ScrollIntoView(o)
	if !s.underBars() {
		return
	}
	var top, bottom float32
	left, laid := clearFrames, false
	s.clearNext = func() bool {
		pg := s.hereOf("")
		if pg == nil {
			return true
		}
		if from, to, ok := downPageOf(pg, e); ok {
			top, bottom, laid = from, to, true
		}
		if left--; left > 0 {
			return false
		}
		if laid {
			s.bringClear(pg, top, bottom)
		}
		return true
	}
	e.Repaint()
}

// bringClear scrolls pg, the page shown, as little as brings what lies from
// top to bottom down it out from under the bars.
func (s *shell) bringClear(pg *pageHere, top, bottom float32) {
	if pg.view <= 0 {
		return
	}
	sc := s.scrollOf(pg)
	at := sc.Y()
	if bottom+focusRoom > at+pg.view {
		at = min(bottom+focusRoom-pg.view, sc.MaxY())
	}
	if top-focusRoom < at {
		at = max(top-focusRoom, 0) // its top first, of what is taller than the page shows
	}
	if at != sc.Y() {
		sc.ScrollTo(0, at)
	}
}

// pageKeys notes whether the last input was a key (keepsClear), counts the
// frames (clearFrames), and has Page Up, Page Down and Space turn the page by
// what shows of it between the bars: MyGo turns it by its whole box, which runs
// under them, and what they hid would go by unseen. root sees the input before
// the page does.
func (s *shell) pageKeys(root ui.Element) {
	s.focusIn = root.FocusWithin
	if !s.underBars() {
		return
	}
	c := ui.Current()
	ui.AfterFrame(func() {
		s.frames++
		if s.focusLeft > 0 {
			if s.focusLeft--; s.focusLeft == 0 {
				s.bringFocusClear()
			}
		}
		if s.clearNext != nil && s.clearNext() {
			s.clearNext = nil
		}
		if s.focusLeft > 0 || s.clearNext != nil {
			root.Repaint() // which makes the next
		}
	})
	s.rootHears = append(s.rootHears, func(ev ui.InputEvent) {
		switch ev.Kind {
		case ui.InputKeyDown:
			s.keyed = true
		case ui.InputPointerDown:
			s.keyed = false
		}
		if ev.Kind != ui.InputKeyDown || ev.Key != ui.KeyPageDown && ev.Key != ui.KeyPageUp && ev.Key != ui.KeySpace {
			return
		}
		pg := s.hereOf("")
		if pg == nil || pg.view <= 0 {
			return
		}
		sc := s.scrollOf(pg)
		from, top := sc.Y(), pg.content.LayoutBounds().Y
		c.Post(func() {
			// sc tells where the page is in the next frame: its content is
			// there already.
			step := pg.step()
			switch moved := top - pg.content.LayoutBounds().Y; {
			case moved > step:
				sc.ScrollTo(0, from+step)
			case moved < -step:
				sc.ScrollTo(0, from-step)
			}
		})
	})
}

// step is how far a key turns the page: by what shows of it, less a line of the
// last one, as MyGo keeps.
func (pg *pageHere) step() float32 { return max(pg.view-40, pg.view/2) }

// turnsPage has Page Up, Page Down and Space turn page, under the pointer,
// while nothing has the focus: root hears none of the keys then (pageKeys). A
// command the user gave the key to keeps it, and a scroller of its own in the
// page, under the pointer (keysScroll), scrolls by it as far as it goes.
func (s *shell) turnsPage(page ui.Element) {
	over := ui.NewSignal(false)
	page.OnHover(over.Set)
	type key struct {
		mods ui.Modifiers
		key  ui.Key
	}
	keys := [...]key{{0, ui.KeyPageDown}, {0, ui.KeySpace}, {0, ui.KeyPageUp}, {ui.Shift, ui.KeySpace}} // two down, two up
	type ways struct{ down, up bool }
	ui.DynamicOn(func() (free [len(keys)]bool) {
		if !over.Get() || s.focusIn() {
			return free
		}
		s.prefs.Get()
		for i, k := range keys {
			free[i] = !s.keyBound(k.mods, k.key)
		}
		return free
	}, func(free [len(keys)]bool) {
		if free == [len(keys)]bool{} {
			return
		}
		ui.DynamicOn(func() ways {
			in := s.overInnerSig().Get()
			return ways{down: in == nil || in.Y() >= in.MaxY()-0.5, up: in == nil || in.Y() <= 0.5}
		}, func(goes ways) {
			for i, k := range keys {
				on, by := goes.down, float32(1)
				if i >= 2 {
					on, by = goes.up, -1
				}
				if !on || !free[i] {
					continue
				}
				ui.Shortcut(k.mods, k.key, func() {
					if pg := s.hereOf(""); pg != nil && pg.view > 0 {
						sc := s.scrollOf(pg)
						sc.ScrollTo(0, max(0, min(sc.Y()+by*pg.step(), sc.MaxY())))
					}
				})
			}
		})
	})
}

// innerScroller is keysScroll of list, a scroller of its own that box holds in
// the page.
func (s *shell) innerScroller(box, list ui.Element) {
	if s.underBars() {
		at := ui.NewScrollState()
		list.TrackScroll(at)
		s.keysScroll(box, at)
	}
}

// keysScroll leaves the keys that turn the page to the scroller in it that at
// tracks, while the pointer is over box: as far as it goes (turnsPage).
func (s *shell) keysScroll(box ui.Element, at *ui.ScrollState) {
	if !s.underBars() {
		return
	}
	over := s.overInnerSig()
	box.OnHover(func(on bool) {
		if on {
			over.Set(at)
		} else if over.Peek() == at {
			over.Set(nil)
		}
	})
	ui.OnCleanup(func() {
		if over.Peek() == at {
			over.Set(nil)
		}
	})
}

// overInnerSig is where the scroller in the page that the pointer is over is
// scrolled to (keysScroll), nil for none.
func (s *shell) overInnerSig() *ui.Signal[*ui.ScrollState] {
	if s.overInner == nil {
		s.overInner = ui.NewSignal[*ui.ScrollState](nil)
	}
	return s.overInner
}

// computerToasts places the toasts of a computer's window: as every window's
// (messages), or, in the Glass layout, panes of its glass, above the player
// bar.
func (s *shell) computerToasts() {
	if !s.lk.glass {
		if s.glassToasts {
			// Another layout was chosen.
			s.messages()
			s.glassToasts = false
		}
		return
	}
	s.glassToasts = true
	k := &s.lk
	ui.ToastViewportBase(func(v ui.Element) {
		v.Style(style.AlignSelf(style.Center), style.Margin(style.AutoMargin, 16, k.barRoom()+16, 16), style.Gap(8), style.Align(style.Center))
	}, func(t ui.ToastParts) {
		ink := k.text
		if t.Type == "error" {
			ink = k.danger // which reads on the panes (glassWorst)
		}
		t.Root.Style(style.Direction(style.Horizontal), style.Align(style.Center), style.Gap(12), style.Padding(10, 16), style.MaxWidth(480), style.TextColor(ink),
			style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 32, Spread: -8, Color: style.RGBA(0, 0, 0, 0.4)}))
		s.menuFace(t.Root)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(t.Title).Style(style.FontWeight(style.Medium))
			if t.Description != "" {
				ui.Text(t.Description).Style(style.TextColor(k.muted))
			}
		})
		if t.Action != "" {
			b := s.pointerKeys(t.ActionButton()).Style(style.Padding(6, 12), style.NoShrink(true), style.Radius(k.round(32)), style.Cursor(style.CursorPointer),
				style.Background(k.tonalFill), style.TextColor(k.tonalInk), s.hover(style.Background(k.hover)))
			b.Children(func() { ui.Text(k.sentence(t.Action)).Style(k.labelAttr()) })
			s.messageButton(t.ID, b)
		}
	})
}
