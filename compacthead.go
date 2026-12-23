package main

// The head of a playlist, an album, an artist or the liked songs, in the
// top bar once the page scrolled it away, and the rows that stay pinned
// under the top bar, as the search and the sort of the tracks: the page
// tells where they are down it, and the frame where it scrolled.

import (
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// shownPage is what the window knows of the page it shows, for the top
// bar, which builds before the page, and for the rows pinned under it.
type shownPage struct {
	// path is the page's path.
	path string
	// scroll is where the page scrolled: its scroll container keeps it,
	// and as the view builds, it holds where the frame shows the page.
	scroll ui.ScrollState
	// content is the page's content, while the page builds, which what the
	// page measures is down from; view is how tall the page shows, as
	// laid out last.
	content ui.Element
	view    float32
	// bar is what the top bar shows of the page's head once it scrolled
	// away, nil for a page without one, and barAt how far the page
	// scrolls before it does: until the head's buttons are half under
	// the top bar. It's 0 until the head was laid out.
	bar   *barHead
	barAt float32
	// pins are the rows pinned under the top bar once the page scrolled
	// past them, by key; room is how tall the page is at least, for one
	// of them to stay pinned while what its search finds is short.
	pins map[string]*pin
	room float32
	// section is the place of the section a page of sections shows
	// (sectionView), since the page showed it, and inset where the section
	// sits in the content, as laid out last: the rows it pins place
	// themselves on the content, from its sides and its top.
	section *sectionPlace
	inset   sectionInset
	// built is set once the page built its scroll container in the build
	// of the view, and was in the build before; fresh while the page
	// builds in the first build that shows it.
	built, was, fresh bool
}

// startPage starts a build of the view: the page shown builds again.
func (s *shell) startPage() {
	sp := &s.here
	sp.was, sp.built, sp.content = sp.built, false, ui.Element{}
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// showPage takes the scroll container page of the page shown as it
// builds, and returns where it keeps where it scrolled. A page new to the
// window starts without a head or pins, until it was laid out.
func (s *shell) showPage(page ui.Element) *ui.ScrollState {
	sp := &s.here
	if !sp.was || sp.path != s.pagePath {
		// The window keeps each handle bound for good: one does for
		// every page.
		handle := sp.scroll.Handle
		*sp = shownPage{path: s.pagePath, pins: map[string]*pin{}, fresh: true}
		sp.scroll.Handle = handle
	}
	sp.built, sp.bar, sp.room, sp.inset = true, nil, 0, sectionInset{}
	if h := page.LayoutBounds().H; h > 0 {
		sp.view = h
	}
	return s.pageScrolled()
}

// takeContent takes col, the content of the page shown, as it builds in
// its scroll container page. The router keeps the pages of the history
// where they scrolled: shown again, a page goes on from where its last
// frame laid it out, and a new one from its top.
func (s *shell) takeContent(page, col ui.Element) {
	sp := &s.here
	sp.content = col
	if !sp.fresh {
		return
	}
	sp.fresh = false
	if s.capScroll != nil {
		return // capture mode scrolls it
	}
	sp.scroll.Y = 0
	if b, in := page.LayoutBounds(), col.LayoutBounds(); b != (ui.Rect{}) && in != (ui.Rect{}) {
		sp.scroll.Y = max(b.Y-in.Y, 0)
	}
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// pageScrolled is where the page shown scrolled: capture mode scrolls it
// itself.
func (s *shell) pageScrolled() *ui.ScrollState {
	if s.capScroll != nil {
		return s.capScroll
	}
	return &s.here.scroll
}

// pageY is how far the page shown scrolled, as the frame shows it: as far
// as the frame before laid it out for the end, which math.MaxFloat32 asks
// for.
func (s *shell) pageY() float32 {
	sc := s.pageScrolled()
	if sc.Y >= math.MaxFloat32/2 {
		return sc.MaxY
	}
	return max(sc.Y, 0)
}

// downPage returns how far down the page shown e's top and bottom were, as
// the frame before laid them out, false for an element of a page that
// isn't shown, or not laid out yet.
func (s *shell) downPage(e ui.Element) (top, bottom float32, ok bool) {
	sp := &s.here
	if !sp.built || s.pagePath != sp.path {
		return 0, 0, false
	}
	b, in := e.LayoutBounds(), sp.content.LayoutBounds()
	if b == (ui.Rect{}) || in == (ui.Rect{}) {
		return 0, 0, false
	}
	return b.Y - in.Y, b.Y + b.H - in.Y, true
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

// headed tells the top bar of the head of the page shown: row, whose
// foot holds its buttons, and what the top bar shows of it once they're
// half under the top bar. A page that isn't shown tells nothing.
func (s *shell) headed(row ui.Element, bar barHead) {
	sp := &s.here
	if !sp.built || s.pagePath != sp.path {
		return
	}
	sp.bar = &bar
	if _, bottom, ok := s.downPage(row); ok {
		sp.barAt = max(bottom-20, 1)
	}
}

// shownHead is the head the top bar shows, if the page shown has one, and
// whether the page scrolled it away.
func (s *shell) shownHead() (*barHead, bool) {
	sp := &s.here
	if !sp.was || sp.path != s.router.Path() || sp.bar == nil || sp.barAt <= 0 {
		return nil, false
	}
	return sp.bar, s.pageY() >= sp.barAt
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
	row := ui.Row().Key("bar-head").Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.AlignSelf(style.Stretch), style.Gap(4), style.Padding(0, 4, 0, 4), style.Align(style.Center), style.Overflow(style.Clip))
	h, away := s.shownHead()
	if h == nil {
		// Another page's head never fades out over this one.
		// TODO(mygo 1.0): animations keyed on an element are gone: Jump, Velocity and Settled are methods of the *ui.Animated made once (see docs/ui/migration.md#animation)
		row.Jump("fade", 0)
		return
	}
	target := float32(0)
	if away {
		target = 1
	}
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	fade := row.AnimateTo("fade", target, k.spring(false))
	if fade <= 0 {
		return
	}
	// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
	row.Style(ui.LiveOpacity(fade))
	wide := row.Bounds().W >= barRoom
	download := h.download != nil && s.anyDownloadable(h.download.tracks)
	menu := h.menu
	if menu == nil && download && !wide {
		// The download alone, in the menu.
		menu = func(m *ui.Menu) {
			// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
			if a := s.downloadOf(h.download); m.Item(a.item).Chosen() {
				a.run()
			}
		}
	}
	row.Children(func() {
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case h.glyph != nil:
			// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(k.tile(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(32), style.Height(32), style.NoShrink(true), style.Radius(k.radiusSm), style.Background(k.tile(1)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(k.tileText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(h.glyph).Style(style.FontSize(16), style.TextColor(k.tileText))
			})
		default:
			s.cover("bar-cover", h.art, 32, h.round)
		}
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		name := ui.Text(k.words(h.title)).Style(style.FontSize(k.bodySize()), style.Font(k.display), style.SingleLine(true), style.MinWidth(0), style.MarginStart(6), style.MarginEnd(8))
		k.labelWeight(name)
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if h.play != nil && s.round("bar-play", "play", locales.CompactHeadPlay(h.title), true, false, 32, 16).Style(style.NoShrink(true)).Clicked() {
			h.play()
		}
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if h.shuffle != nil && s.iconButton("bar-shuffle", "shuffle", locales.CompactHeadShuffle(h.title), false, 18).Style(style.NoShrink(true)).Clicked() {
			h.shuffle()
		}
		if download && wide {
			a := s.downloadOf(h.download)
			s.iconButton("bar-download", "download", k.sentence(a.label), a.done, 18).Style(style.NoShrink(true)).OnClick(func() {
				a.run()
			})
		}
		if menu != nil {
			s.iconButton("bar-more", "more", locales.CompactHeadMore(h.title), false, 18).Style(style.NoShrink(true)).Menu(menu)
		}
	})
}

