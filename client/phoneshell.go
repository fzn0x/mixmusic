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
	// as an album's, keeps (tabSig).
	tab *ui.Signal[int]
	// foot is how tall the bars at the foot were as laid out last: the
	// player bar and the tabs, which what floats over the pages, as the
	// bar of the tracks picked, keeps above. footN follows it (footSig).
	foot  float32
	footN *ui.Signal[float32]
	// sheet is set while the now playing sheet shows (nowsheet.go),
	// opened over the page at sheetAt, and pages is its page.
	sheet   *ui.Signal[bool]
	sheetAt string
	// sheetRoom is how tall the sheet's first page was laid out last.
	sheetRoom float32
	pages     *ui.Signal[int]
}

// tabSig is the tab of the phone's bar shown.
func (p *phoneState) tabSig() *ui.Signal[int] {
	if p.tab == nil {
		p.tab = ui.NewSignal(0)
	}
	return p.tab
}

// footSig follows how tall the bars at the foot are: what a binding reads
// to keep above them.
func (p *phoneState) footSig() *ui.Signal[float32] {
	if p.footN == nil {
		p.footN = ui.NewSignal(p.foot)
	}
	return p.footN
}

// sheetSig is whether the now playing sheet shows.
func (p *phoneState) sheetSig() *ui.Signal[bool] {
	if p.sheet == nil {
		p.sheet = ui.NewSignal(false)
	}
	return p.sheet
}

// pageSig is the now playing sheet's page.
func (p *phoneState) pageSig() *ui.Signal[int] {
	if p.pages == nil {
		p.pages = ui.NewSignal(sheetPlaying)
	}
	return p.pages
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
// for one that any tab reaches, as an album's, or Explore's, which More and
// Search open.
func tabOf(path string) int {
	switch section(path) {
	case "home":
		return 0
	case "search":
		return 1
	case "library":
		return 2
	case "more", "settings", "stats", "marketplace", "plugin", "remote":
		return 3
	}
	return -1
}

// isTabPage is whether path is the page a tab of the phone's bar shows.
func isTabPage(path string) bool {
	return slices.ContainsFunc(phoneTabs, func(t phoneTab) bool { return t.path == path })
}

// usePhone lays the window out as a phone's while it is narrower than
// phoneWidth: the phone's measures in the look, and the router's pages as
// the system's stack of screens, under its navigation bar. A window that
// widens takes a tablet's two panes, then the computer's layout, as an
// iPad does from Slide Over (widthClasses). A phone's screen stays
// upright, and a tablet's turns (turnScreen). The full-screen lyrics take
// the system's bar away while they show, to fill the screen.
func (s *shell) usePhone(w, h float32) {
	on := w < phoneWidth
	s.phone.on = on
	s.router.SystemStack = on && !s.stageOpen().Peek()
	s.phoneLook(on)
	s.widthClasses(w)
	s.turnScreen(w, h)
	if t := tabOf(s.router.Path()); t >= 0 {
		s.phone.tabSig().Set(t)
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
			// Read again as the full-screen lyrics close: a window made again
			// while they showed has no system's bar until then.
			ui.Show(func() bool { return !s.stageOpen().Get() && !systemBarNames(s) && s.router.CanGoBack() }, func() { s.inked(s.phoneTopBar) })
			ui.Show(func() bool { return section(s.router.Path()) == "search" }, func() {
				ui.Row().Key(keyTop).Style(mygostyle.NoShrink(true), mygostyle.Padding(8, phoneGutter)).Children(func() { s.inked(func() { s.searchField() }) })
			})
			ui.Row().Key(keyPane).Style(mygostyle.Grow(1), mygostyle.MinHeight(0), mygostyle.Align(mygostyle.Stretch)).Children(func() { s.mainPane() })
			// The tabs reach under the home bar, past the foot's own height.
			foot = ui.Column().Key("phone-foot").Style(mygostyle.NoShrink(true)).Children(func() {
				s.inked(func() {
					s.phonePlayerBar()
					s.phoneTabBar()
				})
			})
		})
	})
	ui.Watch(foot.Size().Get, func(sz ui.Size, _ ui.Size) {
		s.phone.foot = sz.Height
		s.phone.footSig().Set(sz.Height)
	})
	s.inked(s.nowSheet)
}

