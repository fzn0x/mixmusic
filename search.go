package main

import (
	"context"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/youtube"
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
	k := &s.lk
	// The page is one for every search: it follows the query of the one
	// shown.
	cur := ui.NewSignal(strings.TrimSpace(q))
	type at struct {
		on bool
		q  string
	}
	ui.Watch(func() at {
		if s.router.Path() != "/search" {
			return at{}
		}
		return at{true, strings.TrimSpace(s.router.Query("q"))}
	}, func(v, _ at) {
		if v.on {
			cur.Set(v.q)
		}
	})
	// Moods that couldn't load, as with no signal, are asked for again as a
	// phone's Search opens (phoneSearch).
	if l, ok := s.loads["moods"].(*loaded[[]youtube.MoodGroup]); ok && s.phone.on && l.done && l.err != nil {
		ui.Current().Post(func() { s.forget("moods") })
	}
	scope, pivotSig := s.searchScopeOf(), s.searchPivotOf()
	s.pageScroll(func() {
		s.island(func() {
			q := cur.Get()
			s.prefs.Get()
			if q == "" {
				s.recentSearches()
				return
			}
			defer s.notesFound(q)()
			// A scope of a service turned off (#951) goes back to all music.
			scopes := s.searchScopesShown()
			at := scope.Get()
			if at < 0 || at >= len(scopes) || scopes[at] == "" {
				at = 0
				ui.Current().Post(func() { scope.Set(0) })
			}
			s.searchScope = at
			// Your library asks no service: it searches an index in memory.
			if at == libraryScope {
				s.librarySearch(q, scopes)
				return
			}
			res := fetch(s, "search:"+q, func(ctx context.Context) (app.SearchResponse, error) { return s.svc.Catalog.Search(ctx, q) })
			var counts []int
			if res.done && res.err == nil && at != youtubeScope {
				r := s.shownResults(mergeResults(res.value, at))
				// An album counts once, however many versions it has.
				albums := len(s.albumGroups("album", r.Albums))
				counts = []int{-1, len(r.Tracks), len(r.Videos), albums, len(r.Artists), len(r.Playlists), s.podcastCount(q)}
			}
			// YouTube's own search lists videos only, so it has no pivots.
			pivots, pivotSel := searchPivotLabels(), pivotSig
			if at == youtubeScope {
				pivots, pivotSel = nil, nil
			}
			s.pageHeaderCounts(q, pivots, counts, pivotSel)
			// YouTube's own search lists videos, so it orders them as the Videos pivot does.
			pivot := searchPivots[max(min(pivotSig.Get(), len(searchPivots)-1), 0)]
			sortPivot := pivot
			if at == youtubeScope {
				sortPivot = "videos"
			}
			order := sortBestMatch
			ui.Row().Style(style.Margin(0, 0, 24)).Style(style.Wrap(true), style.GapX(16), style.GapY(12), style.Align(style.Center)).Children(func() {
				if shown := len(slices.DeleteFunc(slices.Clone(scopes), func(l string) bool { return l == "" })); shown > 1 {
					s.segmented("scope", locales.SearchServices(), scope, func() { s.searchScope = scope.Peek() }, scopes...)
				}
				order = s.sortSelect(q, sortPivot, at)
			})
			if at == youtubeScope {
				s.youtubeResults(q, order)
				return
			}
			if at == 0 {
				s.computerResults(q, pivot)
				s.serverResults(q, pivot)
				s.musicSourceResults(q, pivot)
			}
			switch {
			case !res.done:
				s.loading()
				return
			case res.err != nil:
				s.problem(res.err, func() { s.forget("search:" + q) })
				return
			}
			if !res.value.SpotifySignedIn && s.set.SpotifyOn && at != 2 && at != youtubeScope {
				s.linkedText(func() {
					inlineMessage(locales.SearchYouTubeOnly(mark(0, locales.SearchSignInSpotify())), func(text string) {
						s.linkOf(text, "/settings/accounts")
					})
				}).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted)).Style(style.Margin(0, 0, 16))
			}
			if len(res.value.Errors) > 0 {
				s.alertText(strings.Join(res.value.Errors, " · ")).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger)).Style(style.Margin(0, 0, 16))
			}
			r := s.shownResults(mergeResults(res.value, at))
			if order == sortMostPlayed {
				played, counted := res.value, false
				// The website's session has counts, for Spotify's songs alone.
				if at == 0 && s.accounts().Spotify.WebSession && (pivot == "all" || pivot == "songs") {
					var asked bool
					played.Spotify.Tracks, asked = s.withSpotifyPlays(q, played.Spotify.Tracks)
					counted = !asked || anyPlays(played.Spotify.Tracks)
				}
				r = playedResults(played, at, s.shownResults)
				if at == 0 && res.value.SpotifySignedIn && !counted {
					s.sortNote()
				}
			}
			if pivot == "all" || pivot == "songs" {
				tracks := r.Tracks
				if pivot == "all" {
					s.sectionTitle(locales.SearchSongs())
					tracks = tracks[:min(len(tracks), 10)]
				}
				if order != sortMostPlayed {
					tracks, _ = s.withSpotifyPlays(q, tracks)
				}
				ui.Column().Style(style.Margin(0, 0, 48)).Children(func() {
					s.trackList("results", tracks, trackListOptions{art: true, album: true, plays: true, name: locales.SearchSongs(), empty: locales.SearchNoSongs()})
				})
			}
			// Videos are YouTube's own, as DJ sets and live recordings, which
			// aren't songs of YouTube Music's catalog: All shows the first few,
			// and the Videos pivot every one.
			if (pivot == "all" && len(r.Videos) > 0) || pivot == "videos" {
				videos := r.Videos
				if pivot == "all" {
					s.sectionTitle(locales.SearchVideos())
					videos = videos[:min(len(videos), 5)]
				}
				empty := locales.SearchNoVideos()
				if at == 1 {
					empty = locales.SearchOnlyYouTubeVideos()
				}
				ui.Column().Style(style.Margin(0, 0, 48)).Children(func() {
					s.trackList("video-results", videos, trackListOptions{art: true, plays: true, name: locales.SearchVideos(), empty: empty, beside: pivot == "all"})
				})
			}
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
				s.nothingFound()
			case "artists":
				s.tileWrap(func() {
					for i, a := range r.Artists {
						s.artistTile("artist-"+count(i), a)
					}
				})
				s.nothingFound()
			case "playlists":
				// Spotify's search lists the playlists of others too, whose
				// tracks it shows apps none of: they're left out (#530).
				if at == 1 && res.value.SpotifySignedIn {
					ui.Text(locales.SearchSpotifyPlaylists()).
						Style(style.FontSize(k.smallSize()), style.TextColor(k.muted)).Style(style.Margin(0, 0, 16))
				}
				s.tileWrap(func() {
					for i, p := range r.Playlists {
						s.playlistTile("playlist-"+count(i), p)
					}
				})
				s.nothingFound()
			case "podcasts":
				s.podcastSearch(q)
			}
		})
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
	ui.Column().Style(style.Margin(0, 0, 48)).Children(func() {
		s.trackList("youtube-results", videos, trackListOptions{art: true, plays: true, name: locales.SearchVideos(), empty: locales.SearchNoVideos()})
	})
}

