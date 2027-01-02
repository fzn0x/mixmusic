package main

// Downloads: the tracks, albums, playlists and mixes the user downloads to
// play without the network, their marks on the tracks' rows, and their
// page in the library.

import (
	"context"
	"errors"
	"fmt"
	"hash/maphash"
	"image"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/downloads"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// bigDownload is how many tracks, or bytes, a download takes before
// MixMusic asks first.
const (
	bigDownload      = downloads.BigCount
	bigDownloadBytes = downloads.BigBytes
)

// downloadable reports whether t downloads: a track of YouTube Music, or a
// Spotify track, as its recording there, but a live stream, which has no
// file to keep, once playback or a download found it live. A Spotify
// episode doesn't: it plays only from Spotify, as YouTube Music has no
// recording of it (#683).
func (s *shell) downloadable(t media.Track) bool {
	if t.Source == media.SourceSpotify && t.IsEpisode() {
		return false
	}
	return (t.Source == media.SourceYouTube || t.Source == media.SourceSpotify) && !s.kept.Live(t.ID)
}

// anyDownloadable reports whether a track of tracks downloads, at the cost
// of one, as a rule: for the head of a page, in each frame.
func (s *shell) anyDownloadable(tracks []media.Track) bool {
	for _, t := range tracks {
		if s.downloadable(t) {
			return true
		}
	}
	return false
}

// downloadableOf is the tracks of tracks that download.
func (s *shell) downloadableOf(tracks []media.Track) []media.Track {
	out := make([]media.Track, 0, len(tracks))
	for _, t := range tracks {
		if s.downloadable(t) {
			out = append(out, t)
		}
	}
	return out
}

// confirmDownload runs run, which downloads tracks, after asking when they
// are many, or take a gigabyte or so.
func (s *shell) confirmDownload(tracks []media.Track, run func()) {
	size, big := s.downloadSize(tracks)
	if !big {
		run()
		return
	}
	s.ask(locales.DownloadsConfirmTitle(len(tracks)), locales.DownloadsConfirmMessage(byteSize(size)),
		locales.DownloadsConfirmOK(), run)
}

// downloadSize is about how many bytes tracks take, downloaded, and
// whether they're as many, or as big, as MixMusic asks before downloading.
func (s *shell) downloadSize(tracks []media.Track) (size int64, big bool) {
	size = s.svc.Downloads.Estimate(tracks)
	return size, len(tracks) > bigDownload || size >= bigDownloadBytes
}

// download downloads tracks on their own, telling what downloads.
func (s *shell) download(tracks []media.Track) {
	tracks = s.downloadableOf(tracks)
	if len(tracks) == 0 {
		return
	}
	s.confirmDownload(tracks, func() {
		s.svc.Downloads.Add(tracks)
		msg := locales.DownloadsStarting(len(tracks))
		if len(tracks) == 1 {
			msg = locales.DownloadsStartingTrack(tracks[0].Title)
			if tracks[0].Source == media.SourceSpotify {
				msg = locales.DownloadsStartingTrackSpotify(tracks[0].Title)
			}
		}
		s.tell(notice(msg))
	})
}

// downloadItems are the items of a track's menu that download it, stop its
// download, or remove it.
func (s *shell) downloadItems(m *ui.Menu, t media.Track) {
	if !s.downloadable(t) {
		return
	}
	switch s.kept.State(t.ID).Kind {
	case downloads.Done:
		s.againItems(m, t)
		m.Item(locales.DownloadsMenuRemove()).OnClick(func() {
			s.svc.Downloads.Remove(t.ID)
			s.tell(notice(locales.DownloadsRemoved(t.Title)))
		})
	case downloads.Waiting, downloads.Downloading:
		m.Item(locales.DownloadsMenuCancel()).OnClick(func() {
			s.svc.Downloads.Remove(t.ID)
		})
	case downloads.Failed:
		m.Item(locales.DownloadsMenuRetry()).OnClick(func() {
			s.svc.Downloads.Retry(t.ID)
		})
		m.Item(locales.DownloadsMenuCancel()).OnClick(func() {
			s.svc.Downloads.Remove(t.ID)
		})
	default:
		m.Item(locales.DownloadsMenuDownload()).OnClick(func() {
			s.download([]media.Track{t})
		})
	}
}

// downloadHead is what downloads with an album, a playlist, a mix or the
// liked songs: the collection, and the tracks its page holds now.
type downloadHead struct {
	c      downloads.Collection
	tracks []media.Track
}

func albumDownload(a media.Album) *downloadHead {
	return &downloadHead{c: downloads.Collection{ID: "album:" + a.ID, Kind: "album", Title: a.Title, Source: a.Source,
		Artwork: a.Artwork, Total: a.TrackCount}, tracks: a.Tracks}
}

func playlistDownload(p media.Playlist) *downloadHead {
	kind := "playlist"
	if p.Source == media.SourceLocal {
		kind = "mix"
	}
	return &downloadHead{c: downloads.Collection{ID: "playlist:" + p.ID, Kind: kind, Title: p.Title, Source: p.Source,
		Artwork: p.Artwork, Total: p.TrackCount}, tracks: p.Tracks}
}

// likedDownload is the download of the liked songs. Its title is kept in
// the downloads' index as it was written, in English; collectionTitle
// says it in the app's language.
func likedDownload(liked []media.Track) *downloadHead {
	return &downloadHead{c: downloads.Collection{ID: "liked", Kind: "liked", Title: "Liked songs", Source: media.SourceLocal}, tracks: liked}
}

// collectionTitle is the title of a downloaded collection, as the
// downloads show it: the liked songs' in the app's language.
func collectionTitle(c downloads.Collection) string {
	if c.Kind == "liked" {
		return locales.DownloadsLikedSongs()
	}
	return c.Title
}

// downloadAction is where the download of a collection is, as its head's
// button and its menu say, and what choosing it does.
type downloadAction struct {
	label, item string
	done        bool
	run         func()
}

// downloadOf tells where the download of d is: not asked for, under way,
// missing tracks its page holds now, or done.
func (s *shell) downloadOf(d *downloadHead) downloadAction {
	v, held := s.kept.Collection(d.c.ID)
	title := collectionTitle(d.c)
	remove := func(question string) func() {
		return func() {
			s.ask(locales.DownloadsRemoveTitle(), question, locales.LibraryRemove(), func() {
				s.svc.Downloads.RemoveCollection(d.c.ID)
				s.tell(notice(locales.DownloadsRemoved(title)))
			})
		}
	}
	switch {
	case !held:
		return downloadAction{locales.DownloadsButtonDownload(), locales.DownloadsMenuDownload(), false, func() { s.downloadCollection(d) }}
	case v.Waiting > 0:
		return downloadAction{locales.DownloadsButtonProgress(v.Kept, len(v.Tracks)), locales.DownloadsMenuCancel(), false,
			remove(locales.DownloadsStopQuestion(title))}
	}
	if more := s.missing(d); more > 0 {
		return downloadAction{locales.DownloadsButtonMore(more), locales.DownloadsMenuMore(more), false,
			func() { s.downloadCollection(d) }}
	}
	return downloadAction{locales.DownloadsButtonDone(), locales.DownloadsMenuRemove(), true,
		remove(locales.DownloadsRemoveQuestion(title))}
}

// missingMemo is how many tracks of a page its download misses, as counted
// last: of the snapshot of version, for the tracks starting at first.
type missingMemo struct {
	version uint64
	first   *media.Track
	n, of   int
}

// missing counts the tracks of d's page, a collection downloaded, that its
// download doesn't hold or failed to download, which downloading it again
// downloads: once for each change of the downloads, not in each frame, as
// a playlist holds thousands. Those it holds that the page no longer does
// don't count, as downloading it again doesn't try them.
func (s *shell) missing(d *downloadHead) int {
	var first *media.Track
	if len(d.tracks) > 0 {
		first = &d.tracks[0]
	}
	v := s.kept.Version()
	if m, ok := s.missingMemos[d.c.ID]; ok && m.version == v && m.first == first && m.of == len(d.tracks) {
		return m.n
	}
	tracks := s.downloadableOf(d.tracks)
	n := s.kept.Missing(d.c.ID, tracks)
	for _, t := range tracks {
		if s.kept.State(t.ID).Kind == downloads.Failed {
			n++
		}
	}
	s.missingMemos[d.c.ID] = missingMemo{version: v, first: first, n: n, of: len(d.tracks)}
	return n
}

// downloadCollection downloads the tracks of d's page, as its collection.
func (s *shell) downloadCollection(d *downloadHead) {
	tracks := s.downloadableOf(d.tracks)
	if len(tracks) == 0 {
		s.tell(notice(locales.DownloadsNothing()))
		return
	}
	s.confirmDownload(tracks, func() {
		s.svc.Downloads.AddCollection(d.c, tracks)
		msg := locales.DownloadsCollection(collectionTitle(d.c))
		if d.c.Total > len(d.tracks) {
			msg = locales.DownloadsCollectionPartial(collectionTitle(d.c), len(d.tracks), d.c.Total)
		}
		s.tell(notice(msg))
	})
}

// downloadButton is the button of a collection's head that downloads it.
// The tracks added to the collection downloaded download first, as the
// page shows them (syncDownload).
func (s *shell) downloadButton(d *downloadHead) {
	s.syncDownload(d)
	// What it says and does follows the downloads: as they come, it stays
	// the button it was, which the pointer may be pressing.
	type face struct {
		label string
		done  bool
	}
	now := func() face {
		s.keptNow.Get()
		if !s.anyDownloadable(d.tracks) {
			return face{}
		}
		a := s.downloadOf(d)
		return face{a.label, a.done}
	}
	ui.DynamicOn(now, func(f face) {
		if f.label == "" {
			return
		}
		s.button("head-download", f.label, f.done).OnClick(func() { s.downloadOf(d).run() })
	})
}

// withDownload adds the download of d to menu, a collection's.
func (s *shell) withDownload(menu func(m *ui.Menu), d *downloadHead) func(m *ui.Menu) {
	return func(m *ui.Menu) {
		menu(m)
		if !s.anyDownloadable(d.tracks) {
			return
		}
		m.Separator()
		a := s.downloadOf(d)
		m.Item(a.item).OnClick(func() {
			a.run()
		})
	}
}

// downloadAlbum and downloadPlaylist fetch what a collection holds, and
// download it.
func (s *shell) downloadAlbum(id string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		a, err := s.svc.Catalog.Album(ctx, id)
		s.update(func() {
			if err != nil {
				s.tell(noticeOf(err))
				return
			}
			s.downloadAlbumOf(a)
		})
	}()
}

