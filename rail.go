package main

import (
	"math"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/brand"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/plugins"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// navItem is a page of the rail.
type navItem struct {
	id    string
	label func() string
	icon  string
	path  string
}

var nav = []navItem{
	{"home", locales.RailHome, "home", "/"},
	{"search", locales.RailSearch, "search", "/search"},
	{"explore", locales.ExploreTitle, "compass", "/explore"},
	{"library", locales.RailLibrary, "library", "/library"},
	{"stats", locales.RailStats, "stats", "/stats"},
	{"marketplace", locales.RailMarketplace, "store", "/marketplace"},
	{"settings", locales.RailSettings, "settings", "/settings"},
}

// section is the rail's item of path: its first part, with a mood's page
// in explore's.
func section(path string) string {
	first, _, _ := strings.Cut(strings.TrimPrefix(path, "/"), "/")
	switch first {
	case "":
		return "home"
	case "mood":
		return "explore"
	}
	return first
}

// narrowWidth is the widest window whose rail folds to its icons.
const narrowWidth = 1180

// railFolded tells whether the rail shows its icons only: as the user
// chose, or in a narrow window, unless the user unfolded it there.
func (s *shell) railFolded() bool {
	if s.narrowFold != nil {
		return *s.narrowFold
	}
	return s.set.SidebarCollapsed || s.narrow
}

// railWidth is the rail's width, folded or not, and 0 in the phone's
// layout, which has none.
func (s *shell) railWidth() float32 {
	if s.phone.on {
		return 0
	}
	return s.paneWidths().rail
}

// paneWidths are the widths of the rail and of the side panel in the
// window as the frame began: the rail's, the layout's until the user
// dragged it, and 76 folded; the panel's, 340 until the user dragged it,
// and 300 at most in a window under 1100 wide; and what the main pane
// takes from them where it would be narrower than 560 (fitWidths).
func (s *shell) paneWidths() paneWidths {
	rail, base := s.lk.rail, s.lk.rail
	if s.railFolded() {
		rail, base = foldedRail, foldedRail
	} else if w := s.set.SidebarWidth; w > 0 {
		rail = float32(w)
	}
	panel := s.lk.panel
	if w := s.set.PanelWidth; w > 0 {
		panel = float32(w)
	}
	margin := float32(0)
	if s.lk.floating {
		margin = floatMargin
	}
	return fitWidths(s.windowW, rail, base, panel, s.lk.panel, s.sidePanelShown(), margin)
}

// hasSidebar tells whether the window has the rail, the sidebar, folded or
// not: all but a phone's (phoneWindow), whose tabs along the foot take its
// place (#1106). The rows and texts of the sidebar show where it does.
func (s *shell) hasSidebar() bool { return !s.phoneWindow() }

// toggleRail folds or unfolds the rail: in the settings, or in a narrow
// window until it widens.
func (s *shell) toggleRail() {
	folded := !s.railFolded()
	if s.narrow {
		s.narrowFold = &folded
		return
	}
	if _, err := s.svc.Preferences.Update(func(st *settings.Settings) { st.SidebarCollapsed = folded }); err != nil {
		s.notes = append(s.notes, noticeOf(err))
	}
}

// The rail's parts are railGap apart, over its foot's padding of railFoot,
// and the mixes take mixesLeast at least: their title and a mix and a
// half. In a short window the entries of tonal controls tighten as far as
// tightEntry, the least height Apple's guidelines give what is clicked,
// to keep the live tile's room.
const (
	railGap    = 24
	railFoot   = 16
	mixesLeast = 88
	tightEntry = 44
)

// railEntry is a page of the rail as it shows: the key of its entry, its
// label, icon and path, and whether it is the page open now.
type railEntry struct {
	key, label, path string
	svg              *ui.SVG
	current          bool
}

// railEntries returns the entries of the pages of keys, in their order: the
// pages of nav, and those plugins add.
func (s *shell) railEntries(keys []string, path string) []railEntry {
	current := section(path)
	items, pages := s.plugins.SidebarItems(), s.navShown()
	entries := make([]railEntry, 0, len(keys))
	for _, key := range keys {
		if i := slices.IndexFunc(pages, func(n navItem) bool { return n.id == key }); i >= 0 {
			n := pages[i]
			entries = append(entries, railEntry{"nav-" + n.id, s.lk.words(n.label()), n.path, icon(n.icon), n.id == current})
		} else if i := slices.IndexFunc(items, func(it plugins.SidebarItem) bool { return sidePlugin+it.ID == key }); i >= 0 {
			it := items[i]
			entries = append(entries, railEntry{"plugin-" + it.ID, s.lk.words(it.Label), it.Path, s.svgOf(it.Icon), path == it.Path})
		}
	}
	return entries
}

// rail is the sidebar: where to go, the user's mixes, and a live tile of
// what plays; the user arranged them, hid some and put the sidebar on the
// other side (windowedit.go). Right-clicking it offers to arrange it.
func (s *shell) rail() {
	c := ui.Current()
	k := &s.lk
	collapsed := s.railFolded()
	path := s.router.Path()
	pad := float32(16)
	if collapsed {
		pad = 17
	}
	pages, showMixes, showLive := s.sidebarOrder()
	entries := s.railEntries(pages, path)
	// Its height check counts the pages shown only.
	navLeast := float32(len(entries))*s.leastEntry() + float32(max(len(entries)-1, 0))*4
	// TODO(mygo 1.0): .Width(s.railWidth()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(s.panelFill(k.bg)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	rail := ui.Column().Style(style.Width(s.railWidth()), style.NoShrink(true), style.Gap(railGap), style.Background(s.panelFill(k.bg)), style.Overflow(style.Clip)).Padding(0, pad, railFoot)
	rail.ContextMenu(s.arrangeMenu)
	rail.Children(func() {
		least := s.brand(collapsed, s.railWidth()-2*pad) + railGap + navLeast + railGap + railFoot
		// Where the rail is short, and only there, as the mixes grow from
		// nothing into the rest, the entries give some of their height.
		// TODO(mygo 1.0): .MinHeight(navLeast) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Gap(4), style.MinHeight(navLeast)).Children(func() {
			for _, e := range entries {
				s.navEntry(e.key, e.label, e.svg, e.path, e.current)
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !collapsed && showMixes {
			s.mixes(path)
			least += mixesLeast
		} else {
			ui.Spacer()
		}
		// The live tile shows where the rail has room for it whole, with
		// the entries tight and the mixes short, above the player bar,
		// which covered it in a short window when the rail ran on (#258).
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		_, h := c.Size()
		if showLive && h-k.barRoom()-least >= railGap+liveSize(collapsed) {
			s.liveTile(collapsed)
		}
	})
}

// brandMark is MixMusic's mark, the pink rings with a play button of its
// icon, and brandPink their colour.
var (
	brandMark = mustSVG(brand.Mark)
	brandPink = style.RGB(0xe6, 0x00, 0x7e)
)

// mustSVG parses an SVG MixMusic ships.
func mustSVG(data []byte) *ui.SVG {
	svg, err := ui.ParseSVG(data)
	if err != nil {
		panic(err)
	}
	return svg
}

// brand is MixMusic's mark and name, where the window drags under a
// hidden title bar, and the button that collapses the rail, in inner DIPs,
// the rail's width inside its padding. On macOS the window's buttons take
// the left of that row, where the name doesn't fit beside them, nor the
// button in the folded rail (#247): the row keeps them, and the button
// where it fits, and the mark and name go under it. It tells its height.
func (s *shell) brand(collapsed bool, inner float32) float32 {
	c := ui.Current()
	// TODO(mygo 1.0): c.TitleBar() returns a ui.Reader[ui.TitleBar] in 1.0: read it with Get in a binding to follow it
	bar := c.TitleBar()
	// Right to left, the rail is at the window's right; swapped, at its
	// other side, where the window's buttons are not.
	start, end, _, _ := s.windowInsets()
	inner -= end
	tall := max(bar.Height, 48)
	band := func(children func()) {
		// TODO(mygo 1.0): .Height(tall) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .PaddingStart(start) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PaddingStart(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .PaddingEnd(end) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PaddingEnd(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		row := ui.Row().Style(style.Height(tall), style.NoShrink(true), style.PaddingStart(start), style.PaddingEnd(end), style.Gap(12))
		if bar.Height > 0 {
			row.DragWindow()
		}
		row.Children(children)
	}
	if start == 0 {
		band(func() {
			if !collapsed {
				// The mark, the two gaps and the button leave the name the
				// rest.
				s.logo(inner - 26 - 2*12 - 32)
			}
			s.railButton(collapsed)
		})
		return tall
	}
	beside := inner-start >= 12+32
	ui.Column().Style(style.NoShrink(true)).Children(func() {
		band(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if beside {
				ui.Spacer()
				s.railButton(collapsed)
			}
		})
		if collapsed && beside {
			return
		}
		ui.Row().Style(style.Height(40), style.NoShrink(true), style.Gap(12)).Children(func() {
			if !collapsed {
				room := inner - 26 - 12
				if !beside {
					room -= 12 + 32
				}
				s.logo(room)
			}
			if !beside {
				s.railButton(collapsed)
			}
		})
	})
	if collapsed && beside {
		return tall
	}
	return tall + 40
}

// logo is MixMusic's mark, and its name in what is left of room DIPs.
func (s *shell) logo(room float32) {
	k := &s.lk
	// The mark keeps its pink in every theme, as the app's icon does.
	ui.Icon(brandMark).Style(style.Width(26), style.Height(26), style.NoShrink(true), style.TextColor(brandPink))
	size := s.wordmarkSize(room)
	// TODO(mygo 1.0): .FontSize(size) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .FontWeight(k.displayWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .LetterSpacing(k.tracking(-0.03, size)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.LetterSpacing(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text("mixmusic").Style(style.FontSize(size), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.LetterSpacing(k.tracking(-0.03, size)), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
}

// railButton folds or unfolds the rail.
func (s *shell) railButton(collapsed bool) {
	label := locales.RailCollapse()
	if collapsed {
		label = locales.RailExpand()
	}
	s.iconButton("collapse", "sidebar", label, false, 18).OnClick(func() {
		s.toggleRail()
	})
}

// wordmarkFit is the size of MixMusic's name in the rail, the face, weight
// and room it was measured for, and its width at 24.
type wordmarkFit struct {
	font   string
	weight int
	room   float32
	size   float32
	width  float32
}

// wordmarkSize is the size of MixMusic's name in room DIPs: 24, or less
// when the theme's face is too wide for it there, as Sakura's Georgia is,
// so that the name never shows cut. It measures the name once for each
// face, weight and room, not every frame.
func (s *shell) wordmarkSize(room float32) float32 {
	c := ui.Current()
	k := &s.lk
	f := wordmarkFit{font: k.display, weight: k.displayWeight(), room: room}
	if s.wordmark.size > 0 && s.wordmark.font == f.font && s.wordmark.weight == f.weight && s.wordmark.room == f.room {
		return s.wordmark.size
	}
	// TODO(mygo 1.0): c.MeasureText is gone: lay the text out with ui.ShapeText, or its spans with ui.ShapeRichText, and read its Width and Height
	f.width, _ = c.MeasureText(0, ui.Span{Text: "mixmusic", Style: style.Of(style.Font(f.font), style.FontSize(24), style.FontWeight(style.Weight(f.weight)), style.LetterSpacing(k.tracking(-0.03, 24)))})
	f.size = fitSize(24, f.width, room)
	s.wordmark = f
	return f.size
}

// fitSize is the size of a text that measures w at size, to fit in room:
// size when it fits, else smaller by halves of a DIP, but never below
// two thirds of size, where a name stops reading as a name.
func fitSize(size, w, room float32) float32 {
	if w <= room || w <= 0 {
		return size
	}
	fit := float32(math.Floor(float64(size*room/w)*2)) / 2
	return max(fit, float32(math.Round(float64(size)*2/3)))
}

// navEntry is an outlined box of an icon with its lowercase label; the
// current page floods its box with the accent. Tonal controls show it as
// an icon and its label on an indicator (tonalNav).
func (s *shell) navEntry(key, label string, svg *ui.SVG, path string, current bool) {
	k := &s.lk
	if k.tonal {
		s.tonalNav(key, label, svg, path, current)
		return
	}
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	row := s.buttonBase().Style(style.Gap(12), style.Justify(style.Start), style.Cursor(style.CursorPointer)).Label(label)
	if s.railFolded() {
		row.Tooltip(label)
	}
	row.OnClick(func() {
		s.navigate(path)
	})
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	hovered, pressed := row.Hovered(), row.Pressed()
	row.Children(func() {
		// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		box := ui.Box().Style(style.Width(42), style.Height(42), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Radius(k.radiusSm))
		ink := k.text
		switch {
		case current:
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			box.Background(k.accent).Border(2, k.accent)
			ink = k.accentText
		case pressed:
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			box.Background(k.text).Border(2, k.text)
			ink = k.bg
		case hovered:
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			box.Background(k.hover).Border(2, k.outline)
		default:
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			box.Border(2, k.outline)
		}
		box.Children(func() {
			// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(svg).Style(style.FontSize(20), style.TextColor(ink))
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !s.railFolded() {
			ink := k.text
			if current {
				ink = k.accent
			}
			// Selawik's labels weigh 350, in a family of their own; a
			// theme's face of its own sets them at its regular weight.
			font := faceSemilight
			if k.body != face {
				font = k.body
			}
			// TODO(mygo 1.0): .FontSize(17 * k.scale) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(label).Style(style.FontSize(17*k.scale), style.Font(font), style.TextColor(ink), style.SingleLine(true))
		}
	})
}

// tonalEntry is the height of a page's entry in the rail of tonal
// controls.
func (k *look) tonalEntry() float32 { return min(56, k.row-8) }

// leastEntry is the least height of a page's entry in the rail: a tonal
// one tightens to tightEntry in a short window, and an outlined one keeps
// its box.
func (s *shell) leastEntry() float32 {
	if s.lk.tonal {
		return min(s.lk.tonalEntry(), tightEntry)
	}
	return 42
}

// tonalNav is a page of the rail as tonal controls show it: its icon and
// label, the current one on an indicator in the fill of what is chosen,
// which grows from the middle on the theme's spring as it becomes current.
func (s *shell) tonalNav(key, label string, svg *ui.SVG, path string, current bool) {
	k := &s.lk
	folded := s.railFolded()
	h := k.tonalEntry()
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): .Height(h) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .MinHeight(s.leastEntry()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	row := s.buttonBase().Style(style.Height(h), style.MinHeight(s.leastEntry()), style.Shrink(1), style.Gap(14), style.Padding(0, 16), style.Justify(style.Start), style.Cursor(style.CursorPointer)).Label(label)
	if folded {
		// TODO(mygo 1.0): .Justify is an attribute now: put s.Justify(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		row.Tooltip(label).Padding(0).Justify(style.Center)
	}
	row.OnClick(func() {
		s.navigate(path)
	})
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case row.Pressed() && !current:
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(k.press).Radius(k.round(h))
	case row.Hovered() && !current:
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(k.hover).Radius(k.round(h))
	}
	grown := float32(0)
	if current {
		grown = 1
	}
	if k.moves() {
		// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
		grown = row.AnimateTo("indicator", grown, k.spring(true))
	}
	if grown > 0.01 {
		fill, radius := k.selected, k.round(h)
		row.Draw(func(p *ui.Painter, r ui.Rect) {
			w := r.W * (0.5 + 0.5*grown)
			p.Fill(ui.Rect{X: r.X + (r.W-w)/2, Y: r.Y, W: w, H: r.H}, withAlpha(fill, float64(min(1, 2*grown))), min(radius, w/2))
		})
	}
	ink := k.text
	if current {
		ink = k.selectedText
	}
	row.Children(func() {
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(svg).Style(style.FontSize(22), style.TextColor(ink))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !folded {
			// TODO(mygo 1.0): .FontSize(k.size(0.875)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			t := ui.Text(label).Style(style.FontSize(k.size(0.875)), style.TextColor(ink), style.SingleLine(true))
			k.labelWeight(t)
		}
	})
}

// newMix asks for the name of a mix, makes it and opens it.
func (s *shell) newMix() {
	s.promptName(locales.RailNewMix(), locales.RailName(), "", locales.RailCreate(), func(name string) {
		p, err := s.svc.Collection.CreatePlaylist(name, "", nil)
		if err != nil {
			s.notes = append(s.notes, noticeOf(err))
			return
		}
		s.notes = append(s.notes, player.Notice{Message: locales.RailMixCreated(p.Title)})
		s.navigate(playlistPath(p.ID))
	})
}

// liveSize is the size of the live tile's artwork, and its height: the
// line it shows while nothing plays is shorter.
func liveSize(collapsed bool) float32 {
	if collapsed {
		return 42
	}
	return 76
}

// liveTile shows what plays, and opens now playing.
func (s *shell) liveTile(collapsed bool) {
	c := ui.Current()
	k := &s.lk
	cur, ok := s.st.Current()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !ok {
		if !collapsed {
			// TODO(mygo 1.0): .BorderColor(k.rule) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Padding(12, 0), style.BorderColor(k.rule), style.NoShrink(true), style.BorderWidth(1, 0, 0, 0)).Children(func() {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(k.words(locales.RailNothingPlaying())).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			})
		}
		return
	}
	size := liveSize(collapsed)
	t := cur.Track
	// While a track plays with another up next, the artwork turns over to
	// it now and then.
	next, flips := s.st.UpNext()
	flips = flips && s.st.Playing && next.Track.ID != t.ID && !collapsed && !s.still()
	switch {
	case !flips:
		s.liveSince = time.Time{}
	case s.liveSince.IsZero():
		s.liveSince = c.Now()
	}
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	tile := s.buttonBase().Style(style.Gap(12), style.Justify(style.Start), style.NoShrink(true), style.Cursor(style.CursorPointer)).Label(locales.RailOpenNowPlaying())
	tile.OnClick(func() {
		s.navigate("/now-playing")
	})
	tile.Children(func() {
		if !flips {
			s.cover("live-cover", t.Artwork, size, false)
		} else {
			s.liveCard(t, next.Track, size)
		}
		if !collapsed {
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(t.Title).Style(style.FontSize(k.bodySize()), style.SingleLine(true))
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(names(t.Artists)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
			})
		}
	})
}

// The live tile's card shows the artwork for liveRest, turns over in
// liveTurn to what plays next, which shows as long, and turns back.
const (
	liveRest = 5040 * time.Millisecond
	liveTurn = 960 * time.Millisecond
)

// liveCard is the live tile's artwork, which turns over to what plays
// next, a tile of the accent, and back, since liveSince.
func (s *shell) liveCard(t, next media.Track, size float32) {
	c := ui.Current(
	// The card turns half over at the end of each rest, and the next turn
	// wakes the window.
	)
	k := &s.lk

	half := liveRest + liveTurn
	at := c.Now().Sub(s.liveSince)
	turns := int(at / half)
	if at%half >= liveRest {
		turns++
	} else {
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(liveRest - at%half)
	}
	// Neither face clips: each rounds its own corners. A clip turning in 3D
	// is drawn through a mask, which MyGo made anew for frames of each turn
	// and kept: a hundred megabytes and more while something played (#309).
	card := ui.Box().Key("live-card").Style(style.Width(size), style.Height(size), style.NoShrink(true))
	// A new run of turns starts from the artwork.
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.NewAnimated) or animate the element's style with ui.Animate(…) (see docs/ui/migration.md#animation)
	angle := card.AnimateWith(s.liveSince, 180*float32(turns), liveTurn, ui.EaseInOut)
	turned := math.Mod(float64(angle), 360)
	back := turned > 90 && turned < 270
	if back {
		turned -= 180
	}
	// TODO(mygo 1.0): 3D transforms are attributes in 1.0 (s.Perspective)
	// TODO(mygo 1.0): 3D transforms are attributes in 1.0 (s.RotateX), with s.Perspective
	card.RotateX(float32(turned)).Perspective(600)
	card.Children(func() {
		if !back {
			s.liveFace(t.Artwork, size)
			return
		}
		// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(k.tile(0)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Radius(k.radiusSm), style.Justify(style.SpaceBetween), style.Padding(6, 7), style.Background(k.tile(0))).Children(func() {
			// TODO(mygo 1.0): .TextColor(k.tileText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(k.words(locales.RailUpNext())).Style(style.FontSize(11), style.LineHeight(1), style.TextColor(k.tileText))
			// TODO(mygo 1.0): .TextColor(k.tileText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(next.Title).Style(style.FontSize(12), style.LineHeight(1.15), style.MaxLines(3), style.TextColor(k.tileText))
		})
	})
}

// liveFace is the artwork on the live card's face, as cover shows it but
// without its clip: the image rounds its own corners, and crops to fill
// the square.
func (s *shell) liveFace(art []media.Image, size float32) {
	k := &s.lk
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if b := s.art.get(s.artAt(art, size), s.artPixels(size)); b != nil {
		// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Image(b).Fit(ui.Cover).Style(style.Width(size), style.Height(size), style.Radius(k.radiusSm))
		return
	}
	// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(k.surface3) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(style.Width(size), style.Height(size), style.Radius(k.radiusSm), style.Background(k.surface3))
}

// noticeOf tells an error as a notice.
func noticeOf(err error) player.Notice {
	return player.Notice{Message: errorText(err), Error: true, Proxy: proxyError(err)}
}

// notice tells something that went well.
func notice(message string) player.Notice { return player.Notice{Message: message} }
