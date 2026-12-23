package main

// A shelf that holds more than it shows opens the rest in place, where it
// is, rather than on a page of its own: a shelf of YouTube Music whose
// header has a More button that opens a page (media.Shelf.MoreID), and the
// user's own Recently played once they played more than it shows. Its More
// button turns it into all it holds, and "less" back into its row.

import (
	"context"
	"strings"
	"time"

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

// shelfMoreState is which shelves show all they hold, by page and shelf,
// as shelfScroll is: expanded are those opened in place, and showAll those
// of them that show past moreInitialCap. recent are the tracks played last
// that Recently played shows once opened, of the library at recentVersion,
// once recentBuilt. reveal is the shelf, by page and key as shelfWith keeps
// its place, that the less under its grid turned back into its row, whose
// header comes back into view as it is built (#1372). focus is the button,
// by page and key too, that takes the focus a button of the shelf left as
// it went with what it did, as the less that turns the shelf back into its
// row, once it's built (focusTo): else Tab and a TV remote's arrows would
// start over from the window's first control.
type shelfMoreState struct {
	expanded map[string]bool
	showAll  map[string]bool
	reveal   string
	focus    string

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
	at, path := s.shelfMoreAt(key, sh), s.pagePath
	return func() {
		if links != nil {
			links()
		}
		b := s.focusTo(key+"-more", s.moreButtonOf(key+"-more", locales.ShelfMore(), shelfActionLabel(sh.Title, locales.ShelfMoreLabel, locales.ShelfMore())))
		b.OnClick(func() {
			if pid, ok := morePlaylistID(sh); ok {
				s.navigate(playlistPath(media.ID(media.SourceYouTube, pid)))
				return
			}
			s.shelfMore.open(at)
			s.passFocus(b, path, key+"-less")
			s.touch()
		})
	}
}

// moreButton is a compact 32px pill button displaying text (such as More,
// less, Open, or show all) with accessible name label so it aligns evenly
// beside the 32px shelf header icons instead of towering over them; it runs
// onClick when clicked.
func (s *shell) moreButton(key, text, label string, onClick func()) {
	s.moreButtonOf(key, text, label).OnClick(onClick)
}

// moreButtonOf is moreButton's button, for what asks more of it than a
// click, as its focus.
func (s *shell) moreButtonOf(key, text, label string) ui.Element {
	k := &s.lk
	shown := k.sentence(k.words(text))
	b := s.buttonBase().Key(key).Style(style.Height(32), style.Padding(0, 14, 0, 14), style.Radius(k.round(32)), style.Cursor(style.CursorPointer), s.pressLook(0.95, 0.97)).Label(label)
	ink := k.text
	switch {
	case k.tonal:
		ink = k.tonalInk
		b.Style(style.Background(k.tonalFill), style.Hover(style.Background(k.tonalFill.Mix(k.tonalInk, 0.1))), style.Pressed(style.Background(k.tonalFill.Mix(k.tonalInk, 0.18))))
	case !k.cards:
		b.Style(style.BorderWidth(2), style.BorderColor(k.outline), style.Hover(style.Background(k.hover)),
			style.Pressed(style.Background(k.text), style.BorderColor(k.text), style.TextColor(k.bg)))
	default:
		b.Style(style.Background(k.surface2), style.BorderWidth(1), style.BorderColor(k.border),
			style.Hover(style.Background(k.surface3), style.BorderColor(k.outline)), style.Pressed(style.Background(k.press), style.BorderColor(k.border)))
	}
	b.Style(style.TextColor(ink))
	b.Children(func() {
		t := ui.Text(shown).Style(style.FontSize(k.smallSize()), style.NoWrap(true), style.NoShrink(true))
		k.labelWeight(t)
	})
	return b
}

// lessShuts turns the shelf at, keyed key, back into its row when less, a
// less button of its, is clicked, and gives its More the focus when less
// had it (#1372); then runs then, if set. path is the page's.
func (s *shell) lessShuts(path, key, at string, less ui.Element, then func()) {
	less.OnClick(func() {
		s.shelfMore.shut(at)
		s.passFocus(less, path, key+"-more")
		if then != nil {
			then()
		}
		s.touch()
	})
}

// passFocus has the button keyed to, of the page path, take the focus from
// b, a button of a shelf that goes with what it did, when b has it from the
// keyboard or a TV remote, which shows its ring (#1372). A click focuses
// the button it presses too, with no ring: what it opens shows where the
// pointer is, and the view stays.
func (s *shell) passFocus(b ui.Element, path, to string) {
	if b.FocusVisible() {
		s.focusSoon(path + " " + to)
	}
}

// focusSoon has the button mark names, by page and key, take the focus as
// it's built: at once, or not at all, as when the page changed or the
// shelves' keys did, so that it never takes the focus later, unasked.
func (s *shell) focusSoon(mark string) {
	s.shelfMore.focus = mark
	ui.Current().After(focusWait, func() {
		if s.shelfMore.focus == mark {
			s.shelfMore.focus = ""
		}
	})
}

// focusWait is how long a focus mark waits for its button.
const focusWait = 100 * time.Millisecond

// focusTo gives b, the button keyed key, the focus that passFocus passed
// it, as options say, and returns it.
func (s *shell) focusTo(key string, b ui.Element, options ...ui.FocusOptions) ui.Element {
	if s.shelfMore.focus == s.pagePath+" "+key {
		s.shelfMore.focus = ""
		b.AutoFocus(options...)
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
	at, path := s.shelfMoreAt(key, sh), s.pagePath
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
			if len(tracks) > 1 {
				s.iconButton(key+"-shuffle", "shuffle", locales.TilesShuffle(sh.Title), false, 16).OnClick(func() {
					s.shuffled(tracks)
				})
			}
		}
		if sh.MorePageType == morePageArtist {
			s.moreButton(key+"-open", locales.TilesOpen(), locales.TilesOpen(), func() {
				s.navigate(artistPath(media.ID(media.SourceYouTube, sh.MoreID)))
			})
		}
		s.lessShuts(path, key, at, s.focusTo(key+"-less", s.moreButtonOf(key+"-less", locales.ShelfLess(), lessLabel)), nil)
	}
	col := ui.Column().Key(key)
	if !several {
		col.Style(style.Margin(0, 0, k.sections())) // the last of several shelves leaves the room
	}
	col.Children(func() {
		s.sectionHead(sh.Title, links)
		switch {
		case waiting:
			// Keep the already-loaded items visible above the spinner so
			// clicking More never blanks out the shelf while fetching.
			s.moreGrid(key, items, tracks)
			ui.Column().Key(key + "-loading").Style(style.Margin(k.gap, 0, 0)).Children(func() { s.loading() })
		case several:
			// Each shelf of the page shows as a row of its own, set in
			// under the shelf's title, and opens nothing further.
			ui.Column().Key(key + "-subs").Style(style.PaddingStart(k.gap)).Children(func() {
				for i, sub := range whole {
					sub.MoreID, sub.MoreParams, sub.MorePageType = "", "", ""
					s.itemShelf(key+"-sub-"+count(i), sub)
				}
			})
		default:
			if failed != nil {
				ui.Column().Key(key + "-problem").Style(style.Margin(0, 0, k.gap)).Children(func() { s.problem(failed, retry) })
			}
			shown := items
			initialCap := max(moreInitialCap, len(sh.Items)+24)
			if len(shown) > initialCap && !s.shelfMore.showAll[at] {
				shown = shown[:initialCap]
			}
			s.moreGrid(key, shown, tracks)
			if len(shown) < len(items) || len(shown) > 12 {
				ui.Row().Style(style.Gap(8)).Style(style.Margin(k.gap, 0, 0)).Children(func() {
					if len(shown) < len(items) {
						all := s.moreButtonOf(key+"-all", locales.ShelfShowAll(), shelfActionLabel(sh.Title, locales.ShelfShowAllLabel, locales.ShelfShowAll()))
						all.OnClick(func() {
							s.shelfMore.all(at)
							// It goes, and the less beside it stays, under
							// the albums it shows, which it scrolls past
							// none of: they start where the view is.
							s.passFocus(all, path, key+"-less-bottom")
							s.touch()
						})
					}
					if len(shown) > 12 {
						// The row it turns into may be above the view,
						// which the grid held; it comes back into view
						// when it is.
						s.lessShuts(path, key, at, s.focusTo(key+"-less-bottom", s.moreButtonOf(key+"-less-bottom", locales.ShelfLess(), lessLabel), ui.FocusOptions{PreventScroll: true}),
							func() { s.shelfMore.reveal = path + " " + key })
					}
				})
			}
		}
	})
}