// downloadAlbumOf downloads the album a, as its page would.
func (s *shell) downloadAlbumOf(a media.Album) {
	a.Tracks = s.kept.AlbumTracks(a)
	s.downloadCollection(albumDownload(a))
}

func (s *shell) downloadPlaylist(id string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), wholeWait)
		defer cancel()
		p, err := s.svc.Catalog.Playlist(ctx, id)
		s.update(func() {
			if err != nil {
				s.tell(noticeOf(err))
				return
			}
			s.downloadCollection(playlistDownload(p))
		})
	}()
}

// offlineMarkOptions adjust how downloadMarkWith reserves space. Its zero
// value reserves the 14 px column only when downloads hold at least one track.
type offlineMarkOptions struct {
	// reserve keeps the 14 px column on rows with no offline mark even while
	// downloads are empty, so columnar lists stay aligned when any row of
	// the list is cached; nil for never.
	reserve func() bool
}

// downloadMark tells, after a track's source mark, where its offline copy is:
// downloaded, waiting, downloading as a ring that fills, failed, or cached
// offline. It takes its room in every row while downloads hold anything, and
// none otherwise. Screen readers read it in the row's name (offlineSays).
func (s *shell) downloadMark(key string, t media.Track, on bool) {
	s.downloadMarkWith(key, t, on, offlineMarkOptions{})
}

