package main

// A shelf that holds more than it shows opens the rest in place, where it
// is, rather than on a page of its own: a shelf of YouTube Music whose
// header has a More button that opens a page (media.Shelf.MoreID), and the
// user's own Recently played once they played more than it shows. Its More
// button turns it into all it holds, and "less" back into its row.

import (
	"context"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

const (
	// moreInitialCap is the floor on how many tiles a shelf opened in place
	// shows at first (at least len(sh.Items)+24): longer shelves, as New
	// releases' two hundred albums, show the rest once asked to.
	moreInitialCap = 48
	// moreRecentCap is how many of the tracks played last Recently played
	// shows once opened.
	moreRecentCap = 120
	// moreHistoryID is the page of what the user played on YouTube Music,
	// which the Library's History already shows; no shelf opens it in place.
	moreHistoryID = "FEmusic_history"
	// morePageArtist is the kind of page (media.Shelf.MorePageType) of an
	// artist, which MixMusic has a page of its own for.
	morePageArtist = "MUSIC_PAGE_TYPE_ARTIST"
	// morePagePlaylist is the kind of page (media.Shelf.MorePageType) of a
	// playlist (as Explore's Trending shelf), which opens as a playlist page
	// rather than a single-column browse grid.
	morePagePlaylist = "MUSIC_PAGE_TYPE_PLAYLIST"
)

// moreRowKey is the part of look that sets an art tile row's height, so a
// measured row height resets when the layout, text size or font changes.
type moreRowKey struct {
	cover, gap, scale float32
	cards             bool
	body              string
	headings          headingStyle
}

// shelfMoreState is which shelves show all they hold, by page and shelf,
// as shelfScroll is: expanded are those opened in place, and showAll those
// of them that show past moreInitialCap. rowHeight keeps the measured height
// of a grid tile row for rowKey. recent are the tracks played last that
// Recently played shows once opened, of the library at recentVersion, once
// recentBuilt. reveal is the shelf, by page and key as shelfWith keeps its
// place, that the less under its grid turned back into its row, whose
// header comes back into view in the next frame (#1372). focus is the
// button, by page and key too, that takes the focus a button of the shelf
// left as it went with what it did, as the less that turns the shelf back
// into its row, once it's built (focusTo): else Tab and a TV remote's
// arrows would start over from the window's first control. focusAge is
// how many frames began since focus was set: a mark its button didn't
// take within focusFrames, as when the page changed or the shelves' keys
// did, goes, so that it never takes the focus later, unasked.
type shelfMoreState struct {
	expanded map[string]bool
	showAll  map[string]bool
	reveal   string
	focus    string
	focusAge int

	rowKey    moreRowKey
	rowHeight float32

	recent        []media.Item
	recentVersion uint64
	recentBuilt   bool
}

// open opens the shelf at in place, and shut turns it back into its row,
// which shows moreInitialCap at first when opened again.
func (m *shelfMoreState) open(at string) {
	if m.expanded == nil {
		m.expanded = map[string]bool{}
	}
	m.expanded[at] = true
}

func (m *shelfMoreState) shut(at string) {
	delete(m.expanded, at)
	delete(m.showAll, at)
}

// all has the shelf at show past moreInitialCap.
func (m *shelfMoreState) all(at string) {
	if m.showAll == nil {
		m.showAll = map[string]bool{}
	}
	m.showAll[at] = true
}

// isRecentShelf reports whether sh is the user's own Recently played
// (app.Catalog.LocalShelves).
func isRecentShelf(sh media.Shelf) bool {
	return sh.Source == media.SourceLocal && sh.Key == "recent"
}

// morePlaylistID returns the YouTube playlist ID (without its leading "VL")
// when sh's More button opens a playlist page directly.
func morePlaylistID(sh media.Shelf) (string, bool) {
	if sh.Source != media.SourceYouTube || sh.MoreID == "" {
		return "", false
	}
	if sh.MorePageType != morePagePlaylist && !(sh.MorePageType == "" && strings.HasPrefix(sh.MoreID, "VL")) {
		return "", false
	}
	id := strings.TrimPrefix(sh.MoreID, "VL")
	return id, id != ""
}

// canExpandShelf reports whether the shelf sh (already filtered by
// shownShelf) offers a More button: a shelf of YouTube Music whose More
// button opens a page other than the history, or Recently played while the
// user has more visible played tracks than sh already holds.
func canExpandShelf(s *shell, sh media.Shelf) bool {
	switch {
	case isRecentShelf(sh):
		return len(s.shownItems(s.recentMore())) > len(sh.Items)
	case sh.Source == media.SourceYouTube:
		return sh.MoreID != "" && sh.MoreID != moreHistoryID
	}
	return false
}

// recentMore are the tracks played last, at most moreRecentCap, as the
// library has them now: read again only once it changed, as the shelves of
// localShelves are.
func (s *shell) recentMore() []media.Item {
	m := &s.shelfMore
	if v := s.svc.Collection.Version(); !m.recentBuilt || v != m.recentVersion {
		m.recent = trackItems(s.svc.Catalog.RecentTracks(moreRecentCap))
		m.recentVersion, m.recentBuilt = v, true
	}
	return m.recent
}

// shelfMoreAt identifies a shelf's inline expansion state by its page and
// stable endpoint rather than its positional key, so rotating Home shelves
// on refresh does not expand a different shelf.
func (s *shell) shelfMoreAt(key string, sh media.Shelf) string {
	switch {
	case isRecentShelf(sh):
		return s.pagePath + " local:recent"
	case sh.MoreID != "":
		return s.pagePath + " more:" + sh.MoreID + "/" + sh.MoreParams
	default:
		return s.pagePath + " " + key
	}
}

// shelfActionLabel returns the accessible name for a shelf action button,
// naming the shelf when it has a title and falling back to plain otherwise.
func shelfActionLabel(title string, withTitle func(string) string, plain string) string {
	if title = strings.TrimSpace(title); title == "" {
		return plain
	}
	return withTitle(title)
}

// moreLink returns links, the buttons of the header of the shelf keyed
// key, with the button after them that opens the shelf in place (or opens
// its playlist page when its More endpoint is a playlist).
func (s *shell) moreLink(key string, sh media.Shelf, links func()) func() {
	at := s.shelfMoreAt(key, sh)
	return func() {
		if links != nil {
			links()
		}
		b := s.focusTo(key+"-more", s.moreButtonOf(key+"-more", locales.ShelfMore(), shelfActionLabel(sh.Title, locales.ShelfMoreLabel, locales.ShelfMore())))
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
		if b.Clicked() {
			if pid, ok := morePlaylistID(sh); ok {
				s.navigate(playlistPath(media.ID(media.SourceYouTube, pid)))
				return
			}
			s.shelfMore.open(at)
			s.passFocus(b, key+"-less")
		}
	}
}

// moreButton is a compact 32px pill button displaying text (such as More,
// less, Open, or show all) with accessible name label so it aligns evenly
// beside the 32px shelf header icons instead of towering over them. It
// reports whether it was clicked.
func (s *shell) moreButton(key, text, label string) bool {
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	return s.moreButtonOf(key, text, label).Clicked()
}

// moreButtonOf is moreButton's button, for what asks more of it than a
// click, as its focus.
func (s *shell) moreButtonOf(key, text, label string) ui.Element {
	k := &s.lk
	shown := k.sentence(k.words(text))
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): .Radius(k.round(32)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := s.buttonBase().Style(style.Height(32), style.Padding(0, 14, 0, 14), style.Radius(k.round(32)), style.Cursor(style.CursorPointer)).Label(label)
	ink := k.text
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case k.tonal && b.Pressed():
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.tonalFill.Mix(k.tonalInk, 0.18))
		ink = k.tonalInk
	case k.tonal && b.Hovered():
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.tonalFill.Mix(k.tonalInk, 0.1))
		ink = k.tonalInk
	case k.tonal:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.tonalFill)
		ink = k.tonalInk
	case !k.cards && b.Pressed():
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.text).Border(2, k.text)
		ink = k.bg
	case !k.cards && b.Hovered():
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.hover).Border(2, k.outline)
	case !k.cards:
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		b.Border(2, k.outline)
	case b.Pressed():
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.press).Border(1, k.border)
	case b.Hovered():
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.surface3).Border(1, k.outline)
	default:
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.surface2).Border(1, k.border)
	}
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	if k.moves() {
		s.pressMotion(b, 0.95)
	} else if b.Pressed() {
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		b.Scale(0.97, 0.97)
	}
	b.Children(func() {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		t := ui.Text(shown).Style(style.FontSize(k.smallSize()), style.TextColor(ink), style.NoWrap(true), style.NoShrink(true))
		k.labelWeight(t)
	})
	return b
}

