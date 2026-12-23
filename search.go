package main

import (
	"context"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

var (
	searchPivots = []string{"all", "songs", "videos", "albums", "artists", "playlists", "podcasts"}
	// searchScopes are the services a search covers, by their names: the
	// product names stay as they are, and searchScopeLabels translates "all
	// music", the first: Spotify, YouTube Music and this computer's music;
	// and "Your library", the last: only what the user keeps.
	searchScopes = []string{"all music", "Spotify", "YouTube Music", "YouTube", "Your library"}
)

// searchPivotLabels are the names of searchPivots, in the language the app
// shows.
func searchPivotLabels() []string {
	return []string{
		locales.SearchPivotAll(), locales.SearchPivotSongs(), locales.SearchPivotVideos(), locales.SearchPivotAlbums(),
		locales.SearchPivotArtists(), locales.SearchPivotPlaylists(), locales.SearchPivotPodcasts(),
	}
}

// searchScopeLabels are the names of searchScopes, in the language the app
// shows.
func searchScopeLabels() []string {
	labels := slices.Clone(searchScopes)
	labels[0] = locales.SearchScopeAllMusic()
	labels[libraryScope] = locales.SearchScopeLibrary()
	return labels
}

// youtubeScope is the index of YouTube's own search in searchScopes: the
// website's videos, which YouTube Music doesn't list.
const youtubeScope = 3

// interleave alternates the items of two lists, so both services lead.
func interleave[T any](a, b []T) []T {
	out := make([]T, 0, len(a)+len(b))
	for i := 0; i < max(len(a), len(b)); i++ {
		if i < len(a) {
			out = append(out, a[i])
		}
		if i < len(b) {
			out = append(out, b[i])
		}
	}
	return out
}

// mergeResults are the results of the services of scope: 0 both, 1
// Spotify, 2 YouTube Music. YouTube's own search is asked apart, by
// youtubeResults.
func mergeResults(r app.SearchResponse, scope int) media.SearchResults {
	switch scope {
	case 1:
		return r.Spotify
	case 2:
		return r.YouTube
	}
	return media.SearchResults{
		Tracks:    interleave(r.Spotify.Tracks, r.YouTube.Tracks),
		Videos:    interleave(r.Spotify.Videos, r.YouTube.Videos),
		Albums:    interleave(r.Spotify.Albums, r.YouTube.Albums),
		Artists:   interleave(r.Spotify.Artists, r.YouTube.Artists),
		Playlists: interleave(r.Spotify.Playlists, r.YouTube.Playlists),
	}
}

// searchPage searches both services at once, with the query as the page's
// word; with nothing to search, it shows the recent searches.
func (s *shell) searchPage(q string) {
	q = strings.TrimSpace(q)
	k := &s.lk
	s.pageScroll(func() {
		if q == "" {
			s.recentSearches()
			return
		}
		// A scope of a service turned off (#951) goes back to all music.
		scopes := s.searchScopesShown()
		if scopes[s.searchScope] == "" {
			s.searchScope = 0
		}
		// Your library asks no service: it searches an index in memory.
		if s.searchScope == libraryScope {
			s.librarySearch(q, scopes)
			return
		}
		res := fetch(s, "search:"+q, func(ctx context.Context) (app.SearchResponse, error) { return s.svc.Catalog.Search(ctx, q) })
		var counts []int
		if res.done && res.err == nil && s.searchScope != youtubeScope {
			r := s.shownResults(mergeResults(res.value, s.searchScope))
			// An album counts once, however many versions it has.
			albums := len(s.albumGroups("album", r.Albums))
			counts = []int{-1, len(r.Tracks), len(r.Videos), albums, len(r.Artists), len(r.Playlists), s.podcastCount(q)}
		}
		// YouTube's own search lists videos only, so it has no pivots.
		pivots, pivotSel := searchPivotLabels(), &s.searchPivot
		if s.searchScope == youtubeScope {
			pivots, pivotSel = nil, nil
		}
		s.pageHeaderCounts(q, pivots, counts, pivotSel)
		// YouTube's own search lists videos, so it orders them as the Videos pivot does.
		sortPivot := searchPivots[s.searchPivot]
		if s.searchScope == youtubeScope {
			sortPivot = "videos"
		}
		order := sortBestMatch
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Row().Margin(0, 0, 24).Style(style.Wrap(true), style.GapX(16), style.GapY(12), style.Align(style.Center)).Children(func() {
			if shown := len(slices.DeleteFunc(slices.Clone(scopes), func(l string) bool { return l == "" })); shown > 1 {
				s.segmented("scope", locales.SearchServices(), &s.searchScope, scopes...)
			}
			order = s.sortSelect(q, sortPivot, s.searchScope)
		})
		if s.searchScope == youtubeScope {
			s.youtubeResults(q, order)
			return
		}
		if s.searchScope == 0 {
			s.computerResults(q, searchPivots[s.searchPivot])
			s.serverResults(q, searchPivots[s.searchPivot])
			s.musicSourceResults(q, searchPivots[s.searchPivot])
		}
		switch {
		case !res.done:
			s.loading()
			return
		case res.err != nil:
			s.problem(res.err, func() { s.forget("search:" + q) })
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !res.value.SpotifySignedIn && s.set.SpotifyOn && s.searchScope != 2 && s.searchScope != youtubeScope {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			ui.RichText(func() {
				inlineMessage(locales.SearchYouTubeOnly(mark(0, locales.SearchSignInSpotify())), func(text string) {
					s.linkOf(text, "/settings/accounts")
				})
			}).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted)).Margin(0, 0, 16)
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(res.value.Errors) > 0 {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			ui.Text(strings.Join(res.value.Errors, " · ")).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger)).Margin(0, 0, 16)
		}
		r := s.shownResults(mergeResults(res.value, s.searchScope))
		if order == sortMostPlayed {
			r = playedResults(res.value, s.searchScope, s.shownResults)
			if s.searchScope == 0 && res.value.SpotifySignedIn {
				s.sortNote()
			}
		}
		pivot := searchPivots[s.searchPivot]
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if pivot == "all" || pivot == "songs" {
			tracks := r.Tracks
			if pivot == "all" {
				s.sectionTitle(locales.SearchSongs())
				tracks = tracks[:min(len(tracks), 10)]
			}
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			ui.Column().Margin(0, 0, 48).Children(func() {
				s.trackList("results", tracks, trackListOptions{art: true, album: true, plays: true, empty: locales.SearchNoSongs()})
			})
		}
		// Videos are YouTube's own, as DJ sets and live recordings, which
		// aren't songs of YouTube Music's catalog: All shows the first few,
		// and the Videos pivot every one.
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if (pivot == "all" && len(r.Videos) > 0) || pivot == "videos" {
			videos := r.Videos
			if pivot == "all" {
				s.sectionTitle(locales.SearchVideos())
				videos = videos[:min(len(videos), 5)]
			}
			empty := locales.SearchNoVideos()
			if s.searchScope == 1 {
				empty = locales.SearchOnlyYouTubeVideos()
			}
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			ui.Column().Margin(0, 0, 48).Children(func() {
				s.trackList("video-results", videos, trackListOptions{art: true, plays: true, empty: empty})
			})
		}
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch pivot {
		case "all":
			if len(r.Artists) > 0 {
				s.shelf("artists", locales.SearchArtists(), func() {
					for i, a := range r.Artists {
						s.artistTile("artist-"+count(i), a)
					}
				})
			}
			if len(r.Albums) > 0 {
				s.shelf("albums", locales.SearchAlbums(), func() { s.albumTiles("album", r.Albums) })
			}
			if len(r.Playlists) > 0 {
				s.shelf("playlists", locales.SearchPlaylists(), func() {
					for i, p := range r.Playlists {
						s.playlistTile("playlist-"+count(i), p)
					}
				})
			}
		case "albums":
			s.tileWrap(func() {
				if s.searchSort.albums == sortNewest {
					s.newestAlbumTiles("album", r.Albums)
					return
				}
				s.albumTiles("album", r.Albums)
			})
		case "artists":
			s.tileWrap(func() {
				for i, a := range r.Artists {
					s.artistTile("artist-"+count(i), a)
				}
			})
		case "playlists":
			// Spotify's search lists the playlists of others too, whose
			// tracks it shows apps none of: they're left out (#530).
			if s.searchScope == 1 && res.value.SpotifySignedIn {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
				ui.Text(locales.SearchSpotifyPlaylists()).
					Style(style.FontSize(k.smallSize()), style.TextColor(k.muted)).Margin(0, 0, 16)
			}
			s.tileWrap(func() {
				for i, p := range r.Playlists {
					s.playlistTile("playlist-"+count(i), p)
				}
			})
		case "podcasts":
			s.podcastSearch(q)
		}
	})
}