// downloadMarkWith is downloadMark with extra column-reservation options.
func (s *shell) downloadMarkWith(key string, t media.Track, on bool, o offlineMarkOptions) {
	var now *player.Source
	if on {
		now = s.playingSource(t)
	}
	s.drawOfflineMark(key, t, now, on, o.reserve != nil && o.reserve() || s.kept.Any()).AccessHidden(true)
}

// offlineSays tells in words what downloadMark shows of t, "" for nothing:
// its row's name says it (nameRow).
func (s *shell) offlineSays(t media.Track, on bool) string {
	s.keptNow.Get()
	s.cacheNow.Get()
	s.metered.Get()
	if !s.kept.Any() && !s.cacheSnap.Any() {
		return ""
	}
	var now *player.Source
	if on {
		now = s.playingSource(t)
	}
	return s.offlineWords(t, now)
}

// offlineWords are the words of the mark of t's offline copy, playing as now
// tells, with how far a download is.
func (s *shell) offlineWords(t media.Track, now *player.Source) string {
	st, sharedDone, cachedDone := s.offlineMark(t, now)
	switch {
	case st.Kind == downloads.Done, sharedDone:
		return locales.DownloadsMarkDone()
	case st.Kind == downloads.Waiting:
		return locales.DownloadsMarkWaiting()
	case st.Kind == downloads.Downloading:
		s.keptTick.Get()
		if at := s.kept.State(t.ID).Progress; at >= 0 {
			return locales.DownloadsMarkProgress(int(math.Round(at * 100)))
		}
		return locales.DownloadsDownloading()
	case st.Kind == downloads.Failed:
		return locales.DownloadsMarkFailed(downloadReason(st.Reason, st.Why))
	case cachedDone && s.set.CacheWithDownloads:
		return locales.DownloadsMarkCachedMerged()
	case cachedDone:
		return locales.DownloadsMarkCached()
	}
	return ""
}

// downloadMarkInline draws the same offline mark as downloadMark without
// reserving space when the track has no download or cache status.
func (s *shell) downloadMarkInline(key string, t media.Track, on bool) {
	s.drawOfflineMark(key, t, s.playingSource(t), on, false)
}

// markRoom is whether a list keeps the offline-mark column, of all its rows
// as they are while they don't play, and what that answer came of: the
// list, as its length and the hash of its IDs tell, the cache as its
// version tells, the recordings matched to other services' tracks as their
// version tells, the sign-in to the music server and the plugins' sources
// and what they found last as their version tells, and the settings that
// pick which copy of a track plays: what TrackCacheKeys reads.
//
// The list is hashed, not known by its slice: some callers build theirs
// each frame (the history, the stats' top songs), and a new slice would
// look every row up again each frame; and a list of the same length and
// ends, as a top ten that reloads, may hold other songs between them.
// Hashing IDs costs more than looking up only the rows near the view, in a
// very long list, but far less than looking every row's copies up.
//
// The track playing is left out of it, so that a new song looks no row up
// again: downloadMarkRoom adds its mark, as it plays, each frame. When it's
// the only row with a mark as it doesn't play, and has none as it plays,
// the column stays, blank, which keeps the rows in line.
//
// One more thing TrackCacheKeys reads is left out: with an Audio language
// set, the streams the resolver knows, which it learns as songs play. An
// answer may be late for it until the cache, the list or the settings
// change: a song newly cached changes the cache's version, but one played
// from a copy cached already changes nothing.
type markRoom struct {
	n             int
	ids           uint64
	cache         uint64
	matches       uint64
	sources       uint64
	language      string
	surround      bool
	surroundAside bool
	serverQuality int
	metered       bool
	room          bool
}

// markRoomsMax is how many lists' markRoom the shell keeps; past it, it
// starts again.
const markRoomsMax = 64

