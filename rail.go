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

// foldSig changes as the user folds or unfolds the rail in a narrow window,
// which no setting tells of: what lays the rail out follows it.
func (s *shell) foldSig() *ui.Signal[int] {
	if s.foldVer == nil {
		s.foldVer = ui.NewSignal(0)
	}
	return s.foldVer
}

// railWidth is the rail's width, folded or not, and 0 in the phone's
// layout, which has none.
func (s *shell) railWidth() float32 {
	if s.phone.on {
		return 0
	}
	return s.paneWidths().rail
}

// railTakes is how much of the window's width the rail takes: its own, and the
// margin it has as a pane of the Glass layout.
func (s *shell) railTakes() float32 {
	w := s.railWidth()
	if w > 0 && s.lk.glass && !s.seeThrough() {
		w += railMargin
	}
	return w
}

// paneWidths are the widths of the rail and of the side panel in the
// window as the frame began: the rail's, the layout's until the user
// dragged it, and 76 folded; the panel's, 340 until the user dragged it,
// and 300 at most in a window under 1100 wide; and what the main pane
// takes from them where it would be narrower than 560 (fitWidths).
func (s *shell) paneWidths() paneWidths {
	// What a binding that reads them follows: the settings, the look, the
	// edges dragged, the fold, the window.
	s.prefs.Get()
	s.look.Get()
	s.layout.Get()
	s.edgeSig().Get()
	s.foldSig().Get()
	ui.Current().Size().Get()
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
	return fitWidths(s.windowW, rail, base, panel, s.lk.panel, s.sidePanelShown(), s.lk.margin)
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
		s.foldSig().Set(s.foldSig().Peek() + 1)
		return
	}
	if _, err := s.svc.Preferences.Update(func(st *settings.Settings) { st.SidebarCollapsed = folded }); err != nil {
		s.tell(noticeOf(err))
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
// label, icon and path, and whether it is the page open now, which a
// binding follows.
type railEntry struct {
	key, label, path string
	svg              *ui.SVG
	current          func() bool
}

// railEntries returns the entries of the pages of keys, in their order: the
// pages of nav, and those plugins add.
func (s *shell) railEntries(keys []string) []railEntry {
	items, pages := s.plugins.SidebarItems(), s.navShown()
	entries := make([]railEntry, 0, len(keys))
	for _, key := range keys {
		if i := slices.IndexFunc(pages, func(n navItem) bool { return n.id == key }); i >= 0 {
			n := pages[i]
			entries = append(entries, railEntry{"nav-" + n.id, s.lk.words(n.label()), n.path, icon(n.icon), func() bool { return n.id == section(s.router.Path()) }})
		} else if i := slices.IndexFunc(items, func(it plugins.SidebarItem) bool { return sidePlugin+it.ID == key }); i >= 0 {
			it := items[i]
			entries = append(entries, railEntry{"plugin-" + it.ID, s.lk.words(it.Label), it.Path, s.svgOf(it.Icon), func() bool { return s.router.Path() == it.Path }})
		}
	}
	return entries
}

// rail is the sidebar: where to go, the user's mixes, and a live tile of
// what plays; the user arranged them, hid some and put the sidebar on the
// other side (windowedit.go). Right-clicking it offers to arrange it. It
// is made again as what it shows changes in kind: the entries, whether it
// is folded, and its mixes and live tile; its width, and which page is
// open, it follows.
func (s *shell) rail() {
	c := ui.Current()
	bar := c.TitleBar()
	type shape struct {
		folded       bool
		order        string
		mixes, live  bool
		tall         float32
		hasBar       bool
		start, endIn float32
	}
	ui.DynamicOn(func() shape {
		s.look.Get()
		s.prefs.Get()
		s.pluginSignal().Get()
		pages, mixes, live := s.sidebarOrder()
		var order strings.Builder
		for _, e := range s.railEntries(pages) {
			order.WriteString(e.key + "=" + e.label + ";")
		}
		start, end, _, _ := s.windowInsets()
		b := bar.Get()
		s.foldSig().Get()
		return shape{s.railFolded(), order.String(), mixes, live, max(b.Height, 48), b.Height > 0, start, end}
	}, func(sh shape) { s.railOf(sh.folded, sh.mixes, sh.live) })
}

// railOf builds the rail, folded or not, with its mixes and live tile as
// they are asked for.
func (s *shell) railOf(collapsed, showMixes, showLive bool) {
	c := ui.Current()
	k := &s.lk
	pad := float32(16)
	if collapsed {
		pad = 17
	}
	pages, _, _ := s.sidebarOrder()
	entries := s.railEntries(pages)
	// Its height check counts the pages shown only.
	navLeast := float32(len(entries))*s.leastEntry() + float32(max(len(entries)-1, 0))*4
	rail := ui.Column().Style(style.Width(s.railWidth), style.NoShrink(true), style.Gap(railGap),
		style.Background(func() style.Color { s.prefs.Get(); return s.panelFill(k.railFill()) }), style.Overflow(style.Clip), style.Padding(0, pad, railFoot),
		style.MarginBottom(func() float32 {
			if s.seeThrough() {
				return 0
			}
			return s.footRoom()
		}))
	if k.glass {
		s.railGlass(rail)
	}
	s.contextMenu(rail, s.arrangeMenu)
	landmark(rail, ui.RoleNavigation, locales.ArrangeSidebar())
	rail.Children(func() {
		least := s.brand(collapsed, func() float32 { return s.railWidth() - 2*pad }) + railGap + navLeast + railGap + railFoot
		// Where the rail is short, and only there, as the mixes grow from
		// nothing into the rest, the entries give some of their height.
		ui.Column().Style(style.Gap(4), style.MinHeight(navLeast)).Children(func() {
			for _, e := range entries {
				s.navEntry(e.key, e.label, e.svg, e.path, e.current)
			}
		})
		if !collapsed && showMixes {
			s.mixes()
			least += mixesLeast
		} else {
			ui.Spacer()
		}
		// The live tile shows where the rail has room for it whole, with
		// the entries tight and the mixes short, above the player bar,
		// which covered it in a short window when the rail ran on (#258).
		size := c.Size()
		ui.Show(func() bool { return showLive && size.Get().Height-s.railLoses()-least >= railGap+liveSize(collapsed) }, func() {
			s.liveTile(collapsed)
		})
	})
}

// railLoses is how much of the window's height the rail doesn't have: the player
// bar's, but where it is see-through, and the margins it has as a pane.
func (s *shell) railLoses() float32 {
	switch {
	case s.seeThrough():
		return 0
	case s.lk.glass:
		return s.lk.barRoom() + 2*railMargin
	}
	return s.lk.barRoom()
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
func (s *shell) brand(collapsed bool, inner func() float32) float32 {
	c := ui.Current()
	bar := c.TitleBar().Peek()
	// Right to left, the rail is at the window's right; swapped, at its
	// other side, where the window's buttons are not.
	// Read once: the rail is made again as they change (railOf's shape).
	insets := ui.Untrack(func() [2]float32 { start, end, _, _ := s.windowInsets(); return [2]float32{start, end} })
	start, end := insets[0], insets[1]
	room := func() float32 { return inner() - end }
	tall := max(bar.Height, s.lk.topTall())
	band := func(children func()) {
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
				s.logo(func() float32 { return room() - 26 - 2*12 - 32 })
			}
			s.railButton(collapsed)
		})
		return tall
	}
	beside := ui.Untrack(room)-start >= 12+32
	ui.Column().Style(style.NoShrink(true)).Children(func() {
		band(func() {
			if beside {
				ui.Spacer()
				s.railButton(collapsed)
			}
		})
		if collapsed && beside {
			return
		}
		ui.Row().Style(style.Height(s.lk.tall(40, s.lk.bodySize())), style.NoShrink(true), style.Gap(12)).Children(func() {
			if !collapsed {
				s.logo(func() float32 {
					r := room() - 26 - 12
					if !beside {
						r -= 12 + 32
					}
					return r
				})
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
func (s *shell) logo(room func() float32) {
	k := &s.lk
	// The mark keeps its pink in every theme, as the app's icon does.
	ui.Icon(brandMark).Style(style.Width(26), style.Height(26), style.NoShrink(true), style.TextColor(brandPink))
	size := func() float32 { return s.wordmarkSize(room()) }
	ui.Text("mixmusic").Style(style.FontSize(size), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display),
		style.LetterSpacing(func() float32 { return k.tracking(-0.03, size()) }), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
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
	k := &s.lk
	f := wordmarkFit{font: k.display, weight: k.displayWeight(), room: room}
	if s.wordmark.size > 0 && s.wordmark.font == f.font && s.wordmark.weight == f.weight && s.wordmark.room == f.room {
		return s.wordmark.size
	}
	l := ui.ShapeText("mixmusic", style.Of(style.Font(f.font), style.FontSize(24), style.FontWeight(style.Weight(f.weight)), style.LetterSpacing(k.tracking(-0.03, 24))), 0)
	f.width = l.Width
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
// an icon and its label on an indicator (tonalNav). current tells, as a
// binding follows it, whether the page is the one open.
func (s *shell) navEntry(key, label string, svg *ui.SVG, path string, current func() bool) {
	k := &s.lk
	if k.tonal {
		s.tonalNav(key, label, svg, path, current)
		return
	}
	row := s.buttonBase().Key(key).Style(style.Gap(12), style.Justify(style.Start), style.Cursor(style.CursorPointer)).Label(label)
	if s.railFolded() {
		row.Tooltip(label)
	}
	asPage(row, current)
	row.OnClick(func() {
		s.navigate(path)
	})
	row.Children(func() {
		box := ui.Box().Style(style.Width(42), style.Height(42), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Radius(k.radiusSm),
			style.BorderWidth(2), style.BorderColor(k.outline),
			// The row's own states: the box is inside the button.
			s.hoverWhile(func() bool { return !current() }, style.Background(k.hover)),
			style.When(current, style.Background(k.accent), style.BorderColor(k.accent)),
			style.Pressed(style.Background(k.text), style.BorderColor(k.text)))
		box.Children(func() {
			ui.Icon(svg).Style(style.FontSize(20), style.TextColor(func() style.Color {
				if current() {
					return k.accentText
				}
				return k.text
			}), style.Pressed(style.TextColor(k.bg)))
		})
		if !s.railFolded() {
			// Selawik's labels weigh 350, in a family of their own; a
			// theme's face of its own sets them at its regular weight.
			font := faceSemilight
			if k.body != face {
				font = k.body
			}
			ui.Text(label).Style(style.FontSize(17*k.scale), style.Font(font), style.SingleLine(true), style.TextColor(func() style.Color {
				if current() {
					return k.accent
				}
				return k.text
			}))
		}
	})
}

// asPage has screen readers read row, which opens a page, as the current one
// while that shows (#1598).
func asPage(row ui.Element, current func() bool) {
	ui.Effect(func() {
		kind := ui.CurrentNone
		if current() {
			kind = ui.CurrentPage
		}
		row.Current(kind)
	})
	// Phones and tablets tell what is selected, not what is current.
	row.AccessSelected(current)
}

// tonalEntry is the height of a page's entry in the rail of tonal
// controls.
func (k *look) tonalEntry() float32 { return min(56, k.row-8) }

// leastEntry is the least height of a page's entry in the rail: a tonal
// one tightens to tightEntry in a short window, and an outlined one keeps
// its box, as do those of the Glass layout, whose player bar is the tallest.
func (s *shell) leastEntry() float32 {
	if s.lk.tonal && !s.lk.glass {
		return min(s.lk.tonalEntry(), tightEntry)
	}
	return 42
}

// tonalNav is a page of the rail as tonal controls show it: its icon and
// label, the current one on an indicator in the fill of what is chosen,
// which grows from the middle on the theme's spring as it becomes current.
func (s *shell) tonalNav(key, label string, svg *ui.SVG, path string, current func() bool) {
	k := &s.lk
	folded := s.railFolded()
	h := k.tonalEntry()
	row := s.buttonBase().Key(key).Style(style.Height(h), style.MinHeight(s.leastEntry()), style.Shrink(1), style.Gap(14), style.Padding(0, 16), style.Justify(style.Start), style.Cursor(style.CursorPointer),
		style.When(func() bool { return !current() }, style.Pressed(style.Background(k.press), style.Radius(k.round(h)))), s.hoverWhile(func() bool { return !current() }, style.Background(k.hover), style.Radius(k.round(h)))).Label(label)
	if folded {
		row.Tooltip(label).Style(style.Padding(0), style.Justify(style.Center))
	}
	asPage(row, current)
	row.OnClick(func() {
		s.navigate(path)
	})
	grown := func() float32 {
		if current() {
			return 1
		}
		return 0
	}
	if k.moves() {
		grown = ui.AnimateTo(grown, k.spring(true)).Get
	}
	fill, radius := k.selected, k.round(h)
	ui.Effect(func() {
		grown()
		row.Repaint()
	})
	row.Draw(func(p *ui.Painter, r ui.Rect) {
		g := grown()
		if g <= 0.01 {
			return
		}
		w := r.W * (0.5 + 0.5*g)
		p.Fill(ui.Rect{X: r.X + (r.W-w)/2, Y: r.Y, W: w, H: r.H}, withAlpha(fill, float64(min(1, 2*g))*float64(fill.A)/255), min(radius, w/2))
	})
	ink := func() style.Color {
		if current() {
			return k.selectedText
		}
		return k.text
	}
	row.Children(func() {
		ui.Icon(svg).Style(style.FontSize(22), style.TextColor(ink))
		if !folded {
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
			s.tell(noticeOf(err))
			return
		}
		s.tell(player.Notice{Message: locales.RailMixCreated(p.Title)})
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

// liveTile shows what plays, and opens now playing. It follows the entry.
func (s *shell) liveTile(collapsed bool) {
	k := &s.lk
	ui.DynamicOn(s.curEntry.Get, func(e entryNow) {
		if e.uid == "" {
			if !collapsed {
				ui.Column().Style(style.Padding(12, 0), style.BorderColor(k.rule), style.NoShrink(true), style.BorderWidth(k.line, 0, 0, 0)).Children(func() {
					ui.Text(k.words(locales.RailNothingPlaying())).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
				})
			}
			return
		}
		cur, _ := s.st.Current()
		size := liveSize(collapsed)
		t := cur.Track
		// While a track plays with another up next, the artwork turns over to
		// it now and then.
		flips := func() bool {
			st := s.play.Get()
			next, ok := st.UpNext()
			return ok && st.Playing && next.Track.ID != t.ID && !collapsed && !s.still()
		}
		tile := s.buttonBase().Key("live").Style(style.Gap(12), style.Justify(style.Start), style.NoShrink(true), style.Cursor(style.CursorPointer)).Label(locales.RailOpenNowPlaying())
		tile.OnClick(func() {
			s.navigate("/now-playing")
		})
		tile.Children(func() {
			ui.Show(flips, func() {
				next, _ := s.play.Peek().UpNext()
				s.liveCard(t, next.Track, size)
			}, func() {
				s.cover("live-cover", t.Artwork, size, false)
			})
			if !collapsed {
				ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					ui.Text(t.Title).Style(style.FontSize(k.bodySize()), style.SingleLine(true))
					ui.Text(names(t.Artists)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
				})
			}
		})
	})
}

// The live tile's card shows the artwork for liveRest, turns over in
// liveTurn to what plays next, which shows as long, and turns back.
const (
	liveRest = 5040 * time.Millisecond
	liveTurn = 960 * time.Millisecond
)

// liveCard is the live tile's artwork, which turns over to what plays
// next, a tile of the accent, and back, from as it is made.
func (s *shell) liveCard(t, next media.Track, size float32) {
	c := ui.Current()
	k := &s.lk
	// The card turns half over at the end of each rest, and again each
	// rest and turn after.
	turns := ui.NewSignal(0)
	var cancel func()
	var tick func()
	tick = func() {
		turns.Set(turns.Peek() + 1)
		cancel = c.After(liveRest+liveTurn, tick)
	}
	cancel = c.After(liveRest, tick)
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	angle := ui.AnimateTo(func() float32 { return 180 * float32(turns.Get()) }, ui.Animation{Duration: liveTurn, Ease: ui.EaseInOut})
	turned := func() float64 {
		v := math.Mod(float64(angle.Get()), 360)
		if v > 90 && v < 270 {
			v -= 180
		}
		return v
	}
	back := func() bool {
		v := math.Mod(float64(angle.Get()), 360)
		return v > 90 && v < 270
	}
	// Neither face clips: each rounds its own corners. A clip turning in 3D
	// is drawn through a mask, which MyGo made anew for frames of each turn
	// and kept: a hundred megabytes and more while something played (#309).
	card := ui.Box().Key("live-card").Style(style.Width(size), style.Height(size), style.NoShrink(true),
		style.RotateX(func() float32 { return float32(turned()) }), style.Perspective(600))
	card.Children(func() {
		ui.Show(back, func() {
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Radius(k.radiusSm), style.Justify(style.SpaceBetween), style.Padding(6, 7), style.Background(k.tile(0))).Children(func() {
				ui.Text(k.words(locales.RailUpNext())).Style(style.FontSize(11), style.LineHeight(1), style.TextColor(k.tileText))
				ui.Text(next.Title).Style(style.FontSize(12), style.LineHeight(1.15), style.MaxLines(3), style.TextColor(k.tileText))
			})
		}, func() {
			s.liveFace(t.Artwork, size)
		})
	})
}

// liveFace is the artwork on the live card's face, as cover shows it but
// without its clip: the image rounds its own corners, and crops to fill
// the square.
func (s *shell) liveFace(art []media.Image, size float32) {
	k := &s.lk
	ui.Box().Style(style.Width(size), style.Height(size), style.Radius(k.radiusSm), style.Background(k.surface3)).Children(func() {
		ui.Image(func() ui.ImageSource {
			if b := s.art.get(s.artAt(art, size), s.artPixels(size)); b != nil {
				return b
			}
			return nil
		}).Fit(ui.Cover).Style(style.Width(size), style.Height(size), style.Radius(k.radiusSm))
	})
}

// noticeOf tells an error as a notice.
func noticeOf(err error) player.Notice {
	return player.Notice{Message: errorText(err), Error: true, Proxy: proxyError(err)}
}

// notice tells something that went well.
func notice(message string) player.Notice { return player.Notice{Message: message} }
