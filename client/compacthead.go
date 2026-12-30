package main

// The head of a playlist, an album, an artist or the liked songs, in the
// top bar once the page scrolled it away, and the rows that stay pinned
// under the top bar, as the search and the sort of the tracks: the page
// tells where they are down it, and the frame where it scrolled.

import (
	"runtime"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// pageHere is what the window knows of one page it keeps made, for the top
// bar, which builds before the page, and for the rows pinned under it. A
// page is made once (MyGo 1.0's router keeps it): its parts tell what they
// measure as signals, which the top bar follows.
type pageHere struct {
	// path is the page's path.
	path string
	// scroll is where the page scrolled: its scroll container is bound
	// to it (TrackScroll).
	scroll *ui.ScrollState
	// content is the page's content, which what the page measures is
	// down from; view is how tall the page shows, as laid out last, between
	// the bars it runs under (underBars).
	content ui.Element
	view    float32
	// scrolls is the page's scroll container.
	scrolls ui.Element
	// made is the shell's look the page was made in (madeAt), and at how
	// far it scrolled there.
	made int
	at   float32
	// showing is the visit whose section a page of sections shows, or
	// showed last.
	showing *visit
	// bar is what the top bar shows of the page's head once it scrolled
	// away, nil for a page without one, and barAt how far the page
	// scrolls before it does: until the head's buttons are half under
	// the top bar. It's 0 until the head was laid out.
	bar   *ui.Signal[*barHead]
	barAt *ui.Signal[float32]
	// pins are the rows pinned under the top bar once the page scrolled
	// past them, by key; room is how tall the page is at least, for one
	// of them to stay pinned while what its search finds is short.
	pins map[string]*pin
	room *ui.Signal[float32]
	// inset is where a page of sections' section sits in the content, as laid out last
	// (sectionView): the rows it pins place themselves on the content, from its sides.
	inset *ui.Signal[sectionInset]
}

// shownPage is what the window knows of the pages it keeps made, by path:
// the shell's here. The page shown is the one of the router's path.
type shownPage struct {
	pages map[string]*pageHere
	// ver counts the pages made and gone, which the top bar follows.
	ver *ui.Signal[int]
	// none stands for the page shown while no page told of itself.
	none *pageHere
	// visits are the router's history, with the page of each, and at the one
	// shown (visits.go).
	visits []*visit
	at     int
	// typing is the text field that had the focus as the window is made
	// again, by name, while the page shown is made (keepField), and gone
	// tells when the pages made last have gone (mainPane).
	typing string
	gone   *ui.Signal[bool]
}

// ready makes what the shell's here keeps, once.
func (sp *shownPage) ready() {
	if sp.ver != nil {
		return
	}
	sp.pages = map[string]*pageHere{}
	sp.ver = ui.NewSignal(0)
}

// hold has the page shown at path be pg while what is being made lasts.
func (sp *shownPage) hold(path string, pg *pageHere) {
	c := ui.Current()
	sp.pages[path] = pg
	tell := func() { sp.ver.Set(sp.ver.Peek() + 1) }
	c.Post(tell)
	ui.OnCleanup(func() {
		if sp.pages[path] == pg {
			delete(sp.pages, path)
		}
		c.Post(tell)
	})
}

// newPageHere is the state of a page of path.
func newPageHere(path string, gutter float32) *pageHere {
	return &pageHere{path: path, scroll: ui.NewScrollState(), pins: map[string]*pin{},
		bar: ui.NewSignal[*barHead](nil), barAt: ui.NewSignal(float32(0)), room: ui.NewSignal(float32(0)),
		inset: ui.NewSignal(sectionInset{left: gutter, right: gutter})}
}

// hereOf is the page of path, nil for none: "" is the page shown, as a
// handler asks. The pages made and gone are followed in a binding.
func (s *shell) hereOf(path string) *pageHere {
	sp := &s.here
	sp.ready()
	sp.ver.Get()
	if path == "" {
		path = s.router.Path()
		// The history may hold another visit to it.
		if v := sp.visits[sp.at]; v.path == path && v.page != nil {
			return v.page
		}
	}
	return sp.pages[path]
}

// hereBuilt is the page whose parts are being made, read once: showPage
// put it in its place (hold) before they are.
func (s *shell) hereBuilt() *pageHere { return ui.Untrack(s.hereNow) }

// hereNow is the page whose parts are being made, or, in a handler, the
// page shown; a page that never told of itself has a stand-in.
func (s *shell) hereNow() *pageHere {
	// The history may hold another visit to its path, made later.
	if s.cur != nil && s.cur.here != nil {
		return s.cur.here
	}
	if pg := s.hereOf(s.pagePath); pg != nil {
		return pg
	}
	sp := &s.here
	if sp.none == nil {
		sp.none = newPageHere("", s.lk.gutter)
	}
	return sp.none
}

// showPage takes the scroll container page of the page being built, and
// returns where it keeps where it scrolled: the page's, or, in capture
// mode, the one that scrolls it (act:scroll). Bind it with TrackScroll.
func (s *shell) showPage(page ui.Element) *ui.ScrollState {
	sp := &s.here
	sp.ready()
	path := s.pagePath
	pg := newPageHere(path, s.lk.gutter)
	pg.made = s.madeAt()
	// Laid out again, for a phone or a computer, the page goes on from
	// where the one before it is (#896), once it is as tall, unless the user
	// scrolled it by then. A window made again meanwhile takes the place on.
	pg.at = sp.take(s.cur.visit, pg)
	type at struct{ y, most float32 }
	going, put := pg.at > 0, pg.at
	if going {
		// From its first frame, where it is as tall by then.
		pg.scroll.ScrollTo(0, put)
	}
	ui.Watch(func() at { return at{pg.scroll.Y(), pg.scroll.MaxY()} }, func(v, was at) {
		switch {
		case s.madeAt() != pg.made:
		case going && (stillAt(v.y, min(put, v.most)) || stillAt(v.y, min(put, was.most))):
			// There is no room to scroll until it is laid out.
			if v.most != was.most {
				put, going = min(pg.at, v.most), v.most < pg.at
				pg.scroll.ScrollTo(0, put)
			}
		default:
			going, pg.at = false, max(v.y, 0)
		}
	})
	sp.hold(path, pg)
	s.cur.here, pg.scrolls = pg, page
	s.readsIn(page)
	size := page.Size()
	ui.Watch(func() float32 { in := s.pageInsets(); return size.Get().Height - in.Top - in.Bottom }, func(v, _ float32) {
		if v > 0 {
			pg.view = v
		}
	})
	return s.scrollOf(pg)
}

// alsoAt has the page shown at path be pg while what is being made, a
// section of it, lasts.
func (s *shell) alsoAt(pg *pageHere, path string) {
	sp := &s.here
	if was := sp.pages[path]; was == pg || pg == sp.none {
		return
	}
	sp.hold(path, pg)
}

// scrollOf is where pg scrolled: capture mode scrolls the pages itself.
func (s *shell) scrollOf(pg *pageHere) *ui.ScrollState {
	if s.capScroll != nil {
		return s.capScroll
	}
	return pg.scroll
}

// takeContent takes col, the content of the page being built, as it builds
// in its scroll container page. The router keeps the pages of the history
// where they scrolled: shown again, a page goes on from where it was left,
// and a new one from its top (TrackScroll).
func (s *shell) takeContent(page, col ui.Element) {
	if pg := s.hereBuilt(); pg != s.here.none {
		pg.content = col
	}
}

// pageRoom is the least height of the page being built, as the rows pinned
// under the top bar ask for it (pinRow): its content takes it in its style.
func (s *shell) pageRoom() style.Attr {
	return style.MinHeight(s.hereBuilt().room.Get)
}

// pageScrolled is where the page shown scrolled: capture mode scrolls it
// itself. Scroll it with ScrollTo.
func (s *shell) pageScrolled() *ui.ScrollState {
	return s.scrollOf(s.hereNow())
}

// pageY is how far the page shown scrolled, as the frame shows it.
func (s *shell) pageY() float32 {
	return max(s.pageScrolled().Y(), 0)
}

// downPage returns how far down the page being built, or shown, e's top
// and bottom were, as the frame before laid them out, false for an element
// of a page not laid out yet. Ask it in a handler or a watch.
func (s *shell) downPage(e ui.Element) (top, bottom float32, ok bool) {
	return downPageOf(s.hereNow(), e)
}

func downPageOf(pg *pageHere, e ui.Element) (top, bottom float32, ok bool) {
	if !pg.content.Valid() {
		return 0, 0, false
	}
	b, in := e.LayoutBounds(), pg.content.LayoutBounds()
	if b == (ui.Rect{}) || in == (ui.Rect{}) {
		return 0, 0, false
	}
	return b.Y - in.Y, b.Y + b.H - in.Y, true
}

// pageToRow scrolls the page shown to row, clear of the rows pinned under the
// top bar, which ScrollIntoView would leave it behind; inset is the window's at
// its top. Ask it after a frame that laid row out.
func (s *shell) pageToRow(row ui.Element, inset float32) {
	pg := s.hereNow()
	foot := s.pinnedFoot(pg, inset)
	sc := s.scrollOf(pg)
	if top, _, ok := downPageOf(pg, row); ok && top < sc.Y()+foot {
		sc.ScrollTo(0, max(top-foot, 0))
		return
	}
	s.scrollTo(row, ui.ScrollIntoViewOptions{})
}

// pinnedFoot is how far below the top of what shows of pg the rows pinned
// there end; inset is the window's at its top.
func (s *shell) pinnedFoot(pg *pageHere, inset float32) float32 {
	var foot float32
	for _, p := range pg.pins {
		foot = max(foot, p.h)
	}
	if foot > 0 && s.underTop(pg.path) {
		foot += inset
	}
	return foot
}

// barHead is what the top bar shows of a page's head once the page
// scrolled it away: the collection's artwork, round for an artist, or a
// glyph for what has none, its title, and the head's actions.
type barHead struct {
	title    string
	art      []media.Image
	round    bool
	glyph    *ui.SVG
	play     func()
	shuffle  func()
	download *downloadHead
	menu     func(m *ui.Menu)
}

// headed tells the top bar of the head of the page being built: row, whose
// foot holds its buttons, and what the top bar shows of it once they're
// half under the top bar.
func (s *shell) headed(row ui.Element, bar barHead) {
	pg := s.hereBuilt()
	if pg == s.here.none {
		return
	}
	// The view may not write signals as it is made.
	ui.Current().Post(func() { pg.bar.Set(&bar) })
	ui.Watch(row.Size().Get, func(ui.Size, ui.Size) {
		if _, bottom, ok := downPageOf(pg, row); ok {
			pg.barAt.Set(max(bottom-20, 1))
		}
	})
}

// shownHead is the head the top bar shows, if the page shown has one, and
// whether the page scrolled it away. Follow it in a binding.
func (s *shell) shownHead() (*barHead, bool) {
	pg := s.hereOf("")
	if pg == nil {
		return nil, false
	}
	h, at := pg.bar.Get(), pg.barAt.Get()
	if h == nil || at <= 0 {
		return nil, false
	}
	return h, s.scrollOf(pg).Y() >= at
}

// barRoom is how wide the top bar's head is at least for its download
// button: narrower, the download is in its menu.
const barRoom = 300

// topBarHead takes the room of the top bar between the search box and the
// command palette's button. Once the page shown scrolled its head away, it
// shows the head there, small: the artwork, the title, which an ellipsis
// ends where it's long, and the head's play, shuffle and download, which
// fade in, and out as the head comes back, at once while the computer
// asks for less motion. It builds nothing while it shows nothing.
func (s *shell) topBarHead() {
	k := &s.lk
	s.here.ready()
	fade := ui.AnimateTo(func() float32 {
		if _, away := s.shownHead(); away {
			return 1
		}
		return 0
	}, k.spring(false))
	// The head shown last, which fades out while its page still shows: one
	// that never went away isn't built, for screen readers to pass over.
	var last *barHead
	shows := ui.NewMemo(func() *barHead {
		h, away := s.shownHead()
		out := fade.Get() <= 0
		switch {
		case away:
			last = h
		case h != last || out:
			return nil
		}
		return h
	})
	ui.DynamicOn(shows.Get, func(h *barHead) {
		if h == nil {
			// Its room stays, which keeps what follows at the bar's end.
			ui.Box().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Padding(0, 4))
			return
		}
		row := ui.Row().Key("bar-head").Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.AlignSelf(style.Stretch), style.Gap(4), style.Padding(0, 4, 0, 4), style.Align(style.Center), style.Overflow(style.Clip), ui.LiveOpacity(fade))
		// A head faded out takes no clicks.
		row.PassThrough(func() bool { return fade.Get() <= 0 })
		size := row.Size()
		wide := func() bool { return size.Get().Width >= barRoom }
		// The download the head holds, as the downloads are now.
		downloadOf := func() downloadAction {
			s.keptNow.Get()
			return s.downloadOf(h.download)
		}
		downloadable := func() bool {
			s.keptNow.Get()
			return h.download != nil && s.anyDownloadable(h.download.tracks)
		}
		menu := h.menu
		if menu == nil {
			menu = func(m *ui.Menu) {
				// The download alone, in the menu, where it has no room.
				if h.download == nil || size.Peek().Width >= barRoom || !s.anyDownloadable(h.download.tracks) {
					return
				}
				a := s.downloadOf(h.download)
				m.Item(a.item).OnClick(a.run)
			}
		}
		row.Children(func() {
			if h.glyph != nil {
				ui.Box().Style(style.Width(32), style.Height(32), style.NoShrink(true), style.Radius(k.radiusSm), style.Background(k.tile(1)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Icon(h.glyph).Style(style.FontSize(16), style.TextColor(k.tileText))
				})
			} else {
				s.cover("bar-cover", h.art, 32, h.round)
			}
			name := ui.Text(k.words(h.title)).Style(style.FontSize(k.bodySize()), style.Font(k.display), style.SingleLine(true), style.MinWidth(0), style.MarginStart(6), style.MarginEnd(8))
			k.labelWeight(name)
			if h.play != nil {
				s.round("bar-play", "play", locales.CompactHeadPlay(h.title), true, false, 32, 16).Style(style.NoShrink(true)).OnClick(h.play)
			}
			if h.shuffle != nil {
				s.iconButton("bar-shuffle", "shuffle", locales.CompactHeadShuffle(h.title), false, 18).Style(style.NoShrink(true)).OnClick(h.shuffle)
			}
			if h.download != nil {
				ui.Show(func() bool { return downloadable() && wide() }, func() {
					s.iconButtonLive("bar-download", is("download"), func() string { return k.sentence(downloadOf().label) },
						func() bool { return downloadOf().done }, 18).Style(style.NoShrink(true)).OnClick(func() { downloadOf().run() })
				})
			}
			ui.Show(func() bool { return h.menu != nil || downloadable() && !wide() }, func() {
				s.menuOn(s.iconButton("bar-more", "more", locales.CompactHeadMore(h.title), false, 18).Style(style.NoShrink(true)), menu)
			})
		})
	})
}

