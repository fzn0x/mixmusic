package main

import (
	"context"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// librarySection is a pivot of the library, by its path's last part.
type librarySection struct {
	id    string
	label func() string
}

// librarySections are the library's pivots, in their own order.
var librarySections = []librarySection{
	{"liked", locales.LibraryLiked}, {"mixes", locales.LibraryMixes}, {"tags", locales.LibraryTagsTab}, {"podcasts", locales.LibraryPodcasts}, {"radio", locales.RadioTitle}, {"artists", locales.LibraryArtists}, {"downloads", locales.RailDownloads},
	{"computer", onThisDevice}, {"history", locales.LibraryHistory}, {"identified", locales.LibraryIdentified},
	{"disliked", locales.LibraryDisliked}, {"spotify", func() string { return "Spotify" }}, {"youtube", func() string { return "YouTube Music" }},
	{"server", locales.MusicServer},
}

// libraryPage shows liked songs, the user's mixes, what they tagged once
// they made a tag, the history, the songs they dislike once there are
// any, and the libraries of the services and the music server the user
// signed in to (librarysources.go), in the
// tabs' order the user chose, without those they hid but the one a link
// opened (librarytabs.go): the page of route r, of the tab its tab names.
// The header and its tabs stay as the tabs change (sectionView).
func (s *shell) libraryPage(r *ui.Route) {
	tab := r.Param("tab")
	accounts := s.accounts()
	disliked := s.svc.Collection.Disliked()
	tags := s.svc.Collection.Tags()
	identified := s.a.Identified()
	applies := func(id string) bool {
		return (id != "spotify" || accounts.Spotify.SignedIn) && (id != "youtube" || accounts.YouTube.SignedIn) &&
			(id != "server" || accounts.Server.SignedIn) && (id != "disliked" || len(disliked) > 0) && (id != "tags" || len(tags) > 0) &&
			(id != "identified" || len(identified) > 0) && (id != "radio" || len(s.svc.Radio.Stations()) > 0 || tab == "radio")
	}
	if s.tabs.editing {
		s.pageScroll(func() {
			s.pageHeader(locales.RailLibrary(), nil, nil)
			s.tabsEditor(applies)
		})
		return
	}
	var ids, labels []string
	for _, e := range s.libraryTabs() {
		if applies(e.Key) && (!e.Hidden || e.Key == tab) && slices.ContainsFunc(librarySections, func(sec librarySection) bool { return sec.id == e.Key }) {
			ids = append(ids, e.Key)
			labels = append(labels, e.Title)
		}
	}
	if len(ids) == 0 {
		// Every tab that applies hidden: the first shows.
		ids, labels = []string{"liked"}, []string{locales.LibraryLiked()}
	}
	// The tab tab names, or the first.
	shown := func(tab string) int {
		return max(slices.Index(ids, tab), 0)
	}
	selected := shown(tab)
	s.pageScroll(func() {
		before := selected
		counts := make([]int, len(ids))
		for i, id := range ids {
			switch id {
			case "liked":
				counts[i] = len(s.svc.Collection.Liked())
			case "mixes":
				counts[i] = len(s.svc.Collection.Playlists())
			case "tags":
				counts[i] = len(tags)
			case "podcasts":
				counts[i] = len(s.svc.Collection.Podcasts())
			case "radio":
				counts[i] = len(s.svc.Radio.Stations())
			case "artists":
				counts[i] = len(s.svc.Collection.FollowedArtists())
			case "downloads":
				counts[i] = s.kept.Status().Tracks
			case "computer":
				counts[i] = len(s.svc.LocalFiles.Tracks())
			case "disliked":
				counts[i] = len(disliked)
			case "identified":
				counts[i] = len(identified)
			default:
				counts[i] = -1
			}
		}
		s.pageHeaderWith(locales.RailLibrary(), labels, counts, &selected, func() { s.editTabsButton() })
		if selected != before {
			s.router.Replace("/library/" + ids[selected])
		}
		s.sectionView(r, func(tab string) {
			switch ids[shown(tab)] {
			case "liked":
				s.likedSongs()
			case "mixes":
				s.mixTiles()
			case "tags":
				s.tagsLibrary()
			case "podcasts":
				s.podcastLibrary()
			case "radio":
				s.radioLibrary()
			case "artists":
				s.artistLibrary()
			case "downloads":
				s.downloadsLibrary()
			case "computer":
				s.computerLibrary()
			case "history":
				s.history()
			case "identified":
				s.identifiedHistory()
			case "disliked":
				s.dislikedSongs(disliked)
			case "spotify":
				s.spotifyLibrary()
			case "youtube":
				s.youtubeLibrary()
			case "server":
				s.serverLibrary()
			}
		})
	})
}

// accounts returns the accounts' state, kept until they change.
func (s *shell) accounts() app.AccountsStatus {
	return fetch(s, "accounts", func(ctx context.Context) (app.AccountsStatus, error) { return s.svc.Accounts.Status(ctx), nil }).value
}

func (s *shell) likedSongs() {
	k := &s.lk
	liked := s.svc.Collection.Liked()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(liked) == 0 {
		// TODO(mygo 1.0): .FontSize(k.bigSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.displayWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(k.words(locales.LibraryNothingLiked())).Style(style.FontSize(k.bigSize()), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.TextColor(k.accent))
		// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.LibraryLikedHint()).
			Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())), style.MaxWidth(640))
		return
	}
	s.likedHead(liked)
	view := s.trackTools("liked", "list", liked)
	s.trackList("liked", view.tracks, trackListOptions{art: true, album: true,
		empty: locales.LibraryNoLikedMatch(s.searching("liked"))})
}

