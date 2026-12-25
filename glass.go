package main

// The Glass layout (#1479): one ground behind the whole window, the
// theme's, or the moving cover, and frosted glass where something sharp
// passes under a panel. The ground is soft already, and a panel over it
// alone takes a plain tint, which looks the same and costs nothing. On a
// computer the pages run under the top bar and the player bar, which blur
// them; so do the menus the app draws, the toasts and the dialogs, over
// what they open on. Phones, tablets and computers without a GPU have the
// tints alone, nearly solid, and Reduce transparency and Lighter on
// battery make them solid.
//
// The radii, the opacities of the surfaces and of the hairlines, and how
// far the glass blurs are after Lyric Glow's, by MatiuxXcd, which builds on
// Lucid, by drago-oo, and the player bar's shape, border and shadow after
// Clarity's, by Al Farrizi, themes under the MIT license
// (docs/license.md).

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
	barBlur, menuBlur, topBlur = 28, 34, 24
	// topFade is how far under the top bar a page fades.
	topFade = 20
	// glassLeast is the least opaque a pane's tint is, and glassNoBlur the
	// least where nothing blurs what is under it.
	glassLeast, glassNoBlur = 0.72, 0.94
	// barFoot is the room under a page's last row (pageScroll).
	barFoot = 64
	// focusRoom is the room a control that takes the focus keeps from the
	// bars.
	focusRoom = 12
)

// glassSurfaces makes p's surfaces as translucent as the Glass layout has
// them, for its ground to show through: those of a theme of glass keep
// theirs.
func (p *palette) glassSurfaces() {
	p.surface.A = min(p.surface.A, 158)   // 0.62
	p.surface2.A = min(p.surface2.A, 209) // 0.82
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

// pane is the glass of the Glass layout: a tint over what is under it,
// blurred while sharp says something sharp is there, or always for a nil
// one, and solid while the computer asks for less transparency, or saves
// its battery.
type pane struct {
	s     *shell
	blur  float32
	tint  style.Color
	sharp func() bool
}

// PaintMaterial paints the pane over box, rounded by radii.
func (g pane) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	tint := g.tint
	switch {
	case p.Preferences().ReduceTransparency || ui.Untrack(g.s.saving):
		tint.A = 255
	case !paneBlurs(p):
		tint.A = max(tint.A, uint8(math.Round(255*glassNoBlur)))
	case g.sharp == nil || ui.Untrack(g.sharp):
		glass.Blur{Radius: g.blur}.PaintMaterial(p, box, radii)
	}
	p.FillRadii(box, radii, tint)
}

// railFill is the fill of the rail: the ground's, or none in the Glass
// layout, whose ground lies behind it.
func (k *look) railFill() style.Color {
	if k.glass {
		return style.Transparent
	}
	return k.bg
}

// veiled is paint, the moving cover, under a veil of the ground's colour, for
// the pages, whose lists and links ask for a calmer ground than Now playing's.
func (s *shell) veiled(paint func(p *ui.Painter, r ui.Rect)) func(p *ui.Painter, r ui.Rect) {
	veil := s.lk.bg.Alpha(0.4)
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
		e.Style(style.Radius(k.radiusSm), style.Background(k.raised), style.BorderWidth(1), style.BorderColor(k.border))
		return
	}
	e.Style(style.Radius(k.radiusMd), style.BorderWidth(1), style.BorderColor(k.border)).Material(pane{s: s, blur: menuBlur, tint: k.pane})
}

// glassBar has bar, the player bar, float over the foot of the window as a
// pane, which blurs the page while some of it is under it.
func (s *shell) glassBar(bar ui.Element) {
	k := &s.lk
	shade := float32(0.16)
	if k.dark {
		shade = 0.45
	}
	bar.Style(style.Radius(k.radius), style.BorderWidth(1), style.BorderColor(k.border),
		style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 40, Spread: -8, Color: style.RGBA(0, 0, 0, shade)}))
	if s.underBars() {
		bar.Style(style.Position(style.Absolute), style.Left(k.margin), style.Right(k.margin), style.Bottom(k.margin))
	} else {
		bar.Style(style.Margin(0, k.margin, k.margin))
	}
	takesPresses(bar)
	under := ui.NewMemo(s.pageUnderBar)
	bar.Material(pane{s: s, blur: barBlur, tint: k.pane, sharp: under.Get})
	s.repaintGlass(bar, under.Get)
}

// takesPresses has bar, which lies over the page, take the presses and the
// wheel on its empty parts: MyGo gives those of what takes no pointer to what
// is under it, a track of the page.
func takesPresses(bar ui.Element) { bar.OnHover(func(bool) {}) }

// repaintGlass paints e, a pane that stays, again as what is under it
// turns sharp or soft, and as the computer starts or stops saving its
// battery.
func (s *shell) repaintGlass(e ui.Element, sharp func() bool) {
	ui.Effect(func() {
		sharp()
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

// topBarHeight is how high the top bar is: as the window's own bar, where
// it lies over the content, or 48.
func (s *shell) topBarHeight() float32 { return max(ui.Current().TitleBar().Get().Height, 48) }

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
// at the page's top to all of it once the page scrolled topFade, and
// pageUnderBar whether the page has more under the player bar than the
// empty room at its foot.
func (s *shell) pageUnderTop() float32 {
	return min(max(s.shownScroll().Y()/topFade, 0), 1)
}

func (s *shell) pageUnderBar() bool {
	if !s.underBars() {
		return false
	}
	sc := s.shownScroll()
	return sc.MaxY()-sc.Y() > barFoot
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
// rather than take OnFocus, which holds one function, the control's own.
func (s *shell) keepsClear(e ui.Element) ui.Element {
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
func (s *shell) focusOn(e ui.Element) {
	e.Focus()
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
	if !s.underBars() {
		return
	}
	s.focusIn = root.FocusWithin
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
	root.ObserveInput(func(ev ui.InputEvent) {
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

// computerToasts places the toasts of a computer's window: MyGo's, or, in
// the Glass layout, panes of its glass, above the player bar.
func (s *shell) computerToasts() {
	if !s.lk.glass {
		if s.glassToasts {
			// Another layout was chosen.
			ui.ToastViewport(nil)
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
			ink = col(readableAt(nrgba(k.danger), nrgba(k.raised), 4.5))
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
			t.ActionButton().Style(style.Padding(6, 12), style.NoShrink(true), style.Radius(k.round(32)), style.Cursor(style.CursorPointer),
				style.Background(k.tonalFill), style.TextColor(k.tonalInk), s.hover(style.Background(k.hover))).Children(func() {
				ui.Text(k.sentence(t.Action)).Style(k.labelAttr())
			})
		}
	})
}
