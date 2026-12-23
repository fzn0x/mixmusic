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
		s.notes = append(s.notes, notice(msg))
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
		// TODO(mygo 1.0): this handler changes s.notes, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		m.Item(locales.DownloadsMenuRemove()).OnClick(func() {
			s.svc.Downloads.Remove(t.ID)
			s.notes = append(s.notes, notice(locales.DownloadsRemoved(t.Title)))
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
				s.notes = append(s.notes, notice(locales.DownloadsRemoved(title)))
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
		s.notes = append(s.notes, notice(locales.DownloadsNothing()))
		return
	}
	s.confirmDownload(tracks, func() {
		s.svc.Downloads.AddCollection(d.c, tracks)
		msg := locales.DownloadsCollection(collectionTitle(d.c))
		if d.c.Total > len(d.tracks) {
			msg = locales.DownloadsCollectionPartial(collectionTitle(d.c), len(d.tracks), d.c.Total)
		}
		s.notes = append(s.notes, notice(msg))
	})
}

// downloadButton is the button of a collection's head that downloads it.
// The tracks added to the collection downloaded download first, as the
// page shows them (syncDownload).
func (s *shell) downloadButton(d *downloadHead) {
	s.syncDownload(d)
	a := s.downloadOf(d)
	s.button("head-download", a.label, a.done).OnClick(func() {
		a.run()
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
		// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
		if a := s.downloadOf(d); m.Item(a.item).Chosen() {
			a.run()
		}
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
				s.notes = append(s.notes, noticeOf(err))
				return
			}
			s.downloadCollection(albumDownload(a))
		})
	}()
}