// pin is where a row that pins under the top bar sits down its page, as
// laid out last: its top and its height, and whether it was pinned.
type pin struct {
	top, h float32
	pinned bool
}

// pinPad is the room above and below a row pinned under the top bar.
const pinPad = 12

// pinRow is a row of the page, keyed key, that stays under the top bar once
// the page scrolls past it, on the ground, over what scrolls under it, as
// the search and the sort of a playlist's tracks do. Pinned and in its
// place, it's the same element, so that the box typed in keeps the focus,
// and its room stays where it was. It returns the row, and its pin, or nil
// on a page that isn't shown, where it never pins.
func (s *shell) pinRow(key string) (ui.Element, *pin) {
	k := &s.lk
	sp := &s.here
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !sp.built || s.pagePath != sp.path {
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		return ui.Row().Key(key).Margin(0, 0, 16), nil
	}
	p := sp.pins[key]
	fresh := p == nil
	if fresh {
		p = &pin{}
		sp.pins[key] = p
	}
	// Where the frame shows the page: what the scroll container lays out
	// with, as the view builds.
	y := s.pageY()
	// Scrolled to where it pins, as a search does (trackTools), it's
	// pinned: in its place, the same.
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if p.h == 0 || y < p.at()-0.5 {
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		row := ui.Row().Key(key).Margin(0, 0, 16)
		// Pinned when it was laid out last, as on a page shown again, it
		// was elsewhere.
		if top, bottom, ok := s.downPage(row); ok && !fresh && !p.pinned {
			p.top, p.h = top, bottom-top
		}
		p.pinned = false
		return row, p
	}
	// TODO(mygo 1.0): .Height(p.h) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	room := ui.Box().Key(key+"-room").Style(style.Height(p.h), style.NoShrink(true)).Margin(0, 0, 16)
	if top, _, ok := s.downPage(room); ok && p.pinned {
		p.top = top
	}
	p.pinned = true
	// On the content's box, whose sides are the pane's: a section's row
	// is in the section, under the page's header (sectionView).
	in := sp.inset
	// TODO(mygo 1.0): .Top(y - in.top) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Left(-in.left) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Right(-in.right) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Right(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(k.gutter) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .BorderColor(k.border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	row := ui.Row().Key(key).Style(style.Position(style.Absolute), style.Top(y-in.top), style.Left(-in.left), style.Right(-in.right), style.Padding(pinPad, k.gutter), style.BorderColor(k.border), style.BorderWidth(0, 0, 1, 0))
	s.groundOn(row)
	return row, p
}

// at is how far the page scrolls for p's row to pin under the top bar,
// where it shows as in its place.
func (p *pin) at() float32 { return max(p.top-pinPad, 0) }