// likedHead plays, shuffles and downloads the liked songs, as a
// collection's head does, and tells the top bar of it (headed).
func (s *shell) likedHead(liked []media.Track) {
	d := likedDownload(liked)
	h := barHead{title: locales.RailLikedSongs(), glyph: solidIcons["heart"], download: d,
		play:    func() { s.p.PlayAll(liked, false) },
		shuffle: func() { s.shuffled(liked) },
	}
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	row := ui.Row().Style(style.Gap(8), style.Wrap(true)).Margin(0, 0, 16)
	s.headed(row, h)
	row.Children(func() {
		s.button("liked-play", locales.LibraryPlay(), true).OnClick(func() {
			h.play()
		})
		s.button("liked-shuffle", locales.LibraryShuffle(), false).OnClick(func() {
			h.shuffle()
		})
		s.downloadButton(d)
		s.exportLikedButton(liked)
	})
}

// dislikedSongs lists the songs the user dislikes, whose menus take the
// dislike back.
func (s *shell) dislikedSongs(disliked []media.Track) {
	view := s.trackTools("disliked", "list", disliked)
	s.trackList("disliked", view.tracks, trackListOptions{art: true, album: true,
		empty: locales.LibraryNoDislikedMatch(s.searching("disliked"))})
}

// newMixTile makes a new mix when clicked: a flat tile in the Tiles
// layout, and in the layouts of cards a card as the mixes' beside it, a
// plus where their covers are. It returns whether it was clicked.
func (s *shell) newMixTile() bool {
	// Import a playlist goes beside it (playlistimport.go).
	defer s.importTile()
	k := &s.lk
	about := k.sentence(locales.LibraryNewMixAbout())
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): .Width(k.tileWidth()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	t := s.buttonBase().Style(style.Width(k.tileWidth()), style.NoShrink(true), style.Direction(style.Vertical), style.Align(style.Start), style.Cursor(style.CursorPointer)).Label(locales.RailNewMix())
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !k.cards {
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Justify is an attribute now: put s.Justify(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
		t.Height(k.tileWidth()).Justify(style.SpaceBetween).Padding(16).Background(k.tile(2)).Radius(k.radius).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.size(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontWeight(k.titleWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.tileText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(k.words(locales.RailNewMix())).Style(style.FontSize(k.size(1.5)), style.FontWeight(style.Weight(k.titleWeight())), style.Font(k.display), style.TextColor(k.tileText))
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.tileText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(about).Style(style.FontSize(k.smallSize()), style.TextColor(k.tileText))
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		return t.Clicked()
	}
	fill := k.surface
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if t.Hovered() {
		fill = k.surface2
	}
	pad := k.cardPad()
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
	t.Gap(8).Padding(pad, pad, pad+4).Radius(k.radiusSm + pad).Background(fill).Children(func() {
		// TODO(mygo 1.0): .Size(k.cover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(k.tile(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(k.cover), style.Height(k.cover), style.Radius(k.radiusSm), style.Background(k.tile(2)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.cover / 4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.tileText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(icon("plus")).Style(style.FontSize(k.cover/4), style.TextColor(k.tileText))
		})
		// TODO(mygo 1.0): .Width(k.cover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(k.cover), style.Gap(2)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			k.labelWeight(ui.Text(locales.RailNewMix()).Style(style.FontSize(k.bodySize()), style.SingleLine(true)))
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(about).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
		})
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	return t.Clicked()
}

func (s *shell) history() {
	k := &s.lk
	plays := s.svc.Collection.History(300)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(plays) == 0 {
		// TODO(mygo 1.0): .FontSize(k.bigSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.displayWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(k.words(locales.LibraryNoHistory())).Style(style.FontSize(k.bigSize()), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.TextColor(k.accent))
		// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.LibraryHistoryHint()).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())))
		return
	}
	tracks := make([]media.Track, len(plays))
	for i, p := range plays {
		tracks[i] = p.Track
	}
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Row().Margin(0, 0, 16).Children(func() {
		// TODO(mygo 1.0): this handler changes s.clearingHistory, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.button("clear-history", locales.LibraryClearHistory(), false).OnClick(func() {
			s.clearingHistory = true
		})
	})
	if s.confirm("clear-history", &s.clearingHistory, locales.LibraryClearHistory(), locales.LibraryClearHistoryQuestion(), locales.LibraryClear()) {
		if err := s.svc.Collection.ClearHistory(); err != nil {
			s.notes = append(s.notes, noticeOf(err))
		}
	}
	// Each play's menu takes it out of the history (privatesession.go).
	s.trackList("history", tracks, trackListOptions{art: true, album: true,
		menu: func(m *ui.Menu, i int, t media.Track) { s.removeFromHistoryItem(m, plays[i], t) }})
}

