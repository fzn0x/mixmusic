package main

// A theme's card in the Marketplace draws a small player in the theme's own
// colours, faces and corners (#1890): the sidebar, its name as a page's
// heading, the tiles, and the player bar, with a line of the full-screen
// lyrics in the theme's own style of them, or Spotlight. Under it, who made
// it: its licence, and what it is based on and its page, with links.

import (
	"image/color"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/colorfile"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// entryTheme is the theme a registry's entry tells of, to draw it. The faces,
// corners and lyrics a registry writes, which may be anybody's, are checked as
// a theme's own are: what doesn't hold is left out, for MixMusic's own.
func entryTheme(e addons.Entry) addons.Theme {
	th := addons.Theme{ID: e.ID, Name: e.Name, Version: e.Version, Author: e.Author, Description: e.Description,
		Scheme: e.Scheme, Colors: e.Colors, Radius: e.Radius}
	if e.Fonts != nil {
		th.Fonts = *e.Fonts
	}
	if th.Validate() != nil {
		th.Fonts, th.Radius = addons.Fonts{}, ""
	}
	if e.Lyrics != nil && e.Lyrics.Validate() == nil {
		l := *e.Lyrics
		th.Lyrics = &l
	}
	return th
}

// entryLook is the look of th, a theme of the registry, made once for each of
// its versions in the layout design and the contrast chosen: a look lists the
// system's fonts, which takes a while, and the cards show in every frame.
func (s *shell) entryLook(th addons.Theme) *look {
	key := th.ID + "\x00" + th.Version + "\x00" + string(s.set.Layout)
	if s.entryLooks == nil || s.entryStrong != s.lk.strong {
		s.entryLooks, s.entryStrong = map[string]*look{}, s.lk.strong
	}
	tk, ok := s.entryLooks[key]
	if !ok {
		l := newLook(settings.Settings{Appearance: settings.Appearance{Theme: th.ID, FontScale: 1, Layout: s.set.Layout, Contrast: s.worn().Contrast}}, []addons.Theme{th}, false, "", colorfile.Colors{})
		tk = &l
		s.entryLooks[key] = tk
	}
	return tk
}

// marketDrawing draws th, a theme of the registry, in its card's preview.
func (s *shell) marketDrawing(th addons.Theme) {
	tk := s.entryLook(th)
	st := lyricStyles[0]
	if th.Lyrics != nil {
		st = themeLyricStyle(th)
	}
	corner := min(tk.radiusSm, 8)
	ui.Column().Key("drawing").Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(tk.bg)).Children(func() {
		ui.Row().Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
			ui.Column().Style(style.Width(30), style.Height(style.Fill), style.Background(tk.surface), style.Padding(10, 0, 0, 0), style.Gap(7), style.Align(style.Center)).Children(func() {
				ui.Box().Style(style.Width(10), style.Height(10), style.Radius(5), style.Background(tk.accent))
				for range 3 {
					ui.Box().Style(style.Width(12), style.Height(3), style.Radius(2), style.Background(tk.muted))
				}
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Padding(10, 10, 6, 10), style.Gap(7)).Children(func() {
				ui.Text(th.Name).Style(style.Font(tk.display), style.FontWeight(style.Weight(tk.titleWeight())), style.FontSize(15), style.TextColor(tk.text), style.SingleLine(true))
				ui.Row().Style(style.Gap(5)).Children(func() {
					for i := range 4 {
						ui.Box().Style(style.Width(30), style.Height(18), style.Radius(corner), style.Background(tk.tile(i)))
					}
				})
			})
		})
		// The player bar, with a line of the lyrics, as the full-screen
		// lyrics set it on the cover's colours under their shade.
		ui.Row().Style(style.Width(style.Fill), style.Height(30), style.Padding(0, 8, 0, 8), style.Gap(8), style.Align(style.Center), style.Background(tk.surface2)).Children(func() {
			ui.Box().Style(style.Width(18), style.Height(18), style.Radius(min(corner, 4)), style.Background(tk.tile(0)))
			ground := col(over(color.NRGBA{A: uint8(255 * st.scrim)}, nrgba(tk.tile(1))))
			ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Height(20), style.Padding(0, 6, 0, 6), style.Radius(min(corner, 4)), style.Align(style.Center), style.Background(ground)).Children(func() {
				ui.Text(th.Name).Style(style.Font(st.family), style.FontWeight(style.Weight(st.weight)), style.FontSize(11), style.TextColor(st.sung(noVoice)), style.SingleLine(true))
			})
			ui.Box().Style(style.Width(16), style.Height(16), style.Radius(8), style.Background(tk.accent))
		})
	})
}

// marketAbout is what screen readers read of a theme's card after its name:
// dark or light, by whom, and whether it is installed.
func marketAbout(e addons.Entry, installed bool) string {
	has := "no"
	if installed {
		has = "yes"
	}
	return locales.MarketplaceCardAbout(e.Scheme, e.Author, has)
}

// marketCredits shows a theme's licence, what it is based on and its page,
// each on a line of its own, with links.
func (s *shell) marketCredits(e addons.Entry) {
	k := &s.lk
	small := func(el ui.Element) { el.Style(style.FontSize(k.captionSize()), style.TextColor(k.muted)) }
	if e.License != "" {
		small(ui.Text(locales.MarketplaceLicense(e.License)))
	}
	if o := e.BasedOn; o != nil {
		small(s.linkedText(func() {
			inlineMessage(locales.MarketplaceBasedOn(mark(0, o.Name), o.Author), func(text string) { s.linkOf(text, o.URL) })
		}))
	}
	if e.Homepage != "" {
		small(s.linkOf(locales.MarketplaceHomepage(), e.Homepage))
	}
}

// marketArrows has the arrows move the focus between cards, the Marketplace's
// add-ons in their order: Right and Down to the next, Left and Up to the one
// before, Left and Right swapped in a language read right to left, Home and End to the first and the last. They move from a card that
// has the focus itself; Tab goes on into its buttons.
func (s *shell) marketArrows(cards []ui.Element) {
	for i, card := range cards {
		card.OnKey(func(ev ui.KeyEvent) bool {
			if ev.Mods != 0 || !card.Focused() {
				return false
			}
			// In a language read right to left, the next card is on the left.
			next, back := ui.KeyRight, ui.KeyLeft
			if lineWay() == ui.RightToLeft {
				next, back = back, next
			}
			to := i
			switch ev.Key {
			case next, ui.KeyDown:
				to = min(i+1, len(cards)-1)
			case back, ui.KeyUp:
				to = max(i-1, 0)
			case ui.KeyHome:
				to = 0
			case ui.KeyEnd:
				to = len(cards) - 1
			default:
				return false
			}
			if to != i && cards[to].Valid() {
				s.focusOn(cards[to])
			}
			return true
		})
	}
}