// downloadMarkRoom reports whether the columnar list keyed key, showing
// tracks, should reserve the offline-mark column: always when downloads
// exist, and otherwise only when at least one of all its tracks, not only
// those near the view, has an offline mark, so the column doesn't come and
// go as the list scrolls (#1370). The answer of the rows as they don't
// play is kept while what it came of stays the same (markRoom); the track
// playing, when the list has it, adds its mark as it plays.
func (s *shell) downloadMarkRoom(key string, tracks []media.Track, curID string, hasCur bool) bool {
	if s.kept.Any() {
		return true
	}
	if !s.cacheSnap.Any() {
		return false
	}
	ids, hasCurRow := trackIDsHash(tracks, curID, hasCur)
	metered := s.svc.System.Metered()
	want := markRoom{
		n:             len(tracks),
		ids:           ids,
		cache:         s.cacheSnap.Version(),
		matches:       s.svc.System.MatchesVersion(),
		sources:       s.svc.System.SourcesVersion(),
		language:      s.set.AudioLanguage,
		surround:      s.set.Surround,
		surroundAside: s.svc.System.SurroundAside(s.set),
		serverQuality: s.set.ServerQualityIn(metered),
		metered:       metered,
	}
	// The playing track's source is nil until the player knows it, and its
	// mark may change when it comes.
	curMark := false
	if hasCurRow {
		if cur, ok := s.st.Current(); ok && cur.Track.ID == curID {
			curMark = s.hasOfflineMark(cur.Track, s.playingSource(cur.Track))
		}
	}
	at := s.pagePath + " " + key
	if had, ok := s.markRooms[at]; ok {
		room := had.room
		if had.room = false; had == want {
			return room || curMark
		}
	}
	want.room = s.anyOfflineMark(tracks)
	if s.markRooms == nil || len(s.markRooms) >= markRoomsMax {
		s.markRooms = map[string]markRoom{}
	}
	s.markRooms[at] = want
	return want.room || curMark
}

// markRoomNow is downloadMarkRoom as the rows of the list follow it: as the
// player learns the source of what plays, and as the downloads, the cache,
// the settings and the connection change.
func (s *shell) markRoomNow(key string, tracks []media.Track) func() bool {
	pg := s.cur
	return ui.NewMemo(func() (room bool) {
		s.play.Get()
		s.keptNow.Get()
		s.cacheNow.Get()
		s.prefs.Get()
		s.metered.Get()
		s.inPage(pg, func() {
			cur, playing := s.st.Current()
			room = s.downloadMarkRoom(key, tracks, cur.Track.ID, playing)
		})
		return room
	}).Get
}

// markRoomSeed seeds trackIDsHash.
var markRoomSeed = maphash.MakeSeed()

// trackIDsHash is a hash of the IDs of tracks, in order, and whether one of
// them is curID, while hasCur.
//
// Each ID is hashed alone, and the hashes are folded in order as FNV-1a
// folds bytes, which costs less than streaming the IDs through one hash.
func trackIDsHash(tracks []media.Track, curID string, hasCur bool) (hash uint64, hasCurRow bool) {
	const offset, prime = 14695981039346656037, 1099511628211
	hash = offset
	for _, t := range tracks {
		hash = (hash ^ maphash.String(markRoomSeed, t.ID)) * prime
		if hasCur && t.ID == curID {
			hasCurRow = true
		}
	}
	return hash, hasCurRow
}

// anyOfflineMark reports whether any of tracks has an offline mark, as it
// has while it doesn't play.
func (s *shell) anyOfflineMark(tracks []media.Track) bool {
	for _, t := range tracks {
		if s.hasOfflineMark(t, nil) {
			return true
		}
	}
	return false
}

// hasOfflineMark reports whether t, playing as now tells, has an offline
// mark.
func (s *shell) hasOfflineMark(t media.Track, now *player.Source) bool {
	st, sharedDone, cachedDone := s.offlineMark(t, now)
	return st.Kind != downloads.None || sharedDone || cachedDone
}

func (s *shell) offlineMark(t media.Track, now *player.Source) (st downloads.TrackState, sharedDone, cachedDone bool) {
	st = s.kept.State(t.ID)
	if st.Kind != downloads.None {
		return st, false, false
	}
	audioKey, cacheKey := s.svc.System.TrackCacheKeys(t, now, s.cacheSnap, s.set)
	switch {
	case audioKey != "" && s.kept.HasVideo(audioKey):
		return st, true, false
	case cacheKey != "" && s.cacheSnap.Has(cacheKey):
		return st, false, true
	default:
		return st, false, false
	}
}

// drawOfflineMark draws the mark of t's offline copy, and returns its box: no
// element where it has none and reserve doesn't keep its room.
func (s *shell) drawOfflineMark(key string, t media.Track, now *player.Source, on, reserve bool) (box ui.Element) {
	// The mark follows the downloads, the cache and the connection, as the
	// row's binding that makes it reads them.
	s.keptNow.Get()
	s.cacheNow.Get()
	s.metered.Get()
	if !s.kept.Any() && !s.cacheSnap.Any() {
		return box
	}
	st, sharedDone, cachedDone := s.offlineMark(t, now)
	marked := st.Kind != downloads.None || sharedDone || cachedDone
	if !reserve && !marked {
		return box
	}
	k := &s.lk
	box = ui.Box().Key(key).Style(style.Width(14), style.Height(14), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center))
	// The current row is flooded with the accent, or, with tonal controls,
	// filled quieter: the mark takes the inks that read there, as the
	// source mark does.
	ink, track, accent, danger := k.muted, k.muted.Alpha(0.5), k.accent, k.danger
	switch {
	case on && k.tonal:
		ink, track, accent = k.selectedSub, k.selectedSub.Alpha(0.4), k.selectedText
	case on:
		ink, track, accent, danger = k.accentText, k.accentText.Alpha(0.4), k.accentText, k.accentText
	}
	if marked {
		words := func() string { return s.offlineWords(t, now) }
		box.Label(words).Tooltip(words)
	}
	switch {
	case st.Kind == downloads.Done:
		box.Children(func() {
			ui.Icon(icon("download")).Style(style.FontSize(13), style.TextColor(ink))
		})
	case st.Kind == downloads.Waiting:
		box.Draw(func(p *ui.Painter, r ui.Rect) {
			var ring ui.Path
			ring.Circle(r.X+7, r.Y+7, 5.5)
			p.StrokePath(&ring, 1.5, track)
		})
	case st.Kind == downloads.Downloading:
		ui.Effect(func() { s.keptTick.Get(); box.Repaint() })
		box.Draw(func(p *ui.Painter, r ui.Rect) {
			v := float32(max(s.kept.State(t.ID).Progress, 0.04))
			var ring, arc ui.Path
			ring.Circle(r.X+7, r.Y+7, 5.5)
			p.StrokePath(&ring, 1.5, track)
			circleFromTop(&arc, r.X+7, r.Y+7, 5.5)
			arc.Trim(0, v)
			p.StrokePath(&arc, 1.5, accent)
		})
	case st.Kind == downloads.Failed:
		box.Children(func() {
			ui.Icon(icon("alert")).Style(style.FontSize(13), style.TextColor(danger))
		})
	case sharedDone:
		box.Children(func() {
			ui.Icon(icon("download")).Style(style.FontSize(13), style.TextColor(ink.Alpha(s.lk.quiet(0.8))))
		})
	case cachedDone:
		box.Children(func() {
			ui.Icon(icon("cached")).Style(style.FontSize(13), style.TextColor(ink.Alpha(s.lk.quiet(0.8))))
		})
	}
	return box
}

