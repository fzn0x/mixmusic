package main

import (
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// manyOptions is how many options a select shows by the ones in view alone, as
// MyGo's Select does.
const manyOptions = 50

// phoneSelect is MyGo's Select, look and all, made of its parts on a phone or a
// tablet: MyGo keeps the box its own scrolls in to itself, and the options past
// the screen's edge are nothing a screen reader gets to, unless they scroll
// along with it (readsOptions).
func (s *shell) phoneSelect(chosen *ui.Signal[string], options []string) ui.Element {
	// MyGo's corners are made for a theme's Radius of 6.
	round := func(r float32) style.Attr { return style.Radius(max(r+s.lk.theme.Radius-6, 0)) }
	sel := ui.SelectBase(chosen)
	// Shrink, unlike NoShrink, lets a row that has less room shrink it still.
	el := sel.Trigger.Value(chosen).Style(style.Direction(style.Horizontal), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(6),
		style.Shrink(0), style.MinWidth(140), style.Padding(6, 14), round(6), style.Background(style.Palette.Surface), style.BorderWidth(1),
		style.BorderColor(style.Palette.Border), style.Pressed(style.Background(style.Palette.SurfacePressed)))
	el.Children(func() {
		ui.Text(chosen).Style(style.SingleLine(true))
		ui.Box().Style(style.Width(10), style.Height(10), style.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
			var arrow ui.Path
			arrow.MoveTo(r.X+r.W*0.1, r.Y+r.H*0.3).LineTo(r.X+r.W*0.5, r.Y+r.H*0.7).LineTo(r.X+r.W*0.9, r.Y+r.H*0.3)
			p.StrokePath(&arrow, 1.5, style.Palette.TextMuted)
		})
	})
	option := func(o string, item ui.Element) {
		item.Label(o).Style(style.Direction(style.Horizontal), style.Align(style.Center), style.Gap(8), style.Padding(4, 8), style.MinHeight(24), round(5),
			style.Focused(style.Background(style.Palette.MenuHighlight), style.TextColor(style.Palette.MenuHighlightText)))
		// The option tells its words itself: a screen reader would read them twice.
		item.Children(func() {
			ui.Text(func() string {
				if chosen.Get() == o {
					return "✓"
				}
				return ""
			}).Style(style.Width(12), style.NoShrink(true)).AccessHidden(true)
			ui.Text(o).AccessHidden(true)
		})
	}
	options = slices.Clone(options)
	sel.Popup(func(panel ui.Element) {
		panel.Style(style.Padding(4), round(8), style.Background(style.Palette.Background), style.BorderWidth(1),
			style.BorderColor(style.Palette.Border), style.Shadow(style.BoxShadow{Y: 6, Blur: 20, Color: style.RGBA(0, 0, 0, 0.16)}))
		if len(options) > manyOptions {
			s.readsOptions(namedOver(sel.Items(options, option).Element, chosen.Get))
			return
		}
		s.readsOptions(namedOver(panel.Style(style.Overflow(style.Scroll)), chosen.Get))
		for _, o := range options {
			option(o, sel.Item(o))
		}
	})
	return el
}
