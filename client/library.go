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
	// current is the tab shown, as the router's view of it says; pick is
	// the pivot chosen, as its index among the tabs shown; ids are those
	// tabs, as the header made them last.
	current := ui.NewSignal(r.Param("tab"))
	first := ui.Untrack(func() libraryTabsShown { return s.libraryOf(current.Peek()) })
	ids := first.ids
	pick, follow := s.sectionPivot("/library", current.Peek(), func() []string { return ids })
	// A tab hidden, and Radio, show among the tabs while one opens them:
	// the header follows only a change to or from one of them.
	kept := ui.NewMemo(func() string {
		tab := current.Get()
		if tab == "radio" || slices.ContainsFunc(s.libraryTabs(), func(e settings.Arranged) bool { return e.Key == tab && e.Hidden }) {
			return tab
		}
		return ""
	})
	editing, page := s.tabsEditing(), s.cur
	s.pageScroll(func() {
		s.island(func() {
			s.prefs.Get()
			s.localVer.Get()
			v := s.libraryOf(kept.Get())
			ids = v.ids
			if editing.Get() {
				s.pageHeader(locales.RailLibrary(), nil, nil)
				s.tabsEditor(v.applies)
				return
			}
			s.pageHeaderWith(locales.RailLibrary(), v.labels, v.counts, pick, func() { s.editTabsButton() })
		})
		ui.Show(func() bool { return !editing.Get() }, func() {
			s.inPage(page, func() {
				s.sectionView(r, func(tab string) {
					// A hidden tab a link opens is among the tabs before the
					// header shows them.
					ids = ui.Untrack(func() []string { return s.libraryOf(tab).ids })
					ui.Current().Post(func() { current.Set(tab) })
					follow(tab)
					s.island(func() {
						v := s.libraryOf(tab)
						switch v.ids[max(slices.Index(v.ids, tab), 0)] {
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
							s.dislikedSongs(s.svc.Collection.Disliked())
						case "spotify":
							s.spotifyLibrary()
						case "youtube":
							s.youtubeLibrary()
						case "server":
							s.serverLibrary()
						}
					})
				})
			})
		})
	})
	// Clear history, in the History tab, asks here, where the dialog stays
	// as the tab is made again.
	s.confirm("clear-history", s.clearHistoryAsks(), locales.LibraryClearHistory(), locales.LibraryClearHistoryQuestion(), locales.LibraryClear(), func() {
		if err := s.svc.Collection.ClearHistory(); err != nil {
			s.tell(noticeOf(err))
		}
		s.touch()
	})
	s.confirm("tabs-reset", s.tabsResetting(), locales.LibraryEditTabsReset(), locales.LibraryEditTabsResetBody(), locales.HomeEditResetButton(), func() {
		s.setLibraryTabs(nil)
		ui.Current().Announce(locales.ArrangeResetDone(locales.RailLibrary()))
	})
}

// libraryTabsShown are the Library's tabs as they show now: the tabs shown
// by their ids, labels and counts, and which tabs apply.
type libraryTabsShown struct {
	ids, labels []string
	counts      []int
	applies     func(id string) bool
}

// libraryOf returns the tabs the Library shows, the tab open among them,
// as its link names it: the first one if it names none.
func (s *shell) libraryOf(tab string) libraryTabsShown {
	accounts := s.accounts()
	disliked := s.svc.Collection.Disliked()
	tags := s.svc.Collection.Tags()
	identified := s.a.Identified()
	applies := func(id string) bool {
		return (id != "spotify" || accounts.Spotify.SignedIn) && (id != "youtube" || accounts.YouTube.SignedIn) &&
			(id != "server" || accounts.Server.SignedIn) && (id != "disliked" || len(disliked) > 0) && (id != "tags" || len(tags) > 0) &&
			(id != "identified" || len(identified) > 0) && (id != "radio" || len(s.svc.Radio.Stations()) > 0 || tab == "radio")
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
	return libraryTabsShown{ids: ids, labels: labels, counts: counts, applies: applies}
}

// accounts returns the accounts' state, kept until they change.
func (s *shell) accounts() app.AccountsStatus {
	return fetch(s, "accounts", func(ctx context.Context) (app.AccountsStatus, error) { return s.svc.Accounts.Status(ctx), nil }).value
}

func (s *shell) likedSongs() {
	k := &s.lk
	liked := s.svc.Collection.Liked()
	if len(liked) == 0 {
		ui.Text(k.words(locales.LibraryNothingLiked())).Style(style.FontSize(k.bigSize()), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.TextColor(k.accent))
		ui.Text(locales.LibraryLikedHint()).
			Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())), style.MaxWidth(640))
		return
	}
	s.likedHead(liked)
	s.trackTools("liked", "list", liked, func(view trackView) {
		s.trackList("liked", view.tracks, trackListOptions{art: true, album: true, name: locales.RailLikedSongs(),
			empty: locales.LibraryNoLikedMatch(s.searching("liked"))})
	})
}

// likedHead plays, shuffles and downloads the liked songs, as a
// collection's head does, and tells the top bar of it (headed).
func (s *shell) likedHead(liked []media.Track) {
	d := likedDownload(liked)
	h := barHead{title: locales.RailLikedSongs(), glyph: solidIcons["heart"], download: d,
		play:    func() { s.p.PlayAll(liked, false) },
		shuffle: func() { s.shuffled(liked) },
	}
	row := ui.Row().Style(style.Gap(8), style.Wrap(true)).Style(style.Margin(0, 0, 16))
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
	s.trackTools("disliked", "list", disliked, func(view trackView) {
		s.trackList("disliked", view.tracks, trackListOptions{art: true, album: true, name: locales.LibraryDisliked(),
			empty: locales.LibraryNoDislikedMatch(s.searching("disliked"))})
	})
}