// phoneTopBar is the bar over a page that the user went to from another,
// where the system shows no bar of its own: the way back, and once the
// page scrolled its head away, the head, small.
func (s *shell) phoneTopBar() {
	ui.Row().Key("phone-top").Style(mygostyle.Height(s.lk.tall(48, s.lk.bodySize())), mygostyle.NoShrink(true), mygostyle.Padding(0, 8, 0, 8), mygostyle.Gap(4), mygostyle.Align(mygostyle.Center)).Children(func() {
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
	tab := s.phone.tabSig()
	// The tab follows the page; one no tab holds leaves it.
	ui.Watch(func() int { return tabOf(s.router.Path()) }, func(t, _ int) {
		if t >= 0 {
			tab.Set(t)
		}
	})
	s.footTabs(tab).Key("phone-tabs")
	// A tab chosen shows its page; one the page being at it chose already
	// (usePhone) shows nothing again.
	at := tab.Peek()
	ui.Watch(tab.Get, func(i, _ int) {
		// The first run follows no choice: a tablet turned narrow, or a
		// phone whose bar is made again, stays at its page, which no tab may
		// hold.
		was := at
		at = i
		if i != was && i >= 0 && i < len(phoneTabs) && tabOf(s.router.Path()) != i {
			s.toTab(phoneTabs[i].path)
		}
	})
}

// footTabs is that bar, with chosen its tab. It looks as MyGo's own,
// mobile.BottomBar, and differs in what a phone's screen reader gets. Up to
// its beta.17 MyGo never told Android which tab of its own bar is chosen (egoist/mygo#4616),
// and both systems stop at the bar as at a thing without a name. So the tabs
// are buttons there, which do say that they are selected.
func (s *shell) footTabs(chosen *ui.Signal[int]) ui.Element {
	cupertino := mobile.Current() == mobile.Cupertino
	height, size := float32(80), float32(12)
	if cupertino {
		height, size = 49, 10
	}
	safe := ui.Current().SafeArea()
	bar := ui.Row().BaseStyle(mygostyle.Direction(mygostyle.Horizontal), mygostyle.Width(mygostyle.Fill), mygostyle.Background(mygostyle.Palette.Surface), mygostyle.NoShrink(true))
	if !onPhone {
		s.oneStop(bar.Role(ui.RoleTabList), ui.Horizontal)
	}
	// The keyboard covers it: more at the bottom than the system's own bars.
	bar.Hidden(func() bool { return safe.Get().Bottom > 120 })
	return bar.Children(func() {
		// Its ground goes on under the home bar, down to the window's edge.
		ui.Box().Style(mygostyle.Dynamic(func() mygostyle.Attr {
			return mygostyle.Of(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Top(mygostyle.Percent(100)),
				mygostyle.Height(safe.Get().Bottom), mygostyle.Background(mygostyle.Palette.Surface))
		}))
		for i, t := range phoneTabs {
			label, svg := s.lk.words(t.label()), icon(t.icon)
			on := func() bool { return chosen.Get() == i }
			ink := func() mygostyle.Color {
				if on() {
					return mygostyle.Palette.Accent
				}
				return mygostyle.Palette.TextMuted
			}
			item := ui.Column().Style(mygostyle.Grow(1), mygostyle.Height(height), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Gap(2)).
				Label(label).OnClick(func() { chosen.Set(i) })
			// A keyboard's Tab reaches it, as MyGo's own. The ring goes inside: the
			// window's edges would cut it.
			s.pointerKeys(item.Focusable().FocusRingOffset(-2))
			if onPhone {
				item.Role(ui.RoleButton).AccessSelected(on)
			} else {
				item.Role(ui.RoleTab).Checked(on)
			}
			if i == 0 {
				// The bar itself is nothing to a phone's screen reader.
				s.noteReader(item)
			}
			item.Children(func() {
				pic := ui.Box().Style(mygostyle.Dynamic(func() mygostyle.Attr {
					if !cupertino && on() {
						return mygostyle.Of(mygostyle.Width(56), mygostyle.Height(32), mygostyle.Radius(16), mygostyle.Background(mygostyle.Palette.Accent.Alpha(0.18)))
					}
					return mygostyle.Of(mygostyle.Width(28), mygostyle.Height(24))
				}))
				pic.Draw(func(p *ui.Painter, r ui.Rect) {
					p.Icon(svg, ui.Rect{X: r.X + (r.W-24)/2, Y: r.Y + (r.H-24)/2, W: 24, H: 24}, ui.Untrack(ink))
				})
				ui.Effect(func() {
					on()
					pic.Repaint()
				})
				ui.Text(label).Style(mygostyle.Dynamic(func() mygostyle.Attr {
					return mygostyle.Of(mygostyle.FontSize(size), mygostyle.TextColor(ink()), mygostyle.NoWrap(true))
				}))
			})
		}
	})
}

// toTab shows the page at path as the first of the history, and the only
// one. Going back to Home, where the history starts, would slide away the
// page left, as Back does.
func (s *shell) toTab(path string) { s.router.Reset(path) }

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
	s.heads.bar = bar
	ui.AfterFrame(headsLaidOut)
	if k.floating {
		shade := 0.16
		if k.dark {
			shade = 0.4
		}
		bar.Style(mygostyle.Margin(0, 8, 8), mygostyle.Radius(k.radiusSm), mygostyle.Background(col(over(nrgba(k.surface2), nrgba(k.bg)))),
			mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 6, Blur: 20, Spread: -6, Color: mygostyle.RGBA(0, 0, 0, float32(shade))}))
		k.outlined(bar)
	} else {
		bar.Style(mygostyle.Background(k.surface), mygostyle.BorderWidth(k.line, 0, 0, 0), mygostyle.BorderColor(k.border))
	}
	playing := ui.NewMemo(func() bool { _, ok := s.play.Get().Current(); return ok })
	busy := s.busyOpacity()
	bar.Children(func() {
		ui.Row().Style(mygostyle.MinHeight(k.tall(phoneBar, k.bodySize(), k.smallSize())), mygostyle.PaddingStart(8), mygostyle.PaddingEnd(4), mygostyle.Gap(4), mygostyle.Align(mygostyle.Center)).Children(func() {
			ui.Show(playing.Get, func() {
				// The song that plays: made again as it changes.
				ui.DynamicOn(s.curEntry.Get, func(entryNow) {
					cur, ok := s.st.Current()
					if !ok {
						return
					}
					t := cur.Track
					s.barHeading(t)
					open := s.buttonBase().Key("phone-now").Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Gap(10), mygostyle.Justify(mygostyle.Start), mygostyle.Cursor(mygostyle.CursorPointer)).
						Label(func() string { return s.nowPlayingWords(t) }).Description(locales.PlayerOpenNowPlaying())
					s.contextMenu(open, func(m *ui.Menu) { s.trackMenu(m, t) })
					open.OnClick(func() {
						s.openNowSheet()
					})
					open.Children(func() {
						s.cover("phone-cover", t.Artwork, phoneArt, false)
						ui.Column().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Gap(2)).Children(func() {
							ui.Text(t.Title).Style(mygostyle.FontSize(k.bodySize()), k.rowName(), mygostyle.MinWidth(0))
							ui.Text(func() string {
								s.play.Get()
								s.prefs.Get()
								return s.artistsLine(t)
							}).Style(mygostyle.FontSize(k.smallSize()), mygostyle.TextColor(k.muted), mygostyle.SingleLine(true), mygostyle.MinWidth(0))
						})
					})
					// Large text takes its room: the sheet the bar opens has it too.
					if !k.large() {
						s.likeButton("phone-like", t, 20)
					}
				})
			}, func() {
				ui.Text(k.words(locales.PlayerPickSomething())).Style(mygostyle.FontSize(k.smallSize()), mygostyle.TextColor(k.muted), mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Padding(0, 8, 0, 8), k.wholeLines(1))
			})
			// A private session's mark (privatesession.go).
			s.privateMark(20)
			toggle := s.roundLive("toggle",
				func() string { name, _ := toggleOf(s.play.Get()); return name },
				func() string { _, label := toggleOf(s.play.Get()); return label },
				false, func() bool {
					st := s.play.Get()
					_, has := st.Current()
					return st.Loading || !has && len(st.Queue) == 0
				}, 44, 22)
			toggle.Style(mygostyle.Opacity(busy.Get))
			toggle.OnClick(func() {
				s.p.Toggle()
			})
			s.roundLive("next", is("next"), is(locales.PlayerNext()), false, func() bool { return !playing.Get() }, 44, 20).OnClick(func() {
				s.p.Next()
			})
		})
		s.playedLine()
	})
}