// circleFromTop adds a circle to p, drawn clockwise from its top, as a
// ring of progress fills.
func circleFromTop(p *ui.Path, cx, cy, r float32) {
	const k = 0.5522847498
	p.MoveTo(cx, cy-r)
	p.CubeTo(cx+r*k, cy-r, cx+r, cy-r*k, cx+r, cy)
	p.CubeTo(cx+r, cy+r*k, cx+r*k, cy+r, cx, cy+r)
	p.CubeTo(cx-r*k, cy+r, cx-r, cy+r*k, cx-r, cy)
	p.CubeTo(cx-r, cy-r*k, cx-r*k, cy-r, cx, cy-r)
}

// downloadsView is the downloaded tracks the page lists, as made last: of
// the snapshot of version, all of them or those of the collection of.
type downloadsView struct {
	version uint64
	of      string
	tracks  []media.Track
}

// downloadedTracks returns the tracks downloaded, or those of the
// collection the page shows, made again only once the downloads change.
func (s *shell) downloadedTracks() []media.Track {
	v := s.kept.Version()
	if s.downloadsList.version == v && s.downloadsList.of == s.downloadsOf && s.downloadsList.tracks != nil {
		return s.downloadsList.tracks
	}
	// Episodes list in Library › Podcasts (episodedownloads.go).
	tracks := slices.DeleteFunc(slices.Clone(s.kept.Tracks()), media.Track.IsEpisode)
	if col, ok := s.kept.Collection(s.downloadsOf); ok {
		tracks = make([]media.Track, 0, len(col.Tracks))
		for _, id := range col.Tracks {
			if t, ok := s.kept.Track(id); ok {
				tracks = append(tracks, t)
			}
		}
	}
	if tracks == nil {
		tracks = []media.Track{}
	}
	s.downloadsList = downloadsView{version: v, of: s.downloadsOf, tracks: tracks}
	return tracks
}

// downloadsLibrary is the library's downloads: what they hold and where,
// what downloads, the albums, playlists and mixes downloaded, and every
// track.
func (s *shell) downloadsLibrary() {
	// The page is made again as what the downloads hold or their state
	// changes; how far those under way came shows in their own texts.
	type shown struct {
		version       uint64
		hold, problem string
		paused        bool
		waiting, done int
	}
	pg := s.cur
	var last shown
	made := false
	ui.DynamicOn(func() shown {
		if made && s.heldForShelf(pg) {
			return last
		}
		s.keptNow.Get()
		s.cacheNow.Get()
		st := s.kept.Status()
		last, made = shown{version: s.kept.Version(), hold: st.Hold, problem: st.Problem, paused: st.Paused, waiting: st.Waiting, done: st.BatchDone}, true
		return last
	}, func(shown) {
		// The settings make it again too.
		s.inPage(pg, func() { s.island(s.downloadsPage) })
	})
}