// moreGrid shows items, of the shelf keyed key, as tiles in a grid of as
// many columns as the pane has room for, made again as that number changes;
// tracks are the shelf's, which play in order. The rows far from the view
// build nothing (nearBuilds).
func (s *shell) moreGrid(key string, items []media.Item, tracks []media.Track) {
	if len(items) == 0 {
		return
	}
	k := &s.lk
	tile := k.tileWidth()
	avail := func() float32 { return max(s.paneWidth()-2*k.gutter, tile) }
	ui.DynamicOn(func() int { return max(int((avail()+k.gap)/(tile+k.gap)), 1) }, func(cols int) {
		// The tiles spread over the room that is left, by no more than a gap.
		gapX := func() float32 {
			if cols > 1 && len(items) >= cols {
				extra := (avail() - float32(cols)*tile - float32(cols-1)*k.gap) / float32(cols-1)
				return k.gap + min(max(extra, 0), k.gap)
			}
			return k.gap
		}
		gapY := k.gap * 1.25
		rows := (len(items) + cols - 1) / cols
		ui.Column().Key(key + "-grid").Style(style.MaxWidth(func() float32 { return float32(cols)*tile + float32(cols-1)*gapX() })).Children(func() {
			for r := range rows {
				rowEl := ui.Row().Key(key+"-row-"+count(r)).Style(style.Gap(gapX), style.Align(style.Start))
				if r < rows-1 {
					rowEl.Style(style.Margin(0, 0, gapY))
				}
				start := r * cols
				end := min(start+cols, len(items))
				s.nearBuildsAs(key+"-row-"+count(r), rowEl, k.tileHeight(), s.nearRooms.rowOf(k.tileHeight()), func() {
					for i := start; i < end; i++ {
						s.itemTile(key+"-"+count(i), items[i], tracks)
					}
				})
			}
		})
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