// youtubeResults shows what YouTube's own search found: videos only, in
// the order it ranks them. It is asked apart from the music catalog's
// search, so that a slow or blocked youtube.com never holds that one up.
func (s *shell) youtubeResults(q, order string) {
	res := fetch(s, "searchweb:"+q, func(ctx context.Context) (media.SearchResults, error) {
		return s.svc.Catalog.SearchYouTube(ctx, q)
	})
	switch {
	case !res.done:
		s.loading()
		return
	case res.err != nil:
		s.problem(res.err, func() { s.forget("searchweb:" + q) })
		return
	}
	videos := s.shownResults(res.value).Videos
	if order == sortMostPlayed {
		videos = sortTracks(videos)
	}
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Column().Margin(0, 0, 48).Children(func() {
		s.trackList("youtube-results", videos, trackListOptions{art: true, plays: true, empty: locales.SearchNoVideos()})
	})
}

// tileWrap lays artwork tiles in rows that wrap.
func (s *shell) tileWrap(tiles func()) {
	// TODO(mygo 1.0): .GapX(s.lk.gap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.GapX(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .GapY(1.5 * s.lk.gap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.GapY(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Wrap(true), style.GapX(s.lk.gap), style.GapY(1.5*s.lk.gap), style.Align(style.Start)).Children(tiles)
}

