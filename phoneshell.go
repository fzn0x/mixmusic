package main

// The main window as a phone shows it, or any window narrower than
// phoneWidth, as an iPad's Slide Over (#889): the pages across the whole
// width, a player bar of one row under them, and tabs along the foot. The
// window's width decides, not the device: MyGo tells no phone from a
// tablet.

import (
	"slices"
	"time"

	"github.com/egoist/mygo"
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"github.com/fzn0x/mixmusic/locales"
)

// phoneWidth is the width of a window below which it takes the phone's
// layout: where Material's compact windows end, and the narrowest iPad
// windows begin.
const phoneWidth = 600

// The phone's measures: the room on each side of the pages, the height of
// its player bar's row, and the side of the artwork in it.
const (
	phoneGutter = 16
	phoneBar    = 64
	phoneArt    = 44
)

// phoneState is what the main window keeps of the phone's layout.
type phoneState struct {
	// on is set while the frame lays the window out as a phone's.
	on bool
	// tab is the tab of the bar shown, which a page reached from any tab,
	// as an album's, keeps.
	tab int
	// foot is how tall the bars at the foot were as laid out last: the
	// player bar and the tabs, which what floats over the pages, as the
	// bar of the tracks picked, keeps above.
	foot float32
	// sheet is set while the now playing sheet shows (nowsheet.go),
	// opened over the page at sheetAt, and pages is its page.
	sheet   bool
	sheetAt string
	pages   mobile.PageState
}

// morePath is the page of the More tab.
const morePath = "/more"

// phoneTab is a tab of the phone's bar.
type phoneTab struct {
	label func() string
	icon  string
	path  string
}

// phoneTabs are the tabs of the phone's bar, in their order.
var phoneTabs = []phoneTab{
	{locales.RailHome, "home", "/"},
	{locales.RailSearch, "search", "/search"},
	{locales.RailLibrary, "library", "/library"},
	{locales.PhoneTabMore, "more", morePath},
}

// tabOf is the tab of the phone's bar the page at path belongs to, or -1
// for one that any tab reaches, as an album's.
func tabOf(path string) int {
	switch section(path) {
	case "home":
		return 0
	case "search":
		return 1
	case "library":
		return 2
	case "more", "settings", "stats", "explore", "marketplace", "plugin", "remote":
		return 3
	}
	return -1
}

// usePhone lays the window out as a phone's while it is narrower than
// phoneWidth: the phone's measures in the look, and the router's pages as
// the system's stack of screens, under its navigation bar. A window that
// widens takes a tablet's two panes, then the computer's layout, as an
// iPad does from Slide Over (widthClasses). A phone's screen stays
// upright, and a tablet's turns (turnScreen). The full-screen lyrics take
// the system's bar away while they show, to fill the screen.
func (s *shell) usePhone() {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	w, h := c.Size()
	on := w < phoneWidth
	s.phone.on = on
	s.router.SystemStack = on && !s.stage.open
	s.phoneLook(on)
	s.widthClasses(w)
	s.turnScreen(w, h)
	if t := tabOf(s.router.Path()); t >= 0 {
		s.phone.tab = t
	}
}

// phoneLook gives the look the phone's measures, on, or the computer's.
func (s *shell) phoneLook(on bool) {
	if s.lk.phone != on {
		s.lk.phone = on
		s.lk.layoutOf(designOf(s.set.Layout))
	}
}

