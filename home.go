package main

import (
	"context"
	"slices"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// homeFilters are the home page's pivots, and the sources they keep.
var homeFilters = []struct {
	label  func() string
	source media.Source
}{{locales.HomeFilterEverything, ""}, {locales.HomeFilterYours, media.SourceLocal}, {func() string { return "Spotify" }, media.SourceSpotify}, {func() string { return "YouTube Music" }, media.SourceYouTube}}

// networkOnline tells whether the network answers, as last checked; tests
// answer for it.
var networkOnline = func(s *shell) bool { return s.svc.Downloads.Online() }

// homePage shows the user's own tiles, then the shelves of every service,
// in the order the user arranged them (homelayout.go), or, while they
// edit it, the list they arrange them in (homeedit.go).
func (s *shell) homePage(c *ui.Context) {
	k := &s.lk
	s.pageScroll(c, func() {
		if s.home.editing {
			s.pageHeader(c, locales.HomeTitle(), nil, nil)
			s.homeEditor(c)
			return
		}
		// The pivots of the services shown (#951), which a pivot of one
		// turned off since leaves for the first.
		var filters []int
		var labels []string
		for i, f := range homeFilters {
			if s.uses(f.source) {
				filters, labels = append(filters, i), append(labels, f.label())
			}
		}
		pivot := slices.Index(filters, s.homeFilter)
		if pivot < 0 {
			pivot, s.homeFilter = 0, 0
		}
		s.pageHeader(c, locales.HomeTitle(), labels, &pivot)
		s.homeFilter = filters[pivot]
		s.toolProblems(c)
		accounts := fetch(s, "accounts", func(ctx context.Context) (app.AccountsStatus, error) { return s.svc.Accounts.Status(ctx), nil })

		// The track played last, as the library has it now.
		var last *media.Track
		if recent := s.svc.Collection.History(1); len(recent) > 0 {
			last = &recent[0].Track
		} else if cur, ok := s.st.Current(); ok {
			last = &cur.Track
		}
		if last != nil && s.hides(*last) {
			last = nil // the settings hide it (explicit.go)
		}
		if s.set.Private.CoversPlays() {
			last = nil // a private session hides it (privatesession.go)
		}
		source := homeFilters[s.homeFilter].source
		ui.Row(c).Justify(ui.End).Margin(0, 0, 16).Children(func() {
			if s.button(c, "home-edit", locales.HomeEditButton(), false).Clicked() {
				s.home.editing = true
				s.pageScrolled().Y = 0
			}
		})
		if !s.set.HideHomeTiles {
			s.tileGrid(c, func(columns int) {
				title, caption, label := locales.HomeStartHere(), k.words(locales.HomeStartCaption()), locales.HomeSearchMusic()
				var art []media.Image
				if last != nil {
					title, caption, label = locales.HomeJumpBack(), trackLine(*last), locales.HomePlayAgain(last.Title)
					art = last.Artwork
				}
				if s.flatTile(c, "tile-last", 0, tileLarge, columns, title, caption, label, icon("search"), art) {
					if last != nil {
						s.p.PlayTracks([]media.Track{*last}, 0)
					} else {
						s.navigate("/search")
					}
				}
				offer := accounts.done && !accounts.value.Spotify.SignedIn && s.set.SpotifyOn &&
					!s.set.HideSpotifyTile && (source == "" || source == media.SourceSpotify)
				span := tileWide
				if offer {
					span = tileSmall
					var opened, dismissed bool
					wrap := ui.Grid(c.Key("tile-spotify-wrap")).Columns(1).ColumnSpan(tileTall.cols).RowSpan(tileTall.rows).MinHeight(150)
					wrap.Children(func() {
						opened = s.flatTile(c, "tile-spotify", 3, tileSmall, columns, locales.HomeAddSpotify(), k.words(locales.HomeAddSpotifyCaption()), locales.HomeAddSpotify(), icon("plus"), nil)
						var dismiss ui.Element
						if k.cards {
							dismiss = s.iconButton(c, "tile-spotify-hide", "close", locales.HomeEditHide(locales.HomeAddSpotify()), false, 14)
						} else {
							dismiss = s.buttonBase(c.Key("tile-spotify-hide")).Size(28, 28).Radius(k.round(28)).
								Label(locales.HomeEditHide(locales.HomeAddSpotify())).Tooltip(locales.HomeEditHide(locales.HomeAddSpotify())).
								Cursor(ui.CursorPointer)
							if hovers(c, dismiss) {
								dismiss.Background(k.tileText.Alpha(0.18))
							}
							dismiss.Children(func() { ui.Icon(c, lineIcon(c, "close")).FontSize(14).TextColor(k.tileText) })
						}
						dismiss.Absolute().Top(8).End(8)
						if dismiss.Clicked() {
							dismissed = true
						}
					})
					switch {
					case dismissed:
						s.set.HideSpotifyTile = true
						s.save()
					case opened:
						s.navigate("/settings/accounts")
					}
				}
				if s.flatTile(c, "tile-liked", 1, span, columns, locales.RailLikedSongs(), locales.HomeTrackCount(len(s.svc.Collection.Liked())), locales.RailLikedSongs(), solidIcons["heart"], nil) {
					s.navigate("/library/liked")
				}
				if s.flatTile(c, "tile-mixes", 2, span, columns, locales.RailYourMixes(), locales.HomeMixCount(len(s.svc.Collection.Playlists())), locales.RailYourMixes(), icon("queue"), nil) {
					s.navigate("/library/mixes")
				}
			})
		}
		// The user's own shelves show at once, then those of each service
		// once they came: one that still loads holds back those after it,
		// which would move once it came (homePlaces). Picked for you, which
		// comes later, keeps its place meanwhile (pickedShelf).
		layout := s.set.HomeShelves
		shown, failed := 0, false
		for _, p := range homePlaces(layout, s.homeGroups(layout), source) {
			g := p.group
			switch {
			case p.shelf != nil:
				shown += s.showHomeShelf(c, p.shelf, source)
			case !g.done:
				s.loading(c)
				return
			case g.added:
				// A shelf the user added that couldn't come says why where
				// it shows.
				key := g.key
				ui.Column(c.Key("home-added-"+key)).Margin(0, 0, k.sections()).Children(func() {
					s.sectionTitle(c, g.title)
					s.problem(c, g.err, func() { s.forget(key) })
				})
			default:
				key := g.key
				s.problem(c, g.err, func() { s.forget(key) })
				// Offline, the downloads still play, and the tracks of the
				// offline cache: they're offered once, under the first
				// service that failed.
				if !failed && !networkOnline(s) && (s.kept.Status().Tracks > 0 || len(s.cachedTracks()) > 0) {
					ui.Row(c).Margin(16, 0, 0).Children(func() {
						if s.button(c, "home-downloads", locales.HomeOpenDownloads(), true).Clicked() {
							s.navigate("/library/downloads")
						}
					})
				}
				failed = true
			}
		}
		if shown == 0 && !failed {
			switch source {
			case media.SourceSpotify:
				s.emptyLine(c, locales.HomeSpotifyEmpty())
			case media.SourceLocal:
				s.emptyLine(c, locales.HomeLocalEmpty())
			default:
				s.emptyLine(c, locales.HomeNothingYet())
			}
		}
	})
}

// showHomeShelf shows the shelf sh of Home, of the pivot of source, and
// returns how many items it shows.
func (s *shell) showHomeShelf(c *ui.Context, sh *homeShelf, source media.Source) int {
	if sh.build != nil {
		return sh.build(c, sh.ui, source)
	}
	s.itemShelf(c, sh.ui, sh.shelf)
	return len(sh.shelf.Items)
}

// localShelves are the home page's shelves of what the user played and
// made, built again only once the library, or the language, changed, or a
// private session started or ended, which hides Recently played.
func (s *shell) localShelves() []media.Shelf {
	v, l, p := s.svc.Collection.Version(), i18n.Locale(), s.set.Private.CoversPlays()
	if !s.localBuilt || v != s.localVersion || l != s.localLocale || p != s.localPrivate {
		s.local, s.localVersion, s.localLocale, s.localPrivate, s.localBuilt = s.svc.Catalog.LocalShelves(), v, l, p, true
	}
	return s.local
}

// pageScroll is a page that scrolls, inside the pane's gutter. The page
// the router shows keeps where it scrolled for the top bar and the rows
// pinned under it (showPage), or, in capture mode, has it scrolled
// (act:scroll): not the one it leaves, which shows beside it while it
// slides in. The page shown may be pulled down past its top to refresh it,
// which opens a strip above its content (pullStrip): the content is keyed,
// so that what it holds keeps its state as the strip comes and goes.
func (s *shell) pageScroll(c *ui.Context, content func()) {
	page := ui.Scroll(c).Grow(1).MinWidth(0).MinHeight(0)
	var track *ui.ScrollState
	if s.pagePath == s.router.Path() && !s.here.built {
		track = s.showPage(page)
		s.scrollBack(c, track)
	}
	page.Children(func() {
		if track != nil && !onPhone {
			s.pullStrip(c)
		}
		col := ui.Column(c.Key("page-content")).Padding(0, s.lk.gutter, 64)
		if track != nil {
			s.takeContent(page, col)
		}
		col.Children(content)
		if track != nil && s.here.room > 0 {
			col.MinHeight(s.here.room)
		}
	})
	// Once the content took where the page is: it may have moved it.
	switch {
	case track != nil && onPhone:
		page.TrackScroll(track)
		s.touchPull(page)
	case track != nil:
		page.TrackScroll(track).HandleInput(s.pullInput)
	}
}