// pin is where a row that pins under the top bar sits down its page, as
// laid out last: its top and its height, and whether it is pinned.
type pin struct {
	top, h float32
	pinned *ui.Signal[bool]
	pg     *pageHere
}

// pinPad is the room above and below a row pinned under the top bar.
const pinPad = 12

// titleScrolls is set where MyGo has a page that starts at the window's
// top inset go on up under it, its content moved down by the inset, so
// that it scrolls under the status bar: on iOS (extendUnderTop). Tests
// set it.
var titleScrolls = runtime.GOOS == "ios"

// underTop tells whether the page of path goes on up under the window's
// top inset: in the phone's layout on iOS, on an iPhone or in an iPad
// window as narrow as a phone's, where the system's stack of pages leaves
// the page at the top inset; over the search's page, the search box keeps
// it clear. MyGo sticks a row from the page's top, under the status bar,
// not from where its content starts: a row pinned there is placed the
// inset lower. While the full-screen lyrics show, the system's bar is
// away (usePhone) and the page may be below a bar of the app's own, but
// they cover it, and the page goes under the inset again as they close:
// this doesn't follow them, so that a page made meanwhile is right then.
func (s *shell) underTop(path string) bool {
	return titleScrolls && s.phone.on && section(path) != "search"
}

// pinRow is a row of the page being built, keyed key, that stays under the
// top bar once the page scrolls past it, on the ground, over what scrolls
// under it, as the search and the sort of a playlist's tracks do: sticky,
// so that it is the same element pinned and in its place, and the box typed
// in keeps the focus. It returns the row, and its pin.
func (s *shell) pinRow(key string) (ui.Element, *pin) {
	k := &s.lk
	pg := s.hereNow()
	safe, under := ui.Current().SafeArea(), s.underTop(pg.path)
	top := func() float32 {
		if under {
			return pinPad + safe.Get().Top
		}
		return pinPad + s.pageInsets().Top
	}
	p := pg.pins[key]
	if p == nil {
		p = &pin{pinned: ui.NewSignal(false), pg: pg}
		pg.pins[key] = p
	}
	// On the content's box, whose sides are the pane's: a section's row
	// is in the section, under the page's header (sectionView). It pads
	// as the page does, and takes the room above and below it from its
	// margins, so that it takes the room it did in place. The line under
	// it shows once it pins: there in its place too, unseen, so that what
	// is under it doesn't move down as it pins.
	row := ui.Row().Key(key).Style(style.Position(style.Sticky), style.Top(top), style.Padding(pinPad, k.gutter), style.MarginTop(-pinPad), style.MarginBottom(16-pinPad-1),
		style.MarginLeft(func() float32 { return -pg.inset.Get().left }), style.MarginRight(func() float32 { return -pg.inset.Get().right }),
		style.BorderWidth(0, 0, s.lk.line, 0), style.BorderColor(func() style.Color {
			if p.pinned.Get() {
				return k.border
			}
			return style.Transparent
		}))
	s.groundOn(row)
	sc := s.scrollOf(pg)
	// It pins by its margin's edge, which its top's margin puts above it.
	// Where the page scrolled to meet it, as laid out while it's in its place.
	follow := func(y, was float32) {
		// Laid out at the page's top, it is held there, not in its place,
		// which is no lower.
		if top, bottom, ok := downPageOf(pg, row); ok && (top > max(y, was, 0)+0.5 || p.h == 0 || top+pinPad < p.top) {
			p.top, p.h = top+pinPad, bottom-top
		}
		if on := p.h > 0 && y >= p.at()-0.5; on != p.pinned.Peek() {
			p.pinned.Set(on)
		}
	}
	ui.Watch(sc.Y, follow)
	ui.Watch(row.Size().Get, func(ui.Size, ui.Size) {
		y := ui.Untrack(sc.Y)
		follow(y, y)
	})
	return row, p
}

// at is how far the page scrolls for p's row to pin under the top bar,
// where it shows as in its place.
func (p *pin) at() float32 { return max(p.top-pinPad, 0) }