func (s *shell) downloadsPage() {
	k := &s.lk
	st := s.kept.Status()
	if _, ok := s.kept.Collection(s.downloadsOf); !ok {
		s.downloadsOf = ""
	}
	problem := func() {
		if st.Problem != "" {
			s.alert(locales.DownloadsProblemTitle(), locales.DownloadsProblemMessage(downloadHold(st)), nil).Style(style.Margin(0, 0, 32))
		}
	}
	if st.Tracks == 0 && st.Waiting == 0 && st.Failed == 0 {
		// A folder that can't be reached tells nothing of what it holds.
		if st.Problem == "" {
			ui.Text(k.words(locales.DownloadsEmptyTitle())).Style(style.FontSize(k.bigSize()), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.TextColor(k.accent))
			ui.Text(locales.DownloadsEmptyLine()).
				Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())), style.MaxWidth(640)).Style(style.Margin(0, 0, 24))
		}
		s.downloadsFolderLine(st)
		problem()
		// The tracks of the offline cache show without downloads too.
		s.cachedSection()
		return
	}
	s.downloadsFolderLine(st)
	problem()
	if st.Waiting > 0 || st.Failed > 0 {
		s.downloadQueue(st)
	}
	if cols := s.kept.Collections(); len(cols) > 0 {
		s.shelf("downloaded", locales.DownloadsShelfAlbums(), func() {
			n := len(cols)
			s.nearShelfTiles("downloaded", n, func(i int) {
				s.downloadedTile("downloaded-"+count(i), cols[i])
			})
		})
	}
	tracks := s.downloadedTracks()
	title := locales.DownloadsTracks()
	if col, ok := s.kept.Collection(s.downloadsOf); ok {
		title = collectionTitle(col.Collection)
	}
	s.sectionHead(title, func() {
		if s.downloadsOf != "" {
			s.link("downloads-all", locales.DownloadsShowAll(), func() {
				s.downloadsOf = ""
				s.touch()
			})
		}
	})
	if len(tracks) > 0 {
		ui.Row().Style(style.Gap(8), style.Margin(0, 0, 16)).Children(func() {
			s.button("downloads-play", locales.LibraryPlay(), true).OnClick(func() {
				s.p.PlayAll(tracks, false)
			})
			s.button("downloads-shuffle", locales.LibraryShuffle(), false).OnClick(func() {
				s.shuffled(tracks)
			})
		})
	}
	s.trackTools("downloads", "list", tracks, func(view trackView) {
		empty := locales.DownloadsNothingHere()
		if q := s.searching("downloads"); q != "" {
			empty = locales.DownloadsNoMatch(q)
		}
		s.trackList("downloads", view.tracks, trackListOptions{art: true, album: true, where: s.keptQuality, name: title, empty: empty})
	})
	if st.Tracks > 0 {
		ui.Row().Style(style.Margin(32, 0, 0)).Children(func() {
			s.button("downloads-remove-all", locales.DownloadsRemoveAll(), false).OnClick(func() {
				s.ask(locales.DownloadsRemoveAll(), locales.DownloadsRemoveAllQuestion(st.Tracks, byteSize(st.Bytes)),
					locales.LibraryRemove(), func() {
						s.svc.Downloads.RemoveAll()
						s.tell(notice(locales.DownloadsRemovedAll()))
					})
			})
		})
	}
	s.cachedSection()
}

// downloadsFolderLine tells what the downloads hold and where, with links
// to their folder and their settings, and one that downloads them again in the
// quality the settings now ask for.
func (s *shell) downloadsFolderLine(st downloads.Status) {
	k := &s.lk
	ui.Row().Style(style.Gap(16), style.Wrap(true), style.Align(style.Center), style.Margin(0, 0, 24)).Children(func() {
		ui.Text(locales.DownloadsFolderLine(st.Tracks, byteSize(st.Bytes), st.Folder)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MinWidth(0))
		if opensFolders() {
			s.link("downloads-open", locales.DownloadsOpenFolder(), s.openDownloads)
		}
		s.link("downloads-settings", locales.DownloadsSettings(), func() {
			s.navigate("/settings/playback")
		})
		s.againLink()
	})
}

// openDownloads opens the folder of the downloads in the file manager.
func (s *shell) openDownloads() {
	go func() {
		if err := s.svc.Downloads.OpenFolder(); err != nil {
			s.update(func() { s.tell(noticeOf(err)) })
		}
	}()
}

// downloadQueue shows what downloads: how far they came, each under way and
// next with a way to stop it, and those that failed, with why.
func (s *shell) downloadQueue(st downloads.Status) {
	k := &s.lk
	ui.Column().Style(style.Margin(0, 0, 48)).Children(func() {
		s.sectionHead(locales.DownloadsDownloading(), func() {
			if st.Waiting > 0 {
				label := locales.DownloadsPause()
				if st.Paused {
					label = locales.DownloadsResume()
				}
				s.link("downloads-pause", label, func() {
					s.svc.Downloads.SetPaused(!st.Paused)
				})
				s.link("downloads-cancel", locales.DownloadsCancelAll(), func() {
					s.ask(locales.DownloadsCancelAllTitle(), locales.DownloadsCancelAllQuestion(), locales.DownloadsStop(), s.svc.Downloads.CancelAll)
				})
			}
			if st.Failed > 0 {
				s.link("downloads-retry", locales.DownloadsRetryFailed(), func() {
					s.svc.Downloads.RetryFailed()
				})
			}
		})
		if st.Waiting > 0 {
			total := st.BatchDone + st.Waiting
			ui.Row().Style(style.Gap(12), style.Align(style.Center), style.Margin(0, 0, 12)).Children(func() {
				ui.ProgressBar(float64(st.BatchDone)/float64(total)).Style(style.Width(240), style.Shrink(1), style.MinWidth(0)).Label(locales.DownloadsProgressLabel())
				ui.Text(locales.DownloadsBatchCount(st.BatchDone, total)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.FontFeatures("tnum"), style.NoShrink(true))
			})
		}
		if st.Hold != "" {
			ui.Text(downloadHold(st)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(720), style.Margin(0, 0, 12))
		}
		for _, j := range st.Jobs {
			s.jobRow(j)
		}
		if listed := len(st.Jobs); st.Waiting > listed {
			ui.Text(k.sentence(locales.DownloadsAndMore(st.Waiting-listed))).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Padding(8, 8))
		}
		for _, j := range st.FailedJobs {
			s.jobRow(j)
		}
	})
}