// phoneShell is the phone's layout of the main window: the page, under
// a bar with the way back where the system shows none, the player bar,
// and the tabs. The search box shows over the search's page. It holds the
// page and the search box by the keys of the computer's layout (keyBody).
func (s *shell) phoneShell() {
	var foot ui.Element
	ui.Row().Key(keyBody).Style(mygostyle.Grow(1), mygostyle.MinHeight(0), mygostyle.Align(mygostyle.Stretch)).Children(func() {
		ui.Column().Key(keyMain).Style(mygostyle.Grow(1), mygostyle.MinWidth(0)).Children(func() {
			if !s.router.InSystemStack() && s.router.CanGoBack() {
				s.phoneTopBar()
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if section(s.router.Path()) == "search" {
				ui.Row().Key(keyTop).Style(mygostyle.NoShrink(true), mygostyle.Padding(8, phoneGutter)).Children(func() { s.searchField() })
			}
			ui.Row().Key(keyPane).Style(mygostyle.Grow(1), mygostyle.MinHeight(0), mygostyle.Align(mygostyle.Stretch)).Children(func() { s.mainPane() })
			// The tabs reach under the home bar, past the foot's own height.
			foot = ui.Column().Key("phone-foot").Style(mygostyle.NoShrink(true)).Children(func() {
				s.phonePlayerBar()
				s.phoneTabBar()
			})
		})
	})
	s.phone.foot = foot.Bounds().H
	s.nowSheet()
}

// phoneTopBar is the bar over a page that the user went to from another,
// where the system shows no bar of its own: the way back, and once the
// page scrolled its head away, the head, small.
func (s *shell) phoneTopBar() {
	ui.Row().Key("phone-top").Style(mygostyle.Height(48), mygostyle.NoShrink(true), mygostyle.Padding(0, 8, 0, 8), mygostyle.Gap(4), mygostyle.Align(mygostyle.Center)).Children(func() {
		s.iconButton("back", "back", locales.TopbarBack(), false, 18).OnClick(func() {
			s.router.Back()
		})
		s.topBarHead()
	})
}

// phoneTabBar is the bar of the tabs along the window's foot: Home,
// Search, Library and More. A tab shows its page afresh, as the first of
// the history, as a phone's tabs do: there is no way back to another tab.
func (s *shell) phoneTabBar() {
	c := ui.Current()
	k := &s.lk
	buttons := make([]mobile.BarButton, len(phoneTabs))
	for i, t := range phoneTabs {
		svg := icon(t.icon)
		buttons[i] = mobile.BarButton{Label: k.words(t.label()), Icon: func(p *ui.Painter, r ui.Rect, ink mygostyle.Color) { p.Icon(svg, r, ink) }}
	}
	tab := s.phone.tab
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	bar := mobile.BottomBar(c.Key("phone-tabs"), &tab, buttons...)
	if bar.Changed() {
		s.phone.tab = tab
		s.toTab(phoneTabs[tab].path)
	}
}

// toTab shows the page at path as the first of the history: back to its
// start, which the router keeps 100 entries of, and that entry replaced.
func (s *shell) toTab(path string) {
	s.router.Go(-1 << 20)
	s.router.Replace(path)
}

// focusSearch puts the keyboard's focus in the search box: on a phone,
// whose box shows over the search's page alone, on that page.
func (s *shell) focusSearch() {
	if s.phone.on && section(s.router.Path()) != "search" {
		s.toTab("/search")
	}
	s.searchBox.Focus()
}

// phonePlayerBar is the phone's player bar: the artwork, the title and
// the artists of what plays, which open the now playing sheet, then like,
// play or pause, and next, over a line that fills as the track plays.
func (s *shell) phonePlayerBar() {
	k := &s.lk
	bar := ui.Column().Key("phone-player").Style(mygostyle.NoShrink(true), mygostyle.Overflow(mygostyle.Clip))
	if k.floating {
		shade := 0.16
		if k.dark {
			shade = 0.4
		}
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		bar.Margin(0, 8, 8).Radius(k.radiusSm).Background(col(over(nrgba(k.surface2), nrgba(k.bg)))).
			Shadow(0, 6, 20, -6, mygostyle.RGBA(0, 0, 0, float32(shade)))
	} else {
		// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .BorderWidth is an attribute now: put s.BorderWidth(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		bar.Background(k.surface).BorderWidth(1, 0, 0, 0).BorderColor(k.border)
	}
	cur, playing := s.st.Current()
	bar.Children(func() {
		ui.Row().Style(mygostyle.Height(phoneBar), mygostyle.PaddingStart(8), mygostyle.PaddingEnd(4), mygostyle.Gap(4), mygostyle.Align(mygostyle.Center)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if !playing {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(k.words(locales.PlayerPickSomething())).Style(mygostyle.FontSize(k.smallSize()), mygostyle.TextColor(k.muted), mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Padding(0, 8, 0, 8), mygostyle.SingleLine(true))
			} else {
				t := cur.Track
				// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
				open := s.buttonBase().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Gap(10), mygostyle.Justify(mygostyle.Start), mygostyle.Cursor(mygostyle.CursorPointer)).Label(locales.PlayerOpenNowPlaying())
				open.ContextMenu(func(m *ui.Menu) { s.trackMenu(m, t) })
				open.OnClick(func() {
					s.openNowSheet()
				})
				open.Children(func() {
					s.cover("phone-cover", t.Artwork, phoneArt, false)
					ui.Column().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Gap(2)).Children(func() {
						// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(t.Title).Style(mygostyle.FontSize(k.bodySize()), mygostyle.SingleLine(true), mygostyle.MinWidth(0))
						// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(s.artistsLine(t)).Style(mygostyle.FontSize(k.smallSize()), mygostyle.TextColor(k.muted), mygostyle.SingleLine(true), mygostyle.MinWidth(0))
					})
				})
				s.likeButton("phone-like", t, 20)
			}
			// A private session's mark (privatesession.go).
			s.privateMark(20)
			name, label := toggleOf(s.st)
			toggle := s.round("toggle", name, label, false, s.st.Loading || !playing && len(s.st.Queue) == 0, 44, 22)
			if pulses(s.st) {
				// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): animations keyed on an element are gone: ui.Loop(period, ease), made once (see docs/ui/migration.md#animation)
				toggle.Style(ui.LiveOpacity(0.55 + 0.45*toggle.Loop("busy", 900*time.Millisecond, ui.EaseInOut)))
			}
			toggle.OnClick(func() {
				s.p.Toggle()
			})
			s.round("next", "next", locales.PlayerNext(), false, !playing, 44, 20).OnClick(func() {
				s.p.Next()
			})
		})
		s.playedLine()
	})
}