// recentSearches invites a search, and lists the recent ones.
func (s *shell) recentSearches() {
	k := &s.lk
	s.pageHeader(locales.SearchTitle(), nil, nil)
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Column().Style(style.Gap(16)).Margin(0, 0, 48).Children(func() {
		// TODO(mygo 1.0): .FontSize(k.bigSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.displayWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(k.words(locales.SearchFindAnything())).Style(style.FontSize(k.bigSize()), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.TextColor(k.accent))
		// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.SearchIntro()).
			Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())), style.MaxWidth(640))
		s.button("start-typing", locales.SearchStartTyping(), true).OnClick(func() {
			s.searchBox.Focus()
		})
	})
	searches := s.svc.Collection.Searches()
	if len(searches) == 0 {
		return
	}
	ui.Row().Style(style.Justify(style.SpaceBetween)).Children(func() {
		ui.Column().Style(style.Grow(1)).Children(func() { s.sectionTitle(locales.SearchRecent()) })
	})
	ui.Row().Style(style.Wrap(true), style.Gap(8)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i, q := range searches {
			// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): .Radius(k.round(34)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			chip := s.buttonBase().Style(style.Height(34), style.Padding(0, 14, 0, 14), style.Radius(k.round(34)), style.Cursor(style.CursorPointer)).Label(q)
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			switch {
			case k.tonal && chip.Hovered():
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				chip.Background(k.surface3)
			case k.tonal:
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				chip.Background(k.surface2)
			case chip.Hovered():
				// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				chip.Background(k.hover).Border(2, k.outline)
			default:
				// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
				chip.Border(2, k.outline)
			}
			// TODO(mygo 1.0): this handler changes s.query, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			chip.OnClick(func() {
				s.query = q
				s.navigate(searchPath(q))
			})
			chip.Children(func() {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(q).Style(style.FontSize(k.smallSize()), style.SingleLine(true))
			})
		}
	})
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	clear := s.buttonBase().Margin(16, 0, 0).Style(style.AlignSelf(style.Start), style.Cursor(style.CursorPointer)).Label(locales.SearchClearRecent())
	// TODO(mygo 1.0): this handler changes s.notes, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	clear.OnClick(func() {
		if err := s.svc.Collection.ClearSearches(); err != nil {
			s.notes = append(s.notes, noticeOf(err))
		}
	})
	clear.Children(func() {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.SearchClear()).Style(style.FontSize(k.smallSize()), style.TextColor(k.accent))
	})
}