// jobRow is a track that downloads, waits to, or failed.
func (s *shell) jobRow(j downloads.Job) {
	k := &s.lk
	t := j.Track
	failed := s.kept.JobState(t.ID).Kind == downloads.Failed
	// The status follows how far the download came.
	status := func() string {
		s.keptTick.Get()
		switch st := s.kept.JobState(t.ID); st.Kind {
		case downloads.Downloading:
			switch {
			case j.Phase != "":
				return downloadPhase(j.Phase)
			case st.Progress >= 0:
				return fmt.Sprintf("%d%%", int(math.Round(st.Progress*100)))
			}
			return locales.DownloadsStatusDownloading()
		case downloads.Failed:
			return locales.DownloadsStatusFailed(downloadReason(st.Reason, st.Why))
		}
		return locales.DownloadsStatusWaiting()
	}
	// Large text on a phone leaves the title no room beside the status, which
	// goes under it, whole.
	under := s.phone.on && k.large()
	ink := k.muted
	if failed {
		ink = k.danger
	}
	told := func() ui.Element {
		return ui.Text(func() string { return k.sentence(status()) }).Style(style.FontSize(k.smallSize()), style.TextColor(ink))
	}
	row := ui.Row().Key("job-"+t.ID).Style(style.Height(k.tall(56, k.bodySize(), k.smallSize())), style.Padding(0, 8), style.Gap(12), style.Align(style.Center))
	if under {
		row.Style(style.Height(style.Auto), style.Padding(6, 8))
	}
	row.Children(func() {
		s.cover("job-cover-"+t.ID, t.Artwork, 40, false)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(t.Title).Style(style.FontSize(k.bodySize()), k.rowName())
			ui.Text(names(t.Artists)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
			if under {
				told()
			}
		})
		if !under {
			told().Style(style.MaxWidth(360), style.MaxLines(2), style.Shrink(1))
		}
		if failed {
			s.link("job-retry-"+t.ID, locales.DownloadsRetry(), func() {
				s.svc.Downloads.Retry(t.ID)
			})
		}
		s.iconButton("job-cancel-"+t.ID, "close", locales.DownloadsCancelOne(t.Title), false, 14).OnClick(func() {
			// One downloaded keeps its file, though its row still shows as its
			// download ends.
			if j.Again || s.kept.State(t.ID).Kind == downloads.Done {
				s.svc.Downloads.KeepAsIs(t.ID)
				return
			}
			s.svc.Downloads.Remove(t.ID)
		})
	})
}

// downloadedTile is an album, a playlist or a mix downloaded, which shows
// its tracks below when chosen.
func (s *shell) downloadedTile(key string, v downloads.CollectionView) {
	var sub string
	switch {
	case v.Kept < len(v.Tracks) && v.Total > len(v.Tracks):
		sub = locales.DownloadsTileKeptOfTotal(v.Kept, len(v.Tracks), v.Total)
	case v.Kept < len(v.Tracks):
		sub = locales.DownloadsTileKept(v.Kept, len(v.Tracks))
	case v.Total > len(v.Tracks):
		sub = locales.DownloadsTileTracksOfTotal(len(v.Tracks), v.Total)
	default:
		sub = locales.DownloadsTileTracks(len(v.Tracks))
	}
	art := v.Artwork
	s.artTile(key, art, collectionTitle(v.Collection), sub, v.Source, false, s.downloadsOf == v.ID, true, func(m *ui.Menu) {
		m.Item(locales.DownloadsMenuShowTracks()).OnClick(func() {
			s.downloadsOf = v.ID
			s.touch()
		})
		m.Item(locales.DownloadsMenuRemove()).OnClick(func() {
			s.ask(locales.DownloadsRemoveTitle(), locales.DownloadsRemoveQuestion(collectionTitle(v.Collection)),
				locales.LibraryRemove(), func() { s.svc.Downloads.RemoveCollection(v.ID) })
		})
	}, func() {
		// Opened, it shows its tracks, or all of them once shown.
		if s.downloadsOf == v.ID {
			s.downloadsOf = ""
		} else {
			s.downloadsOf = v.ID
		}
		s.touch()
	}, func() {
		var tracks []media.Track
		for _, id := range v.Tracks {
			if t, ok := s.kept.Track(id); ok {
				tracks = append(tracks, t)
			}
		}
		if len(tracks) > 0 {
			s.p.PlayAll(tracks, false)
		}
	})
}

func init() { addSettings("playback", 80, (*shell).downloadSettings) }

