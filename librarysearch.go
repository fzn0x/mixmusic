package main

// Search › Your library (#922): the search of what the user keeps, from an
// index in memory (internal/libsearch). The index is made of the lists the
// app has read, and follows them as they load and change, so a keystroke
// never waits for a service. The music files of this computer are searched
// by their own index (computer.go).

import (
	"cmp"
	"context"
	"hash/maphash"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/libsearch"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// libraryScope is the index of Your library in searchScopes: the search of
// what the user keeps.
const libraryScope = 4

// readAtOnce is how many lists Read them now reads at once.
const readAtOnce = 4

// partStamp tells whether a list changed since it was indexed: the load
// and its answer, or the length and a hash of what a list of the library
// holds.
type partStamp struct {
	of   any
	at   int
	size int
	sum  uint64
}

// librarySig is what the index was last made current for: while it holds,
// no list is looked at again.
type librarySig struct {
	library, kept, loads uint64
	spotifyLiked         int
	language             string
}

// libraryUnread is a list of a service whose tracks the app hasn't read.
type libraryUnread struct {
	key  string
	read func()
}

// libraryIndex is the library search's index, and what it follows.
type libraryIndex struct {
	idx    *libsearch.Index
	sig    librarySig
	stamps map[string]partStamp
	seed   maphash.Seed
	// unread are the lists whose tracks the app hasn't read, as of the
	// last time the index was made current.
	unread []libraryUnread
	// readNow is set when the user asked to read them, which are then read
	// a few at a time, and total is how many there were.
	readNow bool
	total   int
	// found is the last search, made again when what it came from changes.
	found libraryFound
}

// libraryFound is what a search of the library found.
type libraryFound struct {
	valid bool
	q     string
	order libsearch.Order
	sig   librarySig
	files uint64
	// where tells, by track ID, where each song or video is kept.
	where  map[string]string
	songs  []media.Track
	videos []media.Track
	// The lists of each kind, by the part of the library that keeps them.
	albums, artists, playlists, podcasts []libraryShelf
}

// libraryShelf is the lists of one kind that one part of the library
// keeps, and the name it shows by.
type libraryShelf struct {
	title     string
	albums    []media.Album
	artists   []media.Artist
	playlists []media.Playlist
	podcasts  []media.Podcast
}

// shelfCount is how many lists the shelves hold.
func shelfCount(shelves []libraryShelf) int {
	n := 0
	for _, sh := range shelves {
		n += len(sh.albums) + len(sh.artists) + len(sh.playlists) + len(sh.podcasts)
	}
	return n
}

// loadedValue is what the loads hold for key once it came without error,
// and the load itself, if there is one.
func loadedValue[T any](s *shell, key string) (T, *loaded[T]) {
	var none T
	l, ok := s.loads[key].(*loaded[T])
	if !ok || !l.done || l.err != nil {
		return none, l
	}
	return l.value, l
}

// hashTracks tells a list of tracks by its length and a hash of its IDs and
// times added, in order.
func (l *libraryIndex) hashTracks(tracks []media.Track) (n int, sum uint64) {
	var h maphash.Hash
	h.SetSeed(l.seed)
	for _, t := range tracks {
		h.WriteString(t.ID)
		h.WriteByte(0)
		// The time it was added too (#1249): a like made again moves
		// a song to the head of its list under the same ID.
		h.WriteString(strconv.FormatInt(t.Added, 10))
		h.WriteByte(0)
	}
	return len(tracks), h.Sum64()
}

// setTracks indexes tracks as the part p, unless it holds them already.
func (s *shell) setTracks(p libsearch.Part, tracks []media.Track) {
	l := &s.library
	n, sum := l.hashTracks(tracks)
	l.setStamped(p, partStamp{size: n, sum: sum}, tracks)
}

// setStamped indexes tracks as the part p, unless it holds what stamp
// tells already.
func (l *libraryIndex) setStamped(p libsearch.Part, st partStamp, tracks []media.Track) {
	if old, ok := l.stamps[p.Key]; ok && old == st {
		return
	}
	l.stamps[p.Key] = st
	l.idx.SetTracks(p, tracks)
}

// dropPart takes a part's tracks out of the index.
func (l *libraryIndex) dropPart(key string) {
	if _, ok := l.stamps[key]; ok {
		delete(l.stamps, key)
		l.idx.RemoveTracks(key)
	}
}

// playlistKept is a playlist of a service as the app read it: its tracks,
// by the page's reading where one began, and whether it was read at all.
// A playlist that failed to read counts as read, with no tracks: its
// service shows apps none of them.
func (s *shell) playlistKept(key string) (tracks []media.Track, st partStamp, read bool) {
	ld, ok := s.loads[key].(*loaded[media.Playlist])
	if !ok || !ld.done {
		return nil, st, false
	}
	st = partStamp{of: ld, at: ld.answers}
	if ld.err != nil {
		return nil, st, true
	}
	tracks = ld.value.Tracks
	if r, ok := s.loads[key+" read"].(*playlistRead); ok && r.of == ld && r.at == ld.answers {
		tracks, st.size = r.p.Tracks, len(r.p.Tracks)
	}
	st.size = len(tracks)
	return tracks, st, true
}

// keepLibrary makes the index current on the pages that search it, once
// one showed it, and while the search page is there.
func (s *shell) keepLibrary() {
	if s.library.idx != nil || strings.HasPrefix(s.pagePath, "/search") {
		s.syncLibrary()
	}
}

// syncLibrary makes the index current with the lists of the library, as
// the frame has them: what the app keeps itself, the downloads, and the
// lists of the services that were read. It does nothing while none of
// them changed.
func (s *shell) syncLibrary() {
	l := &s.library
	if l.idx == nil {
		l.idx, l.stamps, l.seed = libsearch.New(), map[string]partStamp{}, maphash.MakeSeed()
		l.sig.library = ^uint64(0)
	}
	col := s.svc.Collection
	sig := librarySig{
		library: col.Version(), kept: s.kept.Version(), loads: s.loadStamp,
		spotifyLiked: len(s.spotifyLiked), language: string(i18n.Locale()),
	}
	if sig == l.sig {
		s.readLibraryLists()
		return
	}
	if sig.language != l.sig.language {
		// The names of the lists are in the language shown.
		clear(l.stamps)
	}
	l.sig = sig
	l.unread = l.unread[:0]
	s.setTracks(libsearch.Part{Key: "liked", Kind: libsearch.KindLiked}, col.Liked())
	s.setTracks(libsearch.Part{Key: "downloads", Kind: libsearch.KindDownloaded}, s.kept.Tracks())

	var mixes []libsearch.Item
	live := map[string]bool{}
	for _, m := range col.Mixes() {
		key := "mix:" + m.ID
		live[key] = true
		s.setTracks(libsearch.Part{Key: key, Kind: libsearch.KindMix, Name: m.Title}, m.Tracks)
		mixes = append(mixes, libsearch.Item{Playlist: &m})
	}
	for key := range l.stamps {
		if strings.HasPrefix(key, "mix:") && !live[key] {
			l.dropPart(key)
		}
	}
	l.idx.SetItems(libsearch.Playlists, libsearch.Part{Key: "items:mixes", Kind: libsearch.KindMix, Name: locales.LibraryMixes()}, mixes)
	followed := col.FollowedArtists()
	artists := make([]libsearch.Item, len(followed))
	for i := range followed {
		artists[i] = libsearch.Item{Artist: &followed[i]}
	}
	l.idx.SetItems(libsearch.Artists, libsearch.Part{Key: "items:followed", Name: locales.LibraryArtists()}, artists)
	shows := col.Podcasts()
	pods := make([]libsearch.Item, len(shows))
	for i := range shows {
		pods[i] = libsearch.Item{Podcast: &shows[i]}
	}
	l.idx.SetItems(libsearch.Podcasts, libsearch.Part{Key: "items:followed", Name: locales.LibraryPodcasts()}, pods)

	for _, src := range []media.Source{media.SourceSpotify, media.SourceYouTube, media.SourceServer} {
		s.syncService(src)
	}
	s.setTracks(libsearch.Part{Key: "spotify:liked", Kind: libsearch.KindSaved, Name: locales.LibraryLikedOnSpotify()}, s.spotifyLiked)
	if ld, ok := s.loads[youtubeSongsKey].(*loaded[[]media.Track]); ok && (ld.done || ld.growing()) {
		s.setTracks(libsearch.Part{Key: "youtube:songs", Kind: libsearch.KindSaved, Name: locales.LibrarySongsTitle()}, ld.shown())
	}
	if tracks, st, ok := s.playlistKept("youtube:liked"); ok {
		l.setStamped(libsearch.Part{Key: "youtube:liked", Kind: libsearch.KindSaved, Name: locales.LibraryLikedOnYouTube()}, st, tracks)
	}
	s.readLibraryLists()
}

// syncService indexes what was read of a service's library: the names of
// its playlists, albums, artists and shows, the tracks of those that were
// opened, and the songs it keeps. It reads nothing from the network.
func (s *shell) syncService(src media.Source) {
	l := &s.library
	key, name := string(src), sourceName(src)
	if src == media.SourceServer {
		if n := s.accounts().Server.Name; n != "" {
			name = n
		}
	}
	lists, _ := loadedValue[[]media.Playlist](s, key+":playlists")
	var plItems []libsearch.Item
	for _, p := range lists {
		pk, part := "playlist:"+p.ID, "pl:"+p.ID
		tracks, st, read := s.playlistKept(pk)
		if read && s.library.readNow {
			// Past the first page, the rest are read as well.
			if ld, ok := s.loads[pk].(*loaded[media.Playlist]); ok && ld.err == nil {
				s.readOn(pk, ld)
			}
		}
		if read {
			l.setStamped(libsearch.Part{Key: part, Kind: libsearch.KindPlaylist, Name: p.Title}, st, tracks)
		} else {
			l.dropPart(part)
			l.unread = append(l.unread, libraryUnread{key: pk, read: func() {
				fetch(s, pk, func(ctx context.Context) (media.Playlist, error) { return readListToIndex(s, ctx, p.ID) })
			}})
		}
		plItems = append(plItems, libsearch.Item{Playlist: &p, Unread: !read})
	}
	l.idx.SetItems(libsearch.Playlists, libsearch.Part{Key: "items:" + key + ":playlists", Kind: libsearch.KindPlaylist, Name: name}, plItems)

	albums, _ := loadedValue[[]media.Album](s, key+":albums")
	var alItems []libsearch.Item
	for _, a := range albums {
		ak, part := "album:"+a.ID, "al:"+a.ID
		ld, _ := s.loads[ak].(*loaded[media.Album])
		read := ld != nil && ld.done
		if read && ld.err == nil {
			l.setStamped(libsearch.Part{Key: part, Kind: libsearch.KindAlbum, Name: a.Title},
				partStamp{of: ld, at: ld.answers, size: len(ld.value.Tracks)}, ld.value.Tracks)
		} else if !read {
			l.dropPart(part)
			l.unread = append(l.unread, libraryUnread{key: ak, read: func() {
				fetch(s, ak, func(ctx context.Context) (media.Album, error) { return readAlbumToIndex(s, ctx, a.ID) })
			}})
		}
		alItems = append(alItems, libsearch.Item{Album: &a, Unread: !read})
	}
	l.idx.SetItems(libsearch.Albums, libsearch.Part{Key: "items:" + key + ":albums", Kind: libsearch.KindAlbum, Name: name}, alItems)

	artists, _ := loadedValue[[]media.Artist](s, key+":artists")
	arItems := make([]libsearch.Item, len(artists))
	for i := range artists {
		arItems[i] = libsearch.Item{Artist: &artists[i]}
	}
	l.idx.SetItems(libsearch.Artists, libsearch.Part{Key: "items:" + key + ":artists", Name: name}, arItems)

	shows, _ := loadedValue[[]media.Podcast](s, key+":podcasts")
	poItems := make([]libsearch.Item, len(shows))
	for i := range shows {
		poItems[i] = libsearch.Item{Podcast: &shows[i]}
	}
	l.idx.SetItems(libsearch.Podcasts, libsearch.Part{Key: "items:" + key + ":podcasts", Name: name}, poItems)

	if src == media.SourceServer {
		if v, _ := loadedValue[[]media.Track](s, "server:liked"); v != nil {
			s.setTracks(libsearch.Part{Key: "server:liked", Kind: libsearch.KindSaved, Name: locales.LibraryStarredOn(name)}, v)
		}
	}
}

// readLibraryLists reads the lists the user asked to read with Read them
// now, a few at a time, without more than readAtOnce under way. The index
// takes each as it comes.
func (s *shell) readLibraryLists() {
	l := &s.library
	if !l.readNow {
		return
	}
	if len(l.unread) == 0 {
		l.readNow = false
		return
	}
	inFlight := 0
	for _, u := range l.unread {
		if _, started := s.loads[u.key]; started {
			inFlight++
		}
	}
	for _, u := range l.unread {
		if inFlight >= readAtOnce {
			break
		}
		if _, started := s.loads[u.key]; !started {
			u.read()
			inFlight++
		}
	}
}

// readListToIndex and readAlbumToIndex read the first page of a playlist
// and the tracks of an album for Read them now, as their pages do; tests
// answer for the services.
var (
	readListToIndex = func(s *shell, ctx context.Context, id string) (media.Playlist, error) {
		return s.svc.Catalog.PlaylistStart(ctx, id)
	}
	readAlbumToIndex = func(s *shell, ctx context.Context, id string) (media.Album, error) {
		return s.svc.Catalog.Album(ctx, id)
	}
)

// libraryOrder is the order of the search of q the user chose.
func (s *shell) libraryOrder(q string) libsearch.Order {
	if s.searchSort.query != q {
		return libsearch.BestMatch
	}
	switch s.searchSort.general {
	case sortRecent:
		return libsearch.Recent
	case sortMostPlayed:
		return libsearch.MostPlayed
	}
	return libsearch.BestMatch
}

// libraryFind searches the library for q, in order: the index's tracks
// and lists, and the music on this computer. It searches again only when
// the query, the order or what they come from changed, not in each frame.
func (s *shell) libraryFind(q string, order libsearch.Order) *libraryFound {
	l := &s.library
	f := &l.found
	files := s.svc.LocalFiles.Version()
	if f.valid && f.q == q && f.order == order && f.sig == l.sig && f.files == files {
		return f
	}
	*f = libraryFound{valid: true, q: q, order: order, sig: l.sig, files: files, where: map[string]string{}}
	query := libsearch.Query{Text: q, Order: order}
	if order == libsearch.MostPlayed {
		query.Plays = s.svc.Collection.PlayCounts()
	}
	onFiles := s.computerSearch(q, order == libsearch.Recent)
	have := map[string]bool{}
	// came is when each song came, by ID, for the order Recently added.
	came := map[string]int64{}
	add := func(hits []libsearch.Hit) []media.Track {
		out := make([]media.Track, 0, len(hits))
		for _, h := range hits {
			out = append(out, h.Track)
			have[h.Track.ID] = true
			came[h.Track.ID] = h.Added
			f.where[h.Track.ID] = s.whereLine(h.Where)
		}
		return out
	}
	query.Videos = libsearch.SongsOnly
	hits, _ := l.idx.Tracks(query)
	f.songs = add(hits)
	query.Videos = libsearch.VideosOnly
	hits, _ = l.idx.Tracks(query)
	f.videos = add(hits)
	for _, t := range onFiles.Tracks {
		if have[t.ID] {
			// A liked file came when the earlier of its like and its file
			// did (#1249).
			if t.Added != 0 && (came[t.ID] == 0 || t.Added < came[t.ID]) {
				came[t.ID] = t.Added
			}
			f.where[t.ID] = joinWhere(f.where[t.ID], onThisDevice())
			continue
		}
		f.where[t.ID] = onThisDevice()
		came[t.ID] = t.Added
		f.songs = append(f.songs, t)
	}
	if order == libsearch.Recent {
		// The music on this computer comes by when its files came, among
		// the songs of the library, the undated after them all (#1249).
		slices.SortStableFunc(f.songs, func(a, b media.Track) int { return cmp.Compare(came[b.ID], came[a.ID]) })
	}
	if order == libsearch.MostPlayed {
		plays := query.Plays
		slices.SortStableFunc(f.songs, func(a, b media.Track) int { return plays[b.ID] - plays[a.ID] })
	}
	f.songs = s.shownResults(media.SearchResults{Tracks: f.songs}).Tracks
	f.videos = s.shownResults(media.SearchResults{Tracks: f.videos}).Tracks

	f.albums = s.libraryShelves(l.idx.Items(libsearch.Albums, q), onFiles.Albums, nil)
	f.artists = s.libraryShelves(l.idx.Items(libsearch.Artists, q), nil, onFiles.Artists)
	f.playlists = s.libraryShelves(l.idx.Items(libsearch.Playlists, q), nil, nil)
	f.podcasts = s.libraryShelves(l.idx.Items(libsearch.Podcasts, q), nil, nil)
	return f
}

// libraryShelves groups the lists found by the part of the library that keeps
// them, in the order the parts were set, and adds the albums and artists
// the music on this computer has as a shelf of its own.
func (s *shell) libraryShelves(items []libsearch.Item, albums []media.Album, artists []media.Artist) []libraryShelf {
	var out []libraryShelf
	at := func(title string) *libraryShelf {
		for i := range out {
			if out[i].title == title {
				return &out[i]
			}
		}
		out = append(out, libraryShelf{title: title})
		return &out[len(out)-1]
	}
	for _, it := range items {
		sh := at(it.Part.Name)
		switch {
		case it.Album != nil:
			sh.albums = append(sh.albums, *it.Album)
		case it.Artist != nil:
			sh.artists = append(sh.artists, *it.Artist)
		case it.Playlist != nil:
			sh.playlists = append(sh.playlists, *it.Playlist)
		case it.Podcast != nil:
			sh.podcasts = append(sh.podcasts, *it.Podcast)
		}
	}
	if len(albums) > 0 {
		at(onThisDevice()).albums = albums
	}
	if len(artists) > 0 {
		at(onThisDevice()).artists = artists
	}
	for i := range out {
		out[i].albums = s.shownResults(media.SearchResults{Albums: out[i].albums}).Albums
	}
	return out
}

// whereLine tells where a song is kept: Liked, In 3 mixes, Downloaded, and
// the names of the playlists and albums that hold it.
func (s *shell) whereLine(w libsearch.Where) string {
	var parts []string
	if w.Liked {
		parts = append(parts, locales.LibraryLiked())
	}
	if w.Mixes > 0 {
		parts = append(parts, locales.SearchWhereMixes(w.Mixes))
	}
	if w.Downloaded {
		parts = append(parts, locales.DownloadsMarkDone())
	}
	parts = append(parts, w.Lists...)
	return strings.Join(parts, " · ")
}

// joinWhere adds a place to what a song's line tells.
func joinWhere(line, place string) string {
	if line == "" {
		return place
	}
	return line + " · " + place
}

// librarySearch is the search page with Your library chosen.
func (s *shell) librarySearch(q string, scopes []string) {
	s.syncLibrary()
	f := s.libraryFind(q, s.libraryOrder(q))
	counts := []int{-1, len(f.songs), len(f.videos), shelfCount(f.albums), shelfCount(f.artists), shelfCount(f.playlists), shelfCount(f.podcasts)}
	s.pageHeaderCounts(q, searchPivotLabels(), counts, &s.searchPivot)
	pivot := searchPivots[s.searchPivot]
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Row().Margin(0, 0, 24).Style(style.Wrap(true), style.GapX(16), style.GapY(12), style.Align(style.Center)).Children(func() {
		s.segmented("scope", locales.SearchServices(), &s.searchScope, scopes...)
		s.sortSelect(q, pivot, libraryScope)
	})
	if s.searchScope != libraryScope {
		return
	}
	// The order chosen just now, as against the one the frame began with.
	f = s.libraryFind(q, s.libraryOrder(q))
	s.unreadLine()
	opts := trackListOptions{art: true, album: true, where: func(t media.Track) string { return f.where[t.ID] }}
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch pivot {
	case "all", "songs":
		songs := f.songs
		if pivot == "all" {
			s.sectionTitle(locales.SearchSongs())
			songs = songs[:min(len(songs), 10)]
		}
		opts.empty = locales.SearchLibraryNone()
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Column().Margin(0, 0, 48).Children(func() { s.trackList("library-songs", songs, opts) })
	case "videos":
		opts.empty = locales.SearchLibraryNone()
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Column().Margin(0, 0, 48).Children(func() { s.trackList("library-videos", f.videos, opts) })
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if pivot == "all" && len(f.videos) > 0 {
		s.sectionTitle(locales.SearchVideos())
		opts.empty = ""
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Column().Margin(0, 0, 48).Children(func() { s.trackList("library-videos", f.videos[:min(len(f.videos), 5)], opts) })
	}
	shelves := func(kind string, list []libraryShelf, tiles func(sh libraryShelf, key string)) {
		for i, sh := range list {
			key := "library-" + kind + "-" + count(i)
			if pivot == "all" {
				s.shelf(key, sh.title+" · "+searchTitle(kind), func() { tiles(sh, key) })
				continue
			}
			s.sectionTitle(sh.title)
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			ui.Column().Margin(0, 0, 48).Children(func() { s.tileWrap(func() { tiles(sh, key) }) })
		}
	}
	if pivot == "all" || pivot == "artists" {
		// TODO(mygo 1.0): shelves reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
		shelves(f.artists, func(sh libraryShelf, key string) {
			for i, a := range sh.artists {
				s.artistTile(key+"-"+count(i), a)
			}
		})
	}
	if pivot == "all" || pivot == "albums" {
		// TODO(mygo 1.0): shelves reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
		shelves(f.albums, func(sh libraryShelf, key string) { s.albumTiles(key, sh.albums) })
	}
	if pivot == "all" || pivot == "playlists" {
		// TODO(mygo 1.0): shelves reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
		shelves(f.playlists, func(sh libraryShelf, key string) {
			for i, p := range sh.playlists {
				s.playlistTile(key+"-"+count(i), p)
			}
		})
	}
	if pivot == "all" || pivot == "podcasts" {
		// TODO(mygo 1.0): shelves reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
		shelves(f.podcasts, func(sh libraryShelf, key string) {
			for i, p := range sh.podcasts {
				s.podcastTile(key+"-"+count(i), p)
			}
		})
	}
	if pivot != "all" && pivot != "songs" && pivot != "videos" && shelfCount(map[string][]libraryShelf{
		"albums": f.albums, "artists": f.artists, "playlists": f.playlists, "podcasts": f.podcasts}[pivot]) == 0 {
		s.emptyLine(locales.SearchLibraryNone())
	}
}

// searchTitle is the name of a kind of list as a shelf of All shows it.
func searchTitle(kind string) string {
	switch kind {
	case "artists":
		return locales.SearchArtists()
	case "albums":
		return locales.SearchAlbums()
	case "playlists":
		return locales.SearchPlaylists()
	}
	return locales.LibraryPodcasts()
}

// unreadLine tells how many lists of the services the search holds by
// their names only, as their tracks weren't read, with a way to read
// them; while they're read, how far it came.
func (s *shell) unreadLine() {
	l := &s.library
	k := &s.lk
	if len(l.unread) == 0 {
		return
	}
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Row().Style(style.Wrap(true), style.GapX(12), style.GapY(4), style.Align(style.Center)).Margin(0, 0, 16).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if l.readNow {
			ui.Spinner().Style(style.Width(16), style.Height(16)).Label(locales.SearchLibraryReading(numeral(max(l.total-len(l.unread), 0)), numeral(l.total)))
			return
		}
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.SearchLibraryUnread(len(l.unread))).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		// TODO(mygo 1.0): this handler changes l.readNow, l.total, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.button("library-read-now", locales.SearchLibraryReadNow(), false).OnClick(func() {
			l.readNow, l.total = true, len(l.unread)
			s.readLibraryLists()
		})
	})
}

// librarySuggested is how many of the library's songs the search box
// suggests.
const librarySuggested = 5

// libraryMatches puts the songs of the library that match q before the
// items the box suggests, five in all.
func (s *shell) libraryMatches(q string, items []media.Item) []media.Item {
	s.syncLibrary()
	songs := s.libraryFind(q, libsearch.BestMatch).songs
	songs = songs[:min(len(songs), librarySuggested)]
	out := make([]media.Item, 0, librarySuggested)
	for i := range songs {
		out = append(out, media.Item{Track: &songs[i]})
	}
	for _, it := range items {
		if len(out) == librarySuggested {
			break
		}
		out = append(out, it)
	}
	return out
}