// nothingFound says that a search found none of what the page would show as
// tiles, once all it asked has answered.
func (s *shell) nothingFound() {
	if s.foundNothing() && !s.goes.making.waits {
		s.emptyLine(locales.PhonePageNoResults())
	}
}

// tileWrap lays artwork tiles in rows that wrap.
func (s *shell) tileWrap(tiles func()) {
	ui.Row().Style(style.Wrap(true), style.GapX(s.lk.gap), style.GapY(1.5*s.lk.gap), style.Align(style.Start)).Children(tiles)
}

// recentSearches invites a search, and lists the recent ones.
func (s *shell) recentSearches() {
	k := &s.lk
	searches := s.svc.Collection.Searches()
	if s.phone.on && (len(searches) > 0 || s.set.YouTubeMusicOn) {
		// It shows no title, which only screen readers miss (#1600): the
		// strip over what it shows is one to them.
		heading(ui.Box().Style(style.Height(12)), headTitle).Label(locales.SearchTitle())
		s.phoneSearch(searches)
		return
	}
	s.pageHeader(locales.SearchTitle(), nil, nil)
	ui.Column().Style(style.Gap(16)).Style(style.Margin(0, 0, 48)).Children(func() {
		ui.Text(k.words(locales.SearchFindAnything())).Style(style.FontSize(k.bigSize()), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.TextColor(k.accent))
		ui.Text(locales.SearchIntro()).
			Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())), style.MaxWidth(640))
		s.button("start-typing", locales.SearchStartTyping(), true).OnClick(func() {
			s.searchBox.Focus()
		})
	})
	if len(searches) == 0 {
		return
	}
	ui.Row().Style(style.Justify(style.SpaceBetween)).Children(func() {
		ui.Column().Style(style.Grow(1)).Children(func() { s.sectionTitle(locales.SearchRecent()) })
	})
	s.searchChips(searches)
	s.clearSearches().Style(style.Margin(16, 0, 0))
}