// downloadSettings show the downloads in Settings › Playback: what they
// hold, their folder, and whether they go on over a metered connection.
func (s *shell) downloadSettings() {
	k := &s.lk
	s.group(locales.DownloadSettingsTitle(), func() {
		st := s.kept.Status()
		s.row(locales.DownloadSettingsTitle(), locales.DownloadSettingsLine(st.Tracks, byteSize(st.Bytes)), func() {
			s.button("show-downloads", locales.DownloadSettingsShow(), false).Label(locales.DownloadSettingsShowLabel()).OnClick(func() {
				s.navigate("/library/downloads")
			})
		}, "offline")
		folder, def := st.Folder, s.svc.Downloads.Default()
		// The downloads folder of a phone, a tablet or a TV is MixMusic's
		// own: its path says nothing, so only a problem or a move shows
		// (#1401).
		if opensFolders() || st.Problem != "" || s.movingDownloads {
			s.rowWith(locales.DownloadSettingsFolder(), func() {
				if opensFolders() {
					ui.Text(folder)
				}
				switch {
				case st.Problem == "":
				case opensFolders():
					ui.Text(locales.DownloadSettingsProblem(downloadHold(st)))
				default:
					// Without the path before it, the problem is a sentence.
					ui.Text(downloadHold(st))
				}
			}, func() {
				if s.movingDownloads {
					v := -1.0
					if s.moveTotal > 0 {
						v = float64(s.moveDone) / float64(s.moveTotal)
					}
					ui.ProgressBar(v).Style(style.Width(160)).Label(locales.DownloadSettingsMoving())
					ui.Text(k.sentence(locales.DownloadSettingsMovingNow())).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
					return
				}
				// A phone keeps the downloads in MixMusic's own folder, which
				// no file manager shows, and no picker gives another (#893).
				if !opensFolders() {
					return
				}
				s.button("downloads-folder-open", locales.DownloadSettingsOpen(), false).Label(locales.DownloadSettingsOpenLabel()).OnClick(func() {
					s.openDownloads()
				})
				s.button("downloads-folder-change", locales.DownloadSettingsChange(), false).Label(locales.DownloadSettingsChangeLabel()).Disabled(s.cache.moving).OnClick(func() {
					s.chooseDownloadsFolder(st)
				})
				if !samePath(folder, def) && !s.cache.moving {
					s.link("downloads-folder-default", locales.DownloadSettingsUseDefault(), func() {
						s.askMoveDownloads(def, st)
					})
				}
			}, folder, st.Problem)
		}
		// An Android phone, tablet or TV with an SD card in keeps them on
		// it, or on itself (#1440).
		s.downloadPlaceRow(st)
		// A phone's metered connection is its mobile data, which its
		// downloads wait out at first, for Wi-Fi (#905).
		metered, meteredDesc := locales.DownloadSettingsMetered(), locales.DownloadSettingsMeteredDesc()
		if onPhone {
			metered, meteredDesc = locales.DownloadSettingsMobileData(), locales.DownloadSettingsMobileDataDesc()
		}
		s.row(metered, meteredDesc, func() {
			s.toggle(func(st *settings.Settings) *bool { return &st.DownloadOnMetered }, metered).Key("download-metered")
		})
		s.settingsOf(downloadRows)
	})
}

// downloadRows are the rows of Settings › Playback › Downloads that
// register from their features' files, after its own.
const downloadRows = "playback › Downloads"

// samePath reports whether two folders are the same, as their names tell:
// regardless of case on Windows.
func samePath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// chooseDownloadsFolder asks for the folder to move the downloads to.
func (s *shell) chooseDownloadsFolder(st downloads.Status) {
	go func() {
		dir, err := s.svc.Downloads.ChooseFolder(s.win)
		s.update(func() {
			switch {
			case err != nil:
				s.tell(noticeOf(err))
			case dir != "":
				s.askMoveDownloads(dir, st)
			}
		})
	}()
}

// askMoveDownloads asks before moving the downloads to dir, when there are
// some to move.
func (s *shell) askMoveDownloads(dir string, st downloads.Status) {
	tracks, size := st.Tracks, st.Bytes
	if s.set.CacheWithDownloads {
		use := s.svc.System.CacheUsage()
		tracks += use.Tracks
		size += use.Bytes
	}
	if tracks == 0 && st.Waiting == 0 {
		s.moveDownloads(dir)
		return
	}
	s.ask(locales.DownloadsMoveTitle(), locales.DownloadsMoveQuestion(tracks, byteSize(size), dir),
		locales.DownloadsMove(), func() { s.moveDownloads(dir) })
}

// moveDownloads moves the downloads to dir, showing how far it came, and
// keeps their folder in the settings once moved, on the main thread: the
// settings the window saves are its own copy.
func (s *shell) moveDownloads(dir string) {
	s.movingDownloads, s.moveDone, s.moveTotal = true, 0, 0
	go func() {
		got, err := s.svc.Downloads.Move(context.Background(), dir, func(done, total int64) {
			s.update(func() { s.moveDone, s.moveTotal = done, total })
		})
		s.update(func() {
			s.movingDownloads = false
			if err != nil {
				s.tell(noticeOf(errors.New(locales.DownloadsMoveFailed(downloadMoveError(err)))))
				return
			}
			s.set.DownloadsFolder = got
			s.save()
			s.tell(notice(locales.DownloadsMovedTo(s.svc.Downloads.Folder())))
		})
	}()
}

// keptArt is the covers the downloads keep, which show without the
// network, else the covers of src.
type keptArt struct {
	local func(url string) (string, bool)
	src   artSource
}

func (k keptArt) Image(ctx context.Context, rawURL string) (image.Image, error) {
	if p, ok := k.local(rawURL); ok {
		if f, err := os.Open(p); err == nil {
			img, _, err := image.Decode(f)
			f.Close()
			if err == nil {
				return img, nil
			}
		}
	}
	return k.src.Image(ctx, rawURL)
}

// followNetwork tells once the network goes, while the downloads hold
// something, that they still play, and asks for the pictures again as it is
// back.
func (s *shell) followNetwork(online bool) {
	if online {
		s.askVideosAgain()
		// The switch looks again for the song that plays, though its lookup
		// failed as the network went.
		if cur, ok := s.st.Current(); ok {
			s.svc.Player.LookAgain(cur.Track)
		}
		s.videoAsked = ""
		s.videoAgain.Set(s.videoAgain.Peek() + 1)
	}
	if online || s.svc.Downloads.Snapshot().Status().Tracks == 0 {
		return
	}
	s.tellAction(actionToast{locales.DownloadsOffline(), locales.DownloadsOfflineAction(),
		func() { s.navigate("/library/downloads") }})
}