func (s *shell) downloadPlaylist(id string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), wholeWait)
		defer cancel()
		p, err := s.svc.Catalog.Playlist(ctx, id)
		s.update(func() {
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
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
	// the list is cached.
	reserve bool
}

// downloadMark tells, after a track's source mark, where its offline copy is:
// downloaded, waiting, downloading as a ring that fills, failed, or cached
// offline. It takes its room in every row while downloads hold anything, and
// none otherwise.
func (s *shell) downloadMark(key string, t media.Track, on bool) {
	s.downloadMarkWith(key, t, on, offlineMarkOptions{})
}

// downloadMarkWith is downloadMark with extra column-reservation options.
func (s *shell) downloadMarkWith(key string, t media.Track, on bool, o offlineMarkOptions) {
	var now *player.Source
	if on {
		now = s.playingSource(t)
	}
	s.drawOfflineMark(key, t, now, on, o.reserve || s.kept.Any())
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
	serverQuality int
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
	want := markRoom{
		n:             len(tracks),
		ids:           ids,
		cache:         s.cacheSnap.Version(),
		matches:       s.svc.System.MatchesVersion(),
		sources:       s.svc.System.SourcesVersion(),
		language:      s.set.AudioLanguage,
		surround:      s.set.Surround,
		serverQuality: s.set.ServerQuality,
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

func (s *shell) drawOfflineMark(key string, t media.Track, now *player.Source, on, reserve bool) {
	if !s.kept.Any() && !s.cacheSnap.Any() {
		return
	}
	st, sharedDone, cachedDone := s.offlineMark(t, now)
	if !reserve && st.Kind == downloads.None && !sharedDone && !cachedDone {
		return
	}
	k := &s.lk
	box := ui.Box().Key(key).Style(style.Width(14), style.Height(14), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center))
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
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case st.Kind == downloads.Done:
		box.Label(locales.DownloadsMarkDone()).Tooltip(locales.DownloadsMarkDone()).Children(func() {
			// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(icon("download")).Style(style.FontSize(13), style.TextColor(ink))
		})
	case st.Kind == downloads.Waiting:
		box.Label(locales.DownloadsMarkWaiting()).Tooltip(locales.DownloadsMarkWaiting()).Draw(func(p *ui.Painter, r ui.Rect) {
			var ring ui.Path
			ring.Circle(r.X+7, r.Y+7, 5.5)
			p.StrokePath(&ring, 1.5, track)
		})
	case st.Kind == downloads.Downloading:
		label := locales.DownloadsDownloading()
		if st.Progress >= 0 {
			label = locales.DownloadsMarkProgress(int(math.Round(st.Progress * 100)))
		}
		v := float32(max(st.Progress, 0.04))
		box.Label(label).Tooltip(label).Draw(func(p *ui.Painter, r ui.Rect) {
			var ring, arc ui.Path
			ring.Circle(r.X+7, r.Y+7, 5.5)
			p.StrokePath(&ring, 1.5, track)
			circleFromTop(&arc, r.X+7, r.Y+7, 5.5)
			arc.Trim(0, v)
			p.StrokePath(&arc, 1.5, accent)
		})
	case st.Kind == downloads.Failed:
		label := locales.DownloadsMarkFailed(downloadReason(st.Reason, st.Why))
		box.Label(label).Tooltip(label).Children(func() {
			// TODO(mygo 1.0): .TextColor(danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(icon("alert")).Style(style.FontSize(13), style.TextColor(danger))
		})
	case sharedDone:
		box.Label(locales.DownloadsMarkDone()).Tooltip(locales.DownloadsMarkDone()).Children(func() {
			// TODO(mygo 1.0): .TextColor(ink.Alpha(0.8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(icon("download")).Style(style.FontSize(13), style.TextColor(ink.Alpha(0.8)))
		})
	case cachedDone:
		label := locales.DownloadsMarkCached()
		if s.set.CacheWithDownloads {
			label = locales.DownloadsMarkCachedMerged()
		}
		box.Label(label).Tooltip(label).Children(func() {
			// TODO(mygo 1.0): .TextColor(ink.Alpha(0.8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(icon("cached")).Style(style.FontSize(13), style.TextColor(ink.Alpha(0.8)))
		})
	}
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
	k := &s.lk
	st := s.kept.Status()
	if _, ok := s.kept.Collection(s.downloadsOf); !ok {
		s.downloadsOf = ""
	}
	problem := func() {
		if st.Problem != "" {
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			s.alert(locales.DownloadsProblemTitle(), locales.DownloadsProblemMessage(downloadHold(st)), nil).Margin(0, 0, 32)
		}
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if st.Tracks == 0 && st.Waiting == 0 && st.Failed == 0 {
		// A folder that can't be reached tells nothing of what it holds.
		if st.Problem == "" {
			// TODO(mygo 1.0): .FontSize(k.bigSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontWeight(k.displayWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(k.words(locales.DownloadsEmptyTitle())).Style(style.FontSize(k.bigSize()), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.TextColor(k.accent))
			// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			ui.Text(locales.DownloadsEmptyLine()).
				Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())), style.MaxWidth(640)).Margin(0, 0, 24)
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
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if cols := s.kept.Collections(); len(cols) > 0 {
		s.shelf("downloaded", locales.DownloadsShelfAlbums(), func() {
			// The tiles far to either side take their room, and build
			// nothing.
			n := len(cols)
			from, to := s.nearTiles("downloaded", n)
			step := k.tileWidth() + k.gap
			if from > 0 {
				// TODO(mygo 1.0): .Width(float32(from)*step - k.gap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(float32(from)*step-k.gap), style.NoShrink(true))
			}
			for i := from; i < to; i++ {
				s.downloadedTile("downloaded-"+count(i), cols[i])
			}
			if to < n {
				// TODO(mygo 1.0): .Width(float32(n-to)*step - k.gap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(float32(n-to)*step-k.gap), style.NoShrink(true))
			}
		})
	}
	tracks := s.downloadedTracks()
	title := locales.DownloadsTracks()
	if col, ok := s.kept.Collection(s.downloadsOf); ok {
		title = collectionTitle(col.Collection)
	}
	s.sectionHead(title, func() {
		if s.downloadsOf != "" && s.link("downloads-all", locales.DownloadsShowAll()) {
			s.downloadsOf = ""
		}
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(tracks) > 0 {
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Row().Style(style.Gap(8)).Margin(0, 0, 16).Children(func() {
			s.button("downloads-play", locales.LibraryPlay(), true).OnClick(func() {
				s.p.PlayAll(tracks, false)
			})
			s.button("downloads-shuffle", locales.LibraryShuffle(), false).OnClick(func() {
				s.shuffled(tracks)
			})
		})
	}
	view := s.trackTools("downloads", "list", tracks)
	empty := locales.DownloadsNothingHere()
	if q := s.searching("downloads"); q != "" {
		empty = locales.DownloadsNoMatch(q)
	}
	s.trackList("downloads", view.tracks, trackListOptions{art: true, album: true, empty: empty})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if st.Tracks > 0 {
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Row().Margin(32, 0, 0).Children(func() {
			s.button("downloads-remove-all", locales.DownloadsRemoveAll(), false).OnClick(func() {
				s.ask(locales.DownloadsRemoveAll(), locales.DownloadsRemoveAllQuestion(st.Tracks, byteSize(st.Bytes)),
					locales.LibraryRemove(), func() {
						s.svc.Downloads.RemoveAll()
						s.notes = append(s.notes, notice(locales.DownloadsRemovedAll()))
					})
			})
		})
	}
	s.cachedSection()
}

// downloadsFolderLine tells what the downloads hold and where, with links
// to their folder and their settings.
func (s *shell) downloadsFolderLine(st downloads.Status) {
	k := &s.lk
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Row().Style(style.Gap(16), style.Wrap(true), style.Align(style.Center)).Margin(0, 0, 24).Children(func() {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.DownloadsFolderLine(st.Tracks, byteSize(st.Bytes), st.Folder)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MinWidth(0))
		if opensFolders() && s.link("downloads-open", locales.DownloadsOpenFolder()) {
			s.openDownloads()
		}
		if s.link("downloads-settings", locales.DownloadsSettings()) {
			s.navigate("/settings/playback")
		}
	})
}

// openDownloads opens the folder of the downloads in the file manager.
func (s *shell) openDownloads() {
	go func() {
		if err := s.svc.Downloads.OpenFolder(); err != nil {
			s.update(func() { s.notes = append(s.notes, noticeOf(err)) })
		}
	}()
}

// downloadQueue shows what downloads: how far they came, each under way and
// next with a way to stop it, and those that failed, with why.
func (s *shell) downloadQueue(st downloads.Status) {
	k := &s.lk
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Column().Margin(0, 0, 48).Children(func() {
		s.sectionHead(locales.DownloadsDownloading(), func() {
			if st.Waiting > 0 {
				label := locales.DownloadsPause()
				if st.Paused {
					label = locales.DownloadsResume()
				}
				if s.link("downloads-pause", label) {
					s.svc.Downloads.SetPaused(!st.Paused)
				}
				if s.link("downloads-cancel", locales.DownloadsCancelAll()) {
					s.ask(locales.DownloadsCancelAllTitle(), locales.DownloadsCancelAllQuestion(), locales.DownloadsStop(), s.svc.Downloads.CancelAll)
				}
			}
			if st.Failed > 0 && s.link("downloads-retry", locales.DownloadsRetryFailed()) {
				s.svc.Downloads.RetryFailed()
			}
		})
		if st.Waiting > 0 {
			total := st.BatchDone + st.Waiting
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			ui.Row().Style(style.Gap(12), style.Align(style.Center)).Margin(0, 0, 12).Children(func() {
				ui.ProgressBar(float64(st.BatchDone) / float64(total)).Style(style.Width(240)).Label(locales.DownloadsProgressLabel())
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(locales.DownloadsBatchCount(st.BatchDone, total)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.FontFeatures("tnum"))
			})
		}
		if st.Hold != "" {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			ui.Text(downloadHold(st)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(720)).Margin(0, 0, 12)
		}
		for _, j := range st.Jobs {
			s.jobRow(j)
		}
		if listed := len(st.Jobs); st.Waiting > listed {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
	st := s.kept.State(t.ID)
	ui.Row().Key("job-"+t.ID).Style(style.Height(56), style.Padding(0, 8), style.Gap(12), style.Align(style.Center)).Children(func() {
		s.cover("job-cover-"+t.ID, t.Artwork, 40, false)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(t.Title).Style(style.FontSize(k.bodySize()), style.SingleLine(true))
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(names(t.Artists)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
		})
		status, ink := locales.DownloadsStatusWaiting(), k.muted
		switch st.Kind {
		case downloads.Downloading:
			status = locales.DownloadsStatusDownloading()
			if j.Phase != "" {
				status = downloadPhase(j.Phase)
			} else if st.Progress >= 0 {
				status = fmt.Sprintf("%d%%", int(math.Round(st.Progress*100)))
			}
		case downloads.Failed:
			status, ink = locales.DownloadsStatusFailed(downloadReason(st.Reason, st.Why)), k.danger
		}
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(k.sentence(status)).Style(style.FontSize(k.smallSize()), style.TextColor(ink), style.MaxWidth(360), style.MaxLines(2), style.Shrink(1))
		if st.Kind == downloads.Failed && s.link("job-retry-"+t.ID, locales.DownloadsRetry()) {
			s.svc.Downloads.Retry(t.ID)
		}
		s.iconButton("job-cancel-"+t.ID, "close", locales.DownloadsCancelOne(t.Title), false, 14).OnClick(func() {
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
	open, play := s.artTile(key, art, collectionTitle(v.Collection), sub, v.Source, false, s.downloadsOf == v.ID, true, func(m *ui.Menu) {
		// TODO(mygo 1.0): this handler changes s.downloadsOf, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		m.Item(locales.DownloadsMenuShowTracks()).OnClick(func() {
			s.downloadsOf = v.ID
		})
		m.Item(locales.DownloadsMenuRemove()).OnClick(func() {
			s.ask(locales.DownloadsRemoveTitle(), locales.DownloadsRemoveQuestion(collectionTitle(v.Collection)),
				locales.LibraryRemove(), func() { s.svc.Downloads.RemoveCollection(v.ID) })
		})
	})
	switch {
	case play:
		var tracks []media.Track
		for _, id := range v.Tracks {
			if t, ok := s.kept.Track(id); ok {
				tracks = append(tracks, t)
			}
		}
		if len(tracks) > 0 {
			s.p.PlayAll(tracks, false)
		}
	case open && s.downloadsOf == v.ID:
		s.downloadsOf = ""
	case open:
		s.downloadsOf = v.ID
	}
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
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
				if !samePath(folder, def) && !s.cache.moving && s.link("downloads-folder-default", locales.DownloadSettingsUseDefault()) {
					s.askMoveDownloads(def, st)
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
			// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.switchOf(&s.set.DownloadOnMetered).Label(metered).Changed() {
				s.save()
			}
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
				s.notes = append(s.notes, noticeOf(err))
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
				s.notes = append(s.notes, noticeOf(errors.New(locales.DownloadsMoveFailed(downloadMoveError(err)))))
				return
			}
			s.set.DownloadsFolder = got
			s.save()
			s.notes = append(s.notes, notice(locales.DownloadsMovedTo(s.svc.Downloads.Folder())))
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
// something, that they still play.
func (s *shell) followNetwork(online bool) {
	if online || s.svc.Downloads.Snapshot().Status().Tracks == 0 {
		return
	}
	s.actionToasts = append(s.actionToasts, actionToast{locales.DownloadsOffline(), locales.DownloadsOfflineAction(),
		func() { s.navigate("/library/downloads") }})
}