// lessShuts turns the shelf at, keyed key, back into its row when less, a
// less button of its, was clicked, and gives its More the focus when less
// had it (#1372).
func (s *shell) lessShuts(key, at string, less ui.Element) bool {
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if !less.Clicked() {
		return false
	}
	s.shelfMore.shut(at)
	s.passFocus(less, key+"-more")
	return true
}

// focusFrames is how many frames a focus mark waits for its button: the
// less under a grid's More builds two frames on, once the frame between
// scrolled its shelf back into view.
const focusFrames = 2

// passFocus has the button keyed to, of this page, take the focus from b,
// a button of a shelf that goes with what it did, when b has it from the
// keyboard or a TV remote, which shows its ring (#1372). A click focuses
// the button it presses too, with no ring: what it opens shows where the
// pointer is, and the view stays.
func (s *shell) passFocus(b ui.Element, to string) {
	if b.FocusVisible() {
		s.shelfMore.focus, s.shelfMore.focusAge = s.pagePath+" "+to, 0
	}
}

// focusFrame ages the focus mark as a frame begins, and drops it once
// its button had focusFrames frames to take it.
func (m *shelfMoreState) focusFrame() {
	if m.focus == "" {
		return
	}
	if m.focusAge++; m.focusAge > focusFrames {
		m.focus = ""
	}
}