// serviceLibrary shows a service's playlists, albums and followed artists,
// then its liked songs. A list that came in part shows what came, and
// says how much, with Try again.
func (s *shell) serviceLibrary(key string,
	playlists *loaded[[]media.Playlist], albums *loaded[[]media.Album], artists *loaded[[]media.Artist],
	liked func()) {
	for _, l := range []error{playlists.err, albums.err, artists.err} {
		if _, short := media.Short(l); l != nil && !short {
			s.problem(l, func() {
				s.forget(key + ":playlists")
				s.forget(key + ":albums")
				s.forget(key + ":artists")
			})
			break
		}
	}
	source := media.Source(key)
	s.shortListLine(key+"-playlists", "playlists", source, playlists.err, func() { s.refetch(key + ":playlists") })
	s.shortListLine(key+"-albums", "albums", source, albums.err, func() { s.refetch(key + ":albums") })
	s.shortListLine(key+"-artists", "artists", source, artists.err, func() { s.refetch(key + ":artists") })
	if playlists.waiting() || albums.waiting() || artists.waiting() {
		s.loading()
	}
	// The user makes playlists on YouTube Music: theirs show, if none yet,
	// or those that came of a list that came in part.
	var links func()
	if key == "youtube" && playlists.done && listCame(playlists.err) {
		links = func() {
			if s.link("new-youtube-playlist", locales.LibraryNewPlaylist()) {
				s.promptName(locales.LibraryNewYouTubePlaylist(), locales.RailName(), "", locales.RailCreate(), func(name string) {
					s.createYouTubePlaylist(name, nil, func(p media.Playlist) { s.navigate(playlistPath(p.ID)) })
				})
			}
		}
	}
	// The tiles of the playlists and albums pin them, tag them
	// (librarytags.go), or hide them from MixMusic's library
	// (libraryorder.go). Those of YouTube Music's
	// playlists also delete those the user made, or take out of the
	// library those they saved: of its shelves, only this one, which
	// shows them gone at once.
	more := s.libraryItems(key)
	// The playlists of others the user collaborates on have a shelf of
	// their own. Each shelf builds the tiles near the view alone, for a
	// library of hundreds.
	// Lists that are still coming show what they have read so far: those
	// the user didn't hide, searched and sorted as they chose, the pinned
	// ones first.
	playlistList, albumList, artistList := playlists.shown(), albums.shown(), artists.shown()
	query := s.order.playlistsQuery(key)
	view := s.playlistsView(key, playlistList, strings.TrimSpace(*query))
	if len(playlistList) > 0 {
		s.sortTools(key+"-playlists", locales.LibraryPlaylistsSearchPlaceholder(), locales.LibraryPlaylistsSearchLabel(), query,
			settings.PlaylistsSorts, playlistSortLabels(sourceName(source)), &s.set.PlaylistsSort, &s.set.PlaylistsDescending, len(view), len(playlistList))
	}
	var own []int
	for i, p := range view {
		if !collaboration(p) {
			own = append(own, i)
		}
	}
	if len(own) > 0 || links != nil {
		s.shelfWith(key+"-playlists", locales.LibraryPlaylists(), links, func() {
			s.nearShelfTiles(key+"-playlists", len(own), func(j int) {
				i := own[j]
				s.playlistTileWith(key+"-playlist-"+count(i), view[i], more)
			})
		})
	}
	s.collaborationsShelf(key, view, more)
	if q := strings.TrimSpace(*query); q != "" && len(view) == 0 && len(playlistList) > 0 {
		s.emptyLine(locales.LibraryNoPlaylistMatch(q))
	}
	if playlists.growing() {
		s.moreComing(key + "-playlists")
	}
	albumList = pinnedFirst(s, albumList, func(a media.Album) string { return a.ID }, true)
	if len(albumList) > 0 {
		s.shelf(key+"-albums", locales.LibraryAlbums(), func() {
			groups := s.albumGroups(key+"-album", albumList)
			s.nearShelfTiles(key+"-albums", len(groups), func(i int) {
				a := s.preferredVersion(groups[i])
				s.albumTileWith(key+"-album-"+count(i), a, s.albumLibraryItems(a))
			})
		})
	}
	if albums.growing() {
		s.moreComing(key + "-albums")
	}
	artistList = pinnedFirst(s, artistList, func(a media.Artist) string { return a.ID }, false)
	// A music server lists all its artists, not those the user follows.
	artistsTitle := locales.LibraryArtistsFollowed()
	if media.Owned(source) {
		artistsTitle = locales.LibraryArtists()
	}
	if len(artistList) > 0 {
		s.shelf(key+"-artists", artistsTitle, func() {
			s.nearShelfTiles(key+"-artists", len(artistList), func(i int) {
				s.artistTile(key+"-artist-"+count(i), artistList[i])
			})
		})
	}
	if artists.growing() {
		s.moreComing(key + "-artists")
	}
	liked()
	s.hiddenSection(key, source)
}