// playedLine is the line across the foot of the phone's player bar,
// filled in the accent as far as the track played: full for a live
// stream.
func (s *shell) playedLine() {
	k := &s.lk
	done := float32(0)
	switch cur, ok := s.st.Current(); {
	case s.st.Live:
		done = 1
	case ok:
		dur := s.st.Duration
		if dur <= 0 {
			dur = ms(cur.Track.DurationMs)
		}
		if dur > 0 {
			done = min(float32(s.st.Position.Seconds()/dur.Seconds()), 1)
		}
	}
	accent := k.accent
	// TODO(mygo 1.0): .Background(k.border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Key("phone-played").Style(mygostyle.Height(2), mygostyle.Width(mygostyle.Fill), mygostyle.Background(k.border)).Draw(func(p *ui.Painter, r ui.Rect) {
		if done > 0 {
			r.W *= done
			p.Fill(r, accent, 0)
		}
	})
}

// morePages are the pages of the More tab: those of the rail the phone's
// bar has no room for, with the podcasts the library keeps and the
// computers the phone controls, then the plugins' pages.
func (s *shell) morePages() []navItem {
	var pages []navItem
	for _, n := range s.navShown() {
		switch n.id {
		case "home", "search", "library":
			continue
		case "stats":
			pages = append(pages, navItem{"podcasts", locales.LibraryPodcasts, "mic", "/library/podcasts"})
		case "settings":
			// The computers the phone controls (#900), unless the rail's
			// entries have them already (#1288).
			if !slices.ContainsFunc(pages, func(p navItem) bool { return p.id == remoteNav.id }) {
				pages = append(pages, remoteNav)
			}
		}
		pages = append(pages, n)
	}
	return pages
}

// morePage is the page of the More tab: a row for each of morePages,
// then for each page a plugin adds.
func (s *shell) morePage() {
	s.pageScroll(func() {
		s.pageHeader(locales.PhoneTabMore(), nil, nil)
		ui.Column().Style(mygostyle.Gap(4)).Children(func() {
			for _, n := range s.morePages() {
				s.moreRow("more-"+n.id, n.label(), icon(n.icon), n.path)
			}
			for _, it := range s.plugins.SidebarItems() {
				s.moreRow("more-plugin-"+it.ID, it.Label, s.svgOf(it.Icon), it.Path)
			}
		})
	})
}

// moreRow is a row of the More tab's page, which opens the page at path.
func (s *shell) moreRow(key, label string, svg *ui.SVG, path string) {
	k := &s.lk
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): .Height(k.row) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	row := s.buttonBase().Style(mygostyle.Height(k.row), mygostyle.Padding(0, 12, 0, 12), mygostyle.Gap(16), mygostyle.Justify(mygostyle.Start), mygostyle.Radius(k.radiusSm), mygostyle.Cursor(mygostyle.CursorPointer)).Label(k.words(label))
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	if row.Pressed() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(k.press)
	}
	row.OnClick(func() {
		s.navigate(path)
	})
	row.Children(func() {
		// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(svg).Style(mygostyle.FontSize(20), mygostyle.TextColor(k.text))
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(k.words(label)).Style(mygostyle.FontSize(k.bodySize()), mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.SingleLine(true))
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(lineIcon("chevronRight")).Style(mygostyle.FontSize(16), mygostyle.TextColor(k.muted), mygostyle.NoShrink(true))
	})
}

// setBarStyle sets the icons of a phone's status bar light or dark;
// tests see what it sets.
var setBarStyle = func(style mygo.BarStyle) { mygo.SystemBars.SetStyle(style) }

// barStyleOf is the style of a phone's status bar over a theme of dark
// ground or not: light icons over a dark ground.
func barStyleOf(dark bool) mygo.BarStyle {
	if dark {
		return mygo.BarStyleLight
	}
	return mygo.BarStyleDark
}