// focusTo gives b, the button keyed key, the focus that passFocus passed
// it, as options say, and returns it.
func (s *shell) focusTo(key string, b ui.Element, options ...ui.FocusOptions) ui.Element {
	if s.shelfMore.focus == s.pagePath+" "+key {
		s.shelfMore.focus = ""
		// TODO(mygo 1.0): .Focus() gives the focus once and returns nothing in 1.0 (called every frame, it kept it): in a view, .AutoFocus(); from a handler, el.Focus()
		b.Focus(options...)
	}
	return b
}

// expandedShelf shows the shelf sh, keyed key, opened in place: all it
// holds, in a grid that wraps, or the shelves of the page its More button
// opens, when it has several, as an artist's or a mood's. Its header keeps
// the buttons that play it, opens the artist of an artist's shelf, and
// ends with the button that turns it back into its row. What YouTube
// Music's page holds is fetched as a page's own is, so that a refresh asks
// for it again.
func (s *shell) expandedShelf(key string, sh media.Shelf) {
	k := &s.lk
	at := s.shelfMoreAt(key, sh)
	var (
		whole   []media.Shelf // what the shelf opens, once it came
		waiting bool
		failed  error
		retry   func()
	)
	if isRecentShelf(sh) {
		all := sh
		all.Items = s.shownItems(s.recentMore())
		whole = []media.Shelf{all}
	} else {
		fetchKey := "more:" + sh.MoreID + "/" + sh.MoreParams
		res := fetch(s, fetchKey, func(ctx context.Context) ([]media.Shelf, error) {
			return s.svc.Catalog.YouTubeShelfMore(ctx, sh.MoreID, sh.MoreParams)
		})
		switch {
		case !res.done:
			waiting = true
		case res.err != nil:
			failed, retry = res.err, func() { s.forget(fetchKey) }
		default:
			for _, m := range res.value {
				// What the settings hide doesn't show (explicit.go).
				if m, shows := s.shownShelf(m); shows && len(m.Items) > 0 {
					whole = append(whole, m)
				}
			}
		}
	}
	// A page of one shelf is the shelf, whole; one that gave nothing, or
	// didn't come, leaves the shelf what it had.
	items, several := sh.Items, len(whole) > 1
	if len(whole) == 1 {
		items = whole[0].Items
	}
	var tracks []media.Track
	if several {
		for _, m := range whole {
			tracks = appendTracks(tracks, m.Items)
		}
	} else {
		tracks = appendTracks(tracks, items)
	}
	lessLabel := shelfActionLabel(sh.Title, locales.ShelfLessLabel, locales.ShelfLess())
	links := func() {
		// The buttons play all the shelf holds now, as its row's play
		// the row.
		if len(tracks) > 0 {
			s.iconButton(key+"-play", "play", locales.TilesPlay(sh.Title), false, 16).OnClick(func() {
				s.p.PlayAll(tracks, false)
			})
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if len(tracks) > 1 && s.iconButton(key+"-shuffle", "shuffle", locales.TilesShuffle(sh.Title), false, 16).Clicked() {
				s.shuffled(tracks)
			}
		}
		if sh.MorePageType == morePageArtist && s.moreButton(key+"-open", locales.TilesOpen(), locales.TilesOpen()) {
			s.navigate(artistPath(media.ID(media.SourceYouTube, sh.MoreID)))
		}
		s.lessShuts(key, at, s.focusTo(key+"-less", s.moreButtonOf(key+"-less", locales.ShelfLess(), lessLabel)))
	}
	col := ui.Column().Key(key)
	if !several {
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		col.Margin(0, 0, k.sections()) // the last of several shelves leaves the room
	}
	if h, far := s.farFromView("shelf "+s.pagePath+" "+key, col); far {
		// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
		col.Height(h) // its tiles build once it nears the view
		return
	}
	col.Children(func() {
		s.sectionHead(sh.Title, links)
		switch {
		case waiting:
			// Keep the already-loaded items visible above the spinner so
			// clicking More never blanks out the shelf while fetching.
			s.moreGrid(key, items, tracks)
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			ui.Column().Key(key+"-loading").Margin(k.gap, 0, 0).Children(func() { s.loading() })
		case several:
			// Each shelf of the page shows as a row of its own, set in
			// under the shelf's title, and opens nothing further.
			// TODO(mygo 1.0): .PaddingStart(k.gap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PaddingStart(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Key(key + "-subs").Style(style.PaddingStart(k.gap)).Children(func() {
				for i, sub := range whole {
					sub.MoreID, sub.MoreParams, sub.MorePageType = "", "", ""
					s.itemShelf(key+"-sub-"+count(i), sub)
				}
			})
		default:
			if failed != nil {
				// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
				ui.Column().Key(key+"-problem").Margin(0, 0, k.gap).Children(func() { s.problem(failed, retry) })
			}
			shown := items
			initialCap := max(moreInitialCap, len(sh.Items)+24)
			if len(shown) > initialCap && !s.shelfMore.showAll[at] {
				shown = shown[:initialCap]
			}
			s.moreGrid(key, shown, tracks)
			if len(shown) < len(items) || len(shown) > 12 {
				// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
				ui.Row().Style(style.Gap(8)).Margin(k.gap, 0, 0).Children(func() {
					if len(shown) < len(items) {
						// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
						if all := s.moreButtonOf(key+"-all", locales.ShelfShowAll(), shelfActionLabel(sh.Title, locales.ShelfShowAllLabel, locales.ShelfShowAll())); all.Clicked() {
							s.shelfMore.all(at)
							// It goes, and the less beside it stays, under
							// the albums it shows, which it scrolls past
							// none of: they start where the view is.
							s.passFocus(all, key+"-less-bottom")
						}
					}
					if len(shown) > 12 && s.lessShuts(key, at, s.focusTo(key+"-less-bottom", s.moreButtonOf(key+"-less-bottom", locales.ShelfLess(), lessLabel), ui.FocusOptions{PreventScroll: true})) {
						// The row it turns into may be above the view,
						// which the grid held; it comes back into view
						// when it is.
						s.shelfMore.reveal = s.pagePath + " " + key
					}
				})
			}
		}
	})
}