// busyOpacity is the opacity of a play button that pulses while the track
// buffers, or waits for the network to play, and is 1 else.
func (s *shell) busyOpacity() *ui.Animated {
	pulse := ui.NewMemo(func() bool { return pulses(s.play.Get()) })
	busy := ui.NewAnimated(1, ui.Animation{})
	ui.Watch(pulse.Get, func(on, _ bool) {
		if !on {
			busy.Stop()
			busy.Jump(1)
			return
		}
		busy.Play([]ui.Keyframe{
			{Value: 1},
			{At: 450 * time.Millisecond, Value: 0.55, Ease: ui.EaseInOut},
			{At: 900 * time.Millisecond, Value: 1, Ease: ui.EaseInOut},
		}, ui.KeyframeOptions{Repeat: ui.RepeatForever})
	})
	return busy
}

// playedLine is the line across the foot of the phone's player bar,
// filled in the accent as far as the track played: full for a live
// stream.
func (s *shell) playedLine() {
	k := &s.lk
	accent := k.accent
	line := ui.Box().Key("phone-played").Style(mygostyle.Height(2), mygostyle.Width(mygostyle.Fill), mygostyle.Background(k.border))
	ui.Effect(func() {
		s.pos.Get()
		s.play.Get()
		line.Repaint()
	})
	line.Draw(func(p *ui.Painter, r ui.Rect) {
		st := s.play.Peek()
		done := float32(0)
		switch cur, ok := st.Current(); {
		case st.Live:
			done = 1
		case ok:
			dur := st.Duration
			if dur <= 0 {
				dur = ms(cur.Track.DurationMs)
			}
			if dur > 0 {
				done = min(float32(s.pos.Peek().Seconds()/dur.Seconds()), 1)
			}
		}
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
	row := s.buttonBase().Key(key).Style(mygostyle.Height(k.row), mygostyle.Padding(0, 12, 0, 12), mygostyle.Gap(16), mygostyle.Justify(mygostyle.Start), mygostyle.Radius(k.radiusSm), mygostyle.Cursor(mygostyle.CursorPointer),
		mygostyle.Pressed(mygostyle.Background(k.press))).Label(k.words(label))
	row.OnClick(func() {
		s.navigate(path)
	})
	row.Children(func() {
		ui.Icon(svg).Style(mygostyle.FontSize(20), mygostyle.TextColor(k.text))
		ui.Text(k.words(label)).Style(mygostyle.FontSize(k.bodySize()), mygostyle.Grow(1), mygostyle.MinWidth(0), k.shortLine())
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
