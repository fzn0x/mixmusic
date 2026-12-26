package main

// The high contrast form of every theme (#1615), while the system asks for one
// or the settings do: solid grounds, the muted text as strong as the rest,
// borders of 2 DIPs, a wide ring around what has the focus, and no cover, light
// or pattern under the words. The theme keeps its hues, moved as far as they
// take to read at strongText on every ground.

import (
	"image/color"
	"slices"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

const (
	// strongText is the least contrast of text in the high contrast form,
	// WCAG 1.4.6's (AAA), and strongLine that of borders.
	strongText, strongLine = 7, 4.5
	// strongGround is the least contrast of the ground with black or white,
	// whichever the text is nearer to, and strongFace that of the surfaces.
	strongGround, strongFace = 18, 15
	// strongRing is how wide the ring around what has the focus is, in DIPs.
	strongRing = 4
	// strongDisabled is how opaque what is disabled is.
	strongDisabled = 0.7
)

// systemContrast tells whether the system asks for more contrast. It is a
// variable for tests.
var systemContrast = func() bool { return mygo.Theme.Preferences().HighContrast }

// strongOf tells whether set asks for the high contrast form, by itself or as
// the system does.
func strongOf(set settings.Settings) bool {
	return set.Contrast == settings.ContrastHigh || set.Contrast == settings.ContrastSystem && systemContrast()
}

// worn are the settings as the look is made of them: Contrast is ContrastHigh or
// ContrastNormal, whichever the system asks for where it follows it.
func (s *shell) worn() settings.Settings {
	set := s.set
	if set.Contrast = settings.ContrastNormal; strongOf(s.set) {
		set.Contrast = settings.ContrastHigh
	}
	return set
}

// strengthen gives p the colours of the high contrast form. Under white tiles
// (Mix) the tiles darken, else the tiles' ink is black or white, as it reads. It
// returns the surface that its inks have the least contrast with.
func (p *palette) strengthen(whiteTiles bool) (worst color.NRGBA) {
	dark := luminance(p.bg) < luminance(p.text)
	ground, ink := white, black
	if dark {
		ground, ink = black, white
	}
	// away moves c toward ground until ink reads on it at ratio.
	away := func(c color.NRGBA, ratio float64) color.NRGBA {
		for t := 0.0; t < 1; t += 0.05 {
			if m := mix(c, ground, t); contrast(ink, m) >= ratio {
				return m
			}
		}
		return ground
	}
	bg := p.bg
	p.bg = away(bg, strongGround)
	p.surface, p.surface2, p.surface3 = away(over(p.surface, bg), strongFace), away(over(p.surface2, bg), strongFace), away(over(p.surface3, bg), strongFace)
	worst = p.bg
	for _, c := range []color.NRGBA{p.surface, p.surface2, p.surface3} {
		if contrast(ink, c) < contrast(ink, worst) {
			worst = c
		}
	}
	p.text = readableAt(over(p.text, p.bg), worst, 12)
	p.muted = p.text
	p.border = readableAt(over(p.border, p.bg), worst, strongLine)
	for _, c := range []*color.NRGBA{&p.accent, &p.danger, &p.success, &p.youtube, &p.spotify} {
		*c = readableAt(*c, worst, strongText)
	}
	p.accentText = inkOn(p.accent)
	if p.tileText = black; whiteTiles || !dark && luminance(p.tiles[0]) < 0.179 {
		p.tileText = white
	}
	for i, t := range p.tiles {
		p.tiles[i] = readableTile(t, p.tileText)
	}
	return worst
}

// readableTile moves the tile t away from ink until ink reads on it at
// strongText.
func readableTile(t, ink color.NRGBA) color.NRGBA {
	to := white
	if luminance(ink) > 0.5 {
		to = black
	}
	for by := 0.0; by < 1; by += 0.05 {
		if m := mix(t, to, by); contrast(ink, m) >= strongText {
			return m
		}
	}
	return to
}

// strengthenLayout takes from k, laid out, what the high contrast form has none
// of: controls are outlined rather than filled, and the Glass layout's panes are
// solid, with its player bar beside the page rather than over it.
func (k *look) strengthenLayout() {
	k.strong, k.line, k.tonal = true, 2, false
	if k.glass {
		k.glass, k.floating, k.margin = false, true, floatMargin
	}
}

// outlined gives e, a panel that floats, the border it has in the high contrast
// form, where no shadow or shade tells it from what is around it.
func (k *look) outlined(e ui.Element) {
	if k.strong {
		e.Style(k.edge())
	}
}

// fieldEdge gives e, a text field or the box around one, the border of the high
// contrast form, and its ring inside its edge while focused, which MyGo rings no
// text field with: radius is e's.
func (k *look) fieldEdge(e ui.Element, focused func() bool, radius float32) {
	if !k.strong {
		return
	}
	k.outlined(e)
	e.FocusRingOffset(-k.theme.FocusRingWidth).DrawOver(func(p *ui.Painter, r ui.Rect) {
		if focused() {
			p.FocusRing(r, radius)
		}
	})
}

// stageLinks makes what fill does, a text with links of the full-screen lyrics,
// whose links take their ink and their ring from the theme, not from the text.
func (s *shell) stageLinks(fill func()) {
	if !s.lk.strong {
		fill()
		return
	}
	t := s.lk.theme
	t.Background, t.Accent, t.Focus = style.RGB(0, 0, 0), stageInk, stageInk
	ui.Themed(&t).Children(fill)
}

// stageRing has e, which takes the focus on the black of the full-screen lyrics,
// wear their ink as its ring in the high contrast form, whose ring is the theme's
// text: as black in a light theme.
func (s *shell) stageRing(e ui.Element) {
	if s.lk.strong {
		e.FocusRingColor(stageInk)
	}
}

// topEdge is the line at the top of a sheet that rises from the foot of a
// phone's window, in the high contrast form: none else.
func (k *look) topEdge() style.Attr {
	if !k.strong {
		return style.Attr{}
	}
	return style.Of(style.BorderWidth(k.line, 0, 0, 0), style.BorderColor(k.border))
}

// edge is the border of a panel that MyGo draws, as k.outlined's: none of its own
// else.
func (k *look) edge() style.Attr {
	if !k.strong {
		return style.Attr{}
	}
	return style.Of(style.BorderWidth(k.line), style.BorderColor(k.border))
}

// aside is how faded a part of the settings set aside shows: as what is disabled
// in the high contrast form.
func (k *look) aside() float32 {
	if k.strong {
		return strongDisabled
	}
	return asideOpacity
}

// quiet is a, how strong a quieter text shows, or all of it in the high contrast
// form.
func (k *look) quiet(a float32) float32 {
	if k.strong {
		return 1
	}
	return a
}

// picked is the tint of a row selected, or, hovered, of one under the pointer:
// fainter in the high contrast form, where its text reads at strongText on it.
func (k *look) picked(hovered bool) style.Color {
	tint, over := float32(0.16), float32(0.24)
	if k.strong {
		tint, over = 0.12, strongTint
	}
	if hovered {
		tint = over
	}
	return k.accent.Alpha(tint)
}

// strongTint is the most accent behind a text that the high contrast form has.
const strongTint = 0.17

// tint is the accent as strong as a, behind a text to mark it, or as strong as
// the high contrast form has it.
func (k *look) tint(a float32) style.Color {
	if k.strong {
		a = min(a, strongTint)
	}
	return k.accent.Alpha(a)
}

// strongEffects are what fx keeps in the high contrast form: what changes the
// titles' letters and the theme's colours, not what is drawn under them.
func strongEffects(fx effects) effects {
	return effects{italic: fx.italic, prompt: fx.prompt, material: fx.material}
}

// contrastRow chooses whether the theme takes the high contrast form.
func (s *shell) contrastRow() {
	title := locales.HighContrastTitle()
	s.row(title, locales.HighContrastDescription(), func() {
		chosen := ui.NewSignal(slices.Index(settings.Contrasts, s.set.Contrast))
		s.segmented("contrast", title, chosen, func() {
			s.set.Contrast = settings.Contrasts[chosen.Peek()]
			s.save()
		}, deviceWords(locales.AppearanceFollowComputer, locales.AppearanceFollowDevice), locales.HighContrastOn(), locales.HighContrastOff())
	}, "contrast", "accessibility", "borders", "vision", "wcag")
}