// newMixTile is a tile that runs onClick, to make a new mix: a flat tile
// in the Tiles layout, and in the layouts of cards a card as the mixes'
// beside it, a plus where their covers are.
func (s *shell) newMixTile(onClick func()) {
	// Import a playlist goes beside it (playlistimport.go).
	defer s.importTile()
	k := &s.lk
	about := k.sentence(locales.LibraryNewMixAbout())
	t := s.buttonBase().Key("new-mix-tile").Style(style.Width(k.tileWidth()), style.NoShrink(true), style.Direction(style.Vertical), style.Align(style.Start), style.Cursor(style.CursorPointer)).Label(locales.RailNewMix())
	t.OnClick(onClick)
	if !k.cards {
		t.Style(style.MinHeight(k.tileWidth()), style.Justify(style.SpaceBetween), style.Padding(16), style.Background(k.tile(2)), style.Radius(k.radius)).Children(func() {
			ui.Text(k.words(locales.RailNewMix())).Style(style.FontSize(24*k.heads()), style.FontWeight(style.Weight(k.titleWeight())), style.Font(k.display), style.TextColor(k.tileText))
			ui.Text(about).Style(style.FontSize(k.smallSize()), style.TextColor(k.tileText))
		})
		return
	}
	k.outlined(t)
	pad := k.cardPad()
	t.Style(style.Gap(8), style.Padding(pad, pad, pad+4), style.Radius(k.radiusSm+pad), style.Background(k.surface), s.hover(style.Background(k.surface2))).Children(func() {
		ui.Box().Style(style.Width(k.cover), style.Height(k.cover), style.Radius(k.radiusSm), style.Background(k.tile(2)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Icon(icon("plus")).Style(style.FontSize(k.cover/4), style.TextColor(k.tileText))
		})
		ui.Column().Style(style.Width(k.cover), style.Gap(2)).Children(func() {
			k.labelWeight(ui.Text(locales.RailNewMix()).Style(style.FontSize(k.bodySize()), k.shortLine()))
			ui.Text(about).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), k.wholeLines(1))
		})
	})
}

func (s *shell) history() {
	k := &s.lk
	plays := s.svc.Collection.History(300)
	if len(plays) == 0 {
		ui.Text(k.words(locales.LibraryNoHistory())).Style(style.FontSize(k.bigSize()), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.TextColor(k.accent))
		ui.Text(locales.LibraryHistoryHint()).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())))
		return
	}
	tracks := make([]media.Track, len(plays))
	for i, p := range plays {
		tracks[i] = p.Track
	}
	ui.Row().Style(style.Margin(0, 0, 16)).Children(func() {
		s.button("clear-history", locales.LibraryClearHistory(), false).OnClick(func() {
			s.clearHistoryAsks().Set(true)
		})
	})
	// Each play's menu takes it out of the history (privatesession.go).
	s.trackList("history", tracks, trackListOptions{art: true, album: true, name: locales.LibraryHistory(),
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
			s.link("new-youtube-playlist", locales.LibraryNewPlaylist(), func() {
				s.promptName(locales.LibraryNewYouTubePlaylist(), locales.RailName(), "", locales.RailCreate(), func(name string) {
					s.createYouTubePlaylist(name, nil, func(p media.Playlist) { s.navigate(playlistPath(p.ID)) })
				})
			})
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
	viewOf := func() []media.Playlist { return s.playlistsView(key, playlistList, strings.TrimSpace(query.Get())) }
	if len(playlistList) > 0 {
		s.sortTools(key+"-playlists", locales.LibraryPlaylistsSearchPlaceholder(), locales.LibraryPlaylistsSearchLabel(), query,
			settings.PlaylistsSorts, playlistSortLabels(sourceName(source)), &s.set.PlaylistsSort, &s.set.PlaylistsDescending,
			func() int { return len(viewOf()) }, len(playlistList))
	}
	// The search leaves its box as it is: only the shelves follow it.
	s.island(func() {
		view := viewOf()
		var own []int
		for i, p := range view {
			if !collaboration(p) {
				own = append(own, i)
			}
		}
		if len(own) > 0 || links != nil {
			s.shelfWith(key+"-playlists", locales.LibraryPlaylists(), s.sectionLevel(), links, func() {
				s.nearShelfTiles(key+"-playlists", len(own), func(j int) {
					i := own[j]
					s.playlistTileWith(key+"-playlist-"+count(i), view[i], more)
				})
			})
		}
		s.collaborationsShelf(key, view, more)
		if q := strings.TrimSpace(query.Get()); q != "" && len(view) == 0 && len(playlistList) > 0 {
			s.emptyLine(locales.LibraryNoPlaylistMatch(q))
		}
	})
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
			s.trackList("spotify-liked", tracks, trackListOptions{art: true, album: true, name: locales.LibraryLikedOnSpotify(), empty: locales.LibraryNoSpotifyLiked()})
			if len(tracks) < first.value.Total {
				label := locales.LibraryLoadMore(len(tracks), first.value.Total)
				s.button("spotify-more", label, false).Disabled(s.loadingMoreOf().Get).OnClick(func() {
					s.loadingMoreOf().Set(true)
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
	s.loadingMoreOf().Set(false)
	defer s.touch()
	switch {
	case err != nil:
		s.tell(noticeOf(err))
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
					s.trackList("youtube-liked", r.p.Tracks, trackListOptions{art: true, album: true, name: locales.LibraryLikedOnYouTube(), empty: locales.LibraryNoLikedOnYouTube()})
				}
			}
		})
}