// phoneSearch is a phone's Search before a search (#1233): the recent ones
// right under the search box, which says what it searches, then what there
// is to browse without typing, as Explore has it, which is YouTube Music's.
func (s *shell) phoneSearch(searches []string) {
	if len(searches) > 0 {
		s.sectionHead(locales.SearchRecent(), func() {
			// Room for a thumb, which its line keeps its height with.
			s.clearSearches().Style(style.PaddingY(12), style.PaddingStart(24), style.MinHeight(40), style.Margin(-12, 0))
		})
		s.searchChips(searches).Style(style.Margin(0, 0, 32))
	}
	if !s.set.YouTubeMusicOn {
		return
	}
	s.sectionTitle(locales.ExploreTitle())
	s.moodGrid("explore", 32, func() {
		for i, tab := range exploreTabs[:2] {
			label := exploreTabLabels()[i]
			s.moodTile("explore-"+tab, i, label, label, func() { s.navigate("/explore/" + tab) })
		}
	})
	s.moods(s.sectionLevel() + 1)
}

// searchChips lists searches, each to search again.
func (s *shell) searchChips(searches []string) ui.Element {
	k := &s.lk
	return ui.Row().Style(style.Wrap(true), style.Gap(8)).Children(func() {
		for i, q := range searches {
			chip := s.buttonBase().Key("recent-"+count(i)).Style(k.oneLine(34), style.MaxWidth(style.Percent(100)), style.Padding(0, 14, 0, 14), style.Cursor(style.CursorPointer)).Label(q)
			if k.tonal {
				chip.Style(style.Background(k.surface2), s.hover(style.Background(k.surface3)))
			} else {
				chip.Style(style.BorderWidth(2), style.BorderColor(k.outline), s.hover(style.Background(k.hover)))
			}
			chip.OnClick(func() {
				s.searchText().Set(q)
				s.navigate(searchPath(q))
			})
			chip.Children(func() {
				ui.Text(q).Style(style.FontSize(k.smallSize()), style.SingleLine(true), style.MinWidth(0))
			})
		}
	})
}

// clearSearches is the button that forgets the recent searches.
func (s *shell) clearSearches() ui.Element {
	k := &s.lk
	clear := s.buttonBase().Key("clear-searches").Style(style.AlignSelf(style.Start), style.Cursor(style.CursorPointer)).Label(locales.SearchClearRecent())
	clear.OnClick(func() {
		if err := s.svc.Collection.ClearSearches(); err != nil {
			s.tell(noticeOf(err))
		}
		s.touch()
	})
	clear.Children(func() {
		ui.Text(locales.SearchClear()).Style(style.FontSize(k.smallSize()), style.TextColor(k.accent))
	})
	return clear
}
