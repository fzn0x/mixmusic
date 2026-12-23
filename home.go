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
		if s.home.editing {
			s.pageHeader(locales.HomeTitle(), nil, nil)
			s.homeEditor()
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
		s.pageHeader(locales.HomeTitle(), labels, &pivot)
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
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Row().Style(style.Justify(style.End)).Margin(0, 0, 16).Children(func() {
			// TODO(mygo 1.0): this handler changes s.home.editing, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			s.button("home-edit", locales.HomeEditButton(), false).OnClick(func() {
				s.home.editing = true
				s.pageScrolled().Y = 0
			})
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !s.set.HideHomeTiles {
			s.tileGrid(func(columns int) {
				title, caption, label := locales.HomeStartHere(), k.words(locales.HomeStartCaption()), locales.HomeSearchMusic()
				var art []media.Image
				if last != nil {
					title, caption, label = locales.HomeJumpBack(), trackLine(*last), locales.HomePlayAgain(last.Title)
					art = last.Artwork
				}
				if s.flatTile("tile-last", 0, tileLarge, columns, title, caption, label, icon("search"), art) {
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
					wrap := ui.Box().Key("tile-spotify-wrap").Style(style.Columns(style.Repeat(1, style.Fr(1))), style.ColumnSpan(int16(tileTall.cols)), style.RowSpan(int16(tileTall.rows)), style.MinHeight(150))
					wrap.Children(func() {
						opened = s.flatTile("tile-spotify", 3, tileSmall, columns, locales.HomeAddSpotify(), k.words(locales.HomeAddSpotifyCaption()), locales.HomeAddSpotify(), icon("plus"), nil)
						var dismiss ui.Element
						if k.cards {
							dismiss = s.iconButton("tile-spotify-hide", "close", locales.HomeEditHide(locales.HomeAddSpotify()), false, 14)
						} else {
							// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
							// TODO(mygo 1.0): .Radius(k.round(28)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							dismiss = s.buttonBase().Style(style.Width(28), style.Height(28), style.Radius(k.round(28)), style.Cursor(style.CursorPointer)).Label(locales.HomeEditHide(locales.HomeAddSpotify())).Tooltip(locales.HomeEditHide(locales.HomeAddSpotify()))

							if hovers(dismiss) {
								// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
								dismiss.Background(k.tileText.Alpha(0.18))
							}
							dismiss.Children(func() {
								// TODO(mygo 1.0): .TextColor(k.tileText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Icon(lineIcon("close")).Style(style.FontSize(14), style.TextColor(k.tileText))
							})
						}
						// TODO(mygo 1.0): .End is an attribute now: put s.InsetEnd(…) in the element's Style, given a signal or a function of the state
						// TODO(mygo 1.0): .Top is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
						// TODO(mygo 1.0): .Absolute is an attribute now: put s.Position(s.Absolute) in the element's Style, given a signal or a function of the state
						dismiss.Absolute().Top(8).End(8)
						// TODO(mygo 1.0): this handler changes dismissed, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
						dismiss.OnClick(func() {
							dismissed = true
						})
					})
					switch {
					case dismissed:
						s.set.HideSpotifyTile = true
						s.save()
					case opened:
						s.navigate("/settings/accounts")
					}
				}
				if s.flatTile("tile-liked", 1, span, columns, locales.RailLikedSongs(), locales.HomeTrackCount(len(s.svc.Collection.Liked())), locales.RailLikedSongs(), solidIcons["heart"], nil) {
					s.navigate("/library/liked")
				}
				if s.flatTile("tile-mixes", 2, span, columns, locales.RailYourMixes(), locales.HomeMixCount(len(s.svc.Collection.Playlists())), locales.RailYourMixes(), icon("queue"), nil) {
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
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
				// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
				ui.Column().Key("home-added-"+key).Margin(0, 0, k.sections()).Children(func() {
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
					// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
					ui.Row().Margin(16, 0, 0).Children(func() {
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
// the router shows keeps where it scrolled for the top bar and the rows
// pinned under it (showPage), or, in capture mode, has it scrolled
// (act:scroll): not the one it leaves, which shows beside it while it
// slides in. The page shown may be pulled down past its top to refresh it,
// which opens a strip above its content (pullStrip): the content is keyed,
// so that what it holds keeps its state as the strip comes and goes.
func (s *shell) pageScroll(content func()) {
	page := ui.ScrollView().Style(style.Grow(1), style.MinWidth(0), style.MinHeight(0))
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	var track *ui.ScrollState
	if s.pagePath == s.router.Path() && !s.here.built {
		track = s.showPage(page)
		s.scrollBack(track)
	}
	page.Children(func() {
		if track != nil && !onPhone {
			s.pullStrip()
		}
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		col := ui.Column().Key("page-content").Padding(0, s.lk.gutter, 64)
		if track != nil {
			s.takeContent(page, col)
		}
		col.Children(content)
		if track != nil && s.here.room > 0 {
			// TODO(mygo 1.0): .MinHeight is an attribute now: put s.MinHeight(…) in the element's Style, given a signal or a function of the state
			col.MinHeight(s.here.room)
		}
	})
	// Once the content took where the page is: it may have moved it.
	switch {
	case track != nil && onPhone:
		page.TrackScroll(track)
		s.touchPull(page)
	case track != nil:
		// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
		page.TrackScroll(track).HandleInput(s.pullInput)
	}
}