func (s *shell) spotifyLibrary() {
	col := s.svc.Collection
	s.serviceLibrary("spotify",
		fetch(s, "spotify:playlists", col.SpotifyPlaylists),
		fetch(s, "spotify:albums", col.SpotifyAlbums),
		fetch(s, "spotify:artists", col.SpotifyArtists),
		func() {
			s.sectionTitle(locales.LibraryLikedOnSpotify())
			first := fetch(s, "spotify:liked", func(ctx context.Context) (app.TrackPage, error) { return col.SpotifyLikedTracks(ctx, 0) })
			switch {
			case !first.done:
				s.loading()
				return
			case first.err != nil:
				s.problem(first.err, func() { s.forget("spotify:liked") })
				return
			}
			// The pages loaded past the first follow the first page that
			// came last: one of a refresh, a try again or another account
			// starts the list again.
			if s.spotifyLikedOf != first || s.spotifyLikedAt != first.answers {
				s.spotifyLiked, s.spotifyLikedOf, s.spotifyLikedAt = slices.Clip(first.value.Tracks), first, first.answers
			}
			tracks := s.spotifyLiked
			s.trackList("spotify-liked", tracks, trackListOptions{art: true, album: true, empty: locales.LibraryNoSpotifyLiked()})
			if len(tracks) < first.value.Total {
				label := locales.LibraryLoadMore(len(tracks), first.value.Total)
				// TODO(mygo 1.0): this handler changes s.loadingMore, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				s.button("spotify-more", label, false).Disabled(s.loadingMore).OnClick(func() {
					s.loadingMore = true
					go func(at, offset int) {
						page, err := col.SpotifyLikedTracks(context.Background(), offset)
						s.update(func() { s.tookSpotifyLiked(first, at, page, err) })
					}(first.answers, len(tracks))
				})
			}
		})
}

// tookSpotifyLiked adds a page of liked songs on Spotify that load more
// brought, unless the first page it came after is gone: answer at of
// first.
func (s *shell) tookSpotifyLiked(first *loaded[app.TrackPage], at int, page app.TrackPage, err error) {
	s.loadingMore = false
	switch {
	case err != nil:
		s.notes = append(s.notes, noticeOf(err))
	case s.spotifyLikedOf == first && s.spotifyLikedAt == at:
		s.spotifyLiked = append(s.spotifyLiked, page.Tracks...)
	}
}

func (s *shell) youtubeLibrary() {
	col := s.svc.Collection
	s.serviceLibrary("youtube",
		s.youtubePlaylists(),
		s.youtubeAlbums(),
		s.youtubeArtists(),
		func() {
			s.youtubeSongsList()
			s.sectionTitle(locales.LibraryLikedOnYouTube())
			liked := fetch(s, "youtube:liked", col.YouTubeLiked)
			switch {
			case !liked.done:
				s.loading()
			case liked.err != nil:
				s.problem(liked.err, func() { s.forget("youtube:liked") })
			default:
				// The first page shows at once, and the rest as they come.
				r := s.readOn("youtube:liked", liked)
				s.readLine(r, "list")
				if len(r.p.Tracks) > 0 || !r.reading {
					s.trackList("youtube-liked", r.p.Tracks, trackListOptions{art: true, album: true, empty: locales.LibraryNoLikedOnYouTube()})
				}
			}
		})
}