// moreGridTile builds one tile of an expanded shelf's grid; tests override it
// to verify which items are built on each frame.
var moreGridTile = func(s *shell, key string, it media.Item, tracks []media.Track) {
	s.itemTile(key, it, tracks)
}

// moreRowHeightEstimate estimates one artTile row's height before layout
// measures a rendered row: cover, gap to text, single-line title and subtitle
// (leaving room for the 10px source mark), and card padding when cards are on.
func moreRowHeightEstimate(k *look) float32 {
	h := k.cover + 8 + 1.25*k.bodySize() + 2 + max(1.25*k.smallSize(), 10)
	if pad := k.cardPad(); pad > 0 {
		h += 2*pad + 4
	}
	return h
}

// moreGrid shows items, of the shelf keyed key, as tiles in a grid of as
// many columns as the pane has room for, building only the rows near the view
// (nearRows) and leaving spacer boxes for the omitted rows; tracks are the
// shelf's, which play in order.
func (s *shell) moreGrid(key string, items []media.Item, tracks []media.Track) {
	c := ui.Current()
	if len(items) == 0 {
		return
	}
	k := &s.lk
	avail := max(s.paneWidth()-2*k.gutter, k.tileWidth())
	tile := k.tileWidth()
	cols := max(int((avail+k.gap)/(tile+k.gap)), 1)
	gapX := k.gap
	if cols > 1 && len(items) >= cols {
		extra := (avail - float32(cols)*tile - float32(cols-1)*k.gap) / float32(cols-1)
		gapX += min(max(extra, 0), k.gap)
	}
	gapY := k.gap * 1.25
	width := float32(cols)*tile + float32(cols-1)*gapX
	rows := (len(items) + cols - 1) / cols

	m := &s.shelfMore
	rk := moreRowKey{cover: k.cover, gap: k.gap, scale: k.scale, cards: k.cards, body: k.body, headings: k.headings}
	if m.rowKey != rk {
		m.rowKey, m.rowHeight = rk, 0
	}
	measured := m.rowHeight > 0
	rowH := m.rowHeight
	if !measured {
		rowH = moreRowHeightEstimate(k)
	}
	step := rowH + gapY

	gridKey := "more-grid " + s.pagePath + " " + key
	// TODO(mygo 1.0): .MaxWidth(width) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	grid := ui.Column().Key(key + "-grid").Style(style.MaxWidth(width))
	// Before its first layout, grid.Bounds() is empty; nearRows starts at the
	// top and another frame applies the true position and measured row height.
	if grid.Bounds() == (ui.Rect{}) {
		// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
		c.Invalidate()
	}
	from, to := s.nearRows(gridKey, grid, rows, step)
	grid.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if from == to {
			// TODO(mygo 1.0): .Height(float32(rows)*step - gapY) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Key(key + "-space").Style(style.Height(float32(rows)*step - gapY))
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if from > 0 {
			// TODO(mygo 1.0): .Height(float32(from) * step) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Key(key + "-top").Style(style.Height(float32(from) * step))
		}
		var maxH float32
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for r := from; r < to; r++ {
			// TODO(mygo 1.0): .Gap(gapX) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			rowEl := ui.Row().Key(key+"-row-"+count(r)).Style(style.Gap(gapX), style.Align(style.Start))
			if measured {
				// TODO(mygo 1.0): .MinHeight is an attribute now: put s.MinHeight(…) in the element's Style, given a signal or a function of the state
				rowEl.MinHeight(rowH)
			}
			if r < to-1 {
				// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
				rowEl.Margin(0, 0, gapY)
			}
			if h := rowEl.LayoutBounds().H; h > maxH {
				maxH = h
			}
			start := r * cols
			end := min(start+cols, len(items))
			rowEl.Children(func() {
				for i := start; i < end; i++ {
					moreGridTile(s, key+"-"+count(i), items[i], tracks)
				}
			})
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if to < rows {
			// TODO(mygo 1.0): .Height(float32(rows-to) * step) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Key(key + "-bot").Style(style.Height(float32(rows-to) * step))
		}
		if maxH > 0 && (!measured || maxH > m.rowHeight+0.5) {
			m.rowHeight = maxH
			c.Invalidate()
		}
	})
}

// appendTracks appends the tracks among items to tracks.
func appendTracks(tracks []media.Track, items []media.Item) []media.Track {
	for _, it := range items {
		if it.Track != nil {
			tracks = append(tracks, *it.Track)
		}
	}
	return tracks
}
