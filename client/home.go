package main

import (
	"context"
	"slices"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/style"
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
func (s *shell) homePage() {
	k := &s.lk
	s.pageScroll(func() {
		s.homeHead()
		s.island(func() {
			// Made again as the settings, what plays and the music on this
			// computer change.
			s.prefs.Get()
			s.curEntry.Get()
			s.localVer.Get()
			if s.homeEditing().Get() {
				s.homeEditor()
				return
			}
			filters := s.homeFiltersShown()
			pick := s.homePivot()
			pivot := pick.Get()
			if pivot < 0 || pivot >= len(filters) {
				pivot = 0
				ui.Current().Post(func() { pick.Set(0) })
			}
			s.homeFilter = filters[pivot]
			s.toolProblems()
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
			ui.Row().Style(style.Justify(style.End)).Style(style.Margin(0, 0, 16)).Children(func() {
				s.button("home-edit", locales.HomeEditButton(), false).OnClick(func() {
					s.homeEditing().Set(true)
					s.pageScrolled().ScrollTo(0, 0)
				})
			})
			if !s.set.HideHomeTiles {
				s.tileGrid(func(columns int) {
					title, caption, label := locales.HomeStartHere(), k.words(locales.HomeStartCaption()), locales.HomeSearchMusic()
					var art []media.Image
					if last != nil {
						title, caption, label = locales.HomeJumpBack(), trackLine(*last), locales.HomePlayAgain(last.Title)
						art = last.Artwork
					}
					s.flatTile("tile-last", 0, tileLarge, columns, title, caption, label, icon("search"), art, func() {
						if last != nil {
							s.p.PlayTracks([]media.Track{*last}, 0)
						} else {
							s.navigate("/search")
						}
					})
					offer := accounts.done && !accounts.value.Spotify.SignedIn && s.set.SpotifyOn &&
						!s.set.HideSpotifyTile && (source == "" || source == media.SourceSpotify)
					span := tileWide
					if offer {
						span = tileSmall
						// Beside the two others, as tall as both; on a phone, a
						// row of its own (#1224).
						takes := tileTall
						if s.phone.on {
							takes = tileWide
						}
						wrap := ui.Box().Key("tile-spotify-wrap").Style(style.Columns(style.Repeat(1, style.Fr(1))), style.ColumnSpan(int16(min(takes.cols, columns))), style.RowSpan(int16(takes.rows)))
						if !s.phone.on {
							wrap.Style(style.MinHeight(150))
						}
						wrap.Children(func() {
							s.flatTile("tile-spotify", 3, tileSmall, columns, locales.HomeAddSpotify(), k.words(locales.HomeAddSpotifyCaption()), locales.HomeAddSpotify(), icon("plus"), nil, func() {
								s.navigate("/settings/accounts")
							})
							var dismiss ui.Element
							if k.cards {
								dismiss = s.iconButton("tile-spotify-hide", "close", locales.HomeEditHide(locales.HomeAddSpotify()), false, 14)
							} else {
								dismiss = s.buttonBase().Key("tile-spotify-hide").Style(style.Width(28), style.Height(28), style.Radius(k.round(28)), style.Cursor(style.CursorPointer),
									s.hover(style.Background(k.tileText.Alpha(0.18)))).Label(locales.HomeEditHide(locales.HomeAddSpotify())).Tooltip(locales.HomeEditHide(locales.HomeAddSpotify()))
								dismiss.Children(func() {
									ui.Icon(lineIcon("close")).Style(style.FontSize(14), style.TextColor(k.tileText))
								})
							}
							dismiss.Style(style.Position(style.Absolute), style.Top(8), style.InsetEnd(8))
							dismiss.OnClick(func() {
								s.set.HideSpotifyTile = true
								s.save()
								s.touch()
							})
						})
					}
					s.flatTile("tile-liked", 1, span, columns, locales.RailLikedSongs(), locales.HomeTrackCount(len(s.svc.Collection.Liked())), locales.RailLikedSongs(), solidIcons["heart"], nil, func() {
						s.navigate("/library/liked")
					})
					s.flatTile("tile-mixes", 2, span, columns, locales.RailYourMixes(), locales.HomeMixCount(len(s.svc.Collection.Playlists())), locales.RailYourMixes(), icon("queue"), nil, func() {
						s.navigate("/library/mixes")
					})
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
					shown += s.showHomeShelf(p.shelf, source)
				case !g.done:
					s.loading()
					return
				case g.added:
					// A shelf the user added that couldn't come says why where
					// it shows.
					key := g.key
					ui.Column().Key("home-added-" + key).Style(style.Margin(0, 0, k.sections())).Children(func() {
						s.sectionTitle(g.title)
						s.problem(g.err, func() { s.forget(key) })
					})
				default:
					key := g.key
					s.problem(g.err, func() { s.forget(key) })
					// Offline, the downloads still play, and the tracks of the
					// offline cache: they're offered once, under the first
					// service that failed.
					if !failed && !networkOnline(s) && (s.kept.Status().Tracks > 0 || len(s.cachedTracks()) > 0) {
						ui.Row().Style(style.Margin(16, 0, 0)).Children(func() {
							s.button("home-downloads", locales.HomeOpenDownloads(), true).OnClick(func() {
								s.navigate("/library/downloads")
							})
						})
					}
					failed = true
				}
			}
			if shown == 0 && !failed {
				switch source {
				case media.SourceSpotify:
					s.emptyLine(locales.HomeSpotifyEmpty())
				case media.SourceLocal:
					s.emptyLine(locales.HomeLocalEmpty())
				default:
					s.emptyLine(locales.HomeNothingYet())
				}
			}
		})
	})
	s.confirm("home-reset", s.homeResetting(), locales.HomeEditReset(),
		locales.HomeEditResetBody(), locales.HomeEditResetButton(), func() {
			s.set.HideHomeTiles = false
			s.set.HideSpotifyTile = false
			s.setHomeShelves(nil)
			ui.Current().Announce(locales.ArrangeResetDone(locales.RailHome()))
		})
}

// homeFiltersShown are the pivots of the services shown (#951), by their
// places in homeFilters. The pivot of one turned off since leaves for the
// first.
func (s *shell) homeFiltersShown() (shown []int) {
	for i, f := range homeFilters {
		if s.uses(f.source) {
			shown = append(shown, i)
		}
	}
	return shown
}

// homeHead is Home's title, with its filters under it unless the user edits
// the page. It is made apart from what Home fetches, and made again only as
// what it shows changes: on a phone the filters are a line that a finger
// scrolls across, and that goes on to the filter chosen, which an answer's
// remake would stop on the way (#1920).
func (s *shell) homeHead() {
	type head struct {
		title   string
		filters []string
	}
	pg := s.cur
	ui.DynamicOnFunc(func() head {
		s.prefs.Get()
		s.viewVer.Get()
		h := head{title: locales.HomeTitle()}
		if !s.homeEditing().Get() {
			for _, i := range s.homeFiltersShown() {
				h.filters = append(h.filters, homeFilters[i].label())
			}
		}
		return h
	}, func(h head) {
		row := chipsWrap
		if onPhone {
			row = chipsLine
		}
		s.inPage(s.partOf(pg), func() { s.pageHeaderOf(h.title, h.filters, nil, s.homePivot(), nil, row) })
	}, func(a, b head) bool { return a.title == b.title && slices.Equal(a.filters, b.filters) })
}

// showHomeShelf shows the shelf sh of Home, of the pivot of source, and
// returns how many items it shows.
func (s *shell) showHomeShelf(sh *homeShelf, source media.Source) int {
	if sh.build != nil {
		return sh.build(sh.ui, source)
	}
	s.itemShelf(sh.ui, sh.shelf)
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
// keeps where it scrolled for the top bar and the rows pinned under it
// (showPage), or, in capture mode, has it scrolled (act:scroll). The page shown may be pulled down past its top to refresh it,
// which opens a strip above its content (pullStrip): the content is keyed,
// so that what it holds keeps its state as the strip comes and goes.
func (s *shell) pageScroll(content func()) {
	page := ui.ScrollView().Style(style.Grow(1), style.MinWidth(0), style.MinHeight(0))
	track := s.showPage(page)
	s.scrollBack(track)
	page.TrackScroll(track)
	s.clearBars(page)
	page.Children(func() {
		if !onPhone {
			s.pullStrip()
		}
		col := ui.Column().Key("page-content").Style(style.Padding(0, s.lk.gutter, barFoot), s.pageRoom())
		s.takeContent(page, col)
		col.Children(content)
	})
	if onPhone {
		s.touchPull(page)
	} else {
		page.OnScroll(s.pullInput)
	}
}
