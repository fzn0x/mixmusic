package main

// Downloads kept up to date: the tracks added to a playlist, an album, a
// mix or the liked songs downloaded download on their own as its page
// shows them, unless Settings › Playback › Downloads says not to. A song
// liked, or added to a mix, doesn't wait for its page (internal/app,
// downloadsadded.go).

import (
	"slices"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/downloads"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// syncMemo is the tracks of a page that its collection's download took
// last, as missingMemo tells them apart: by the first and how many.
type syncMemo struct {
	first *media.Track
	of    int
}

// syncDownload downloads the tracks added to d's collection since it was
// downloaded, once for each answer of its page: as the page first shows,
// once refreshed, once a long playlist is read whole, and as the liked
// songs change. Nothing is asked of the services, and the tracks are gone
// through once, not in each frame. The tracks the download held stay as
// they are, so that one that failed, or whose download was removed, isn't
// asked for again; and as many as confirmDownload asks before downloading
// wait for the head's button, which a notice tells.
func (s *shell) syncDownload(d *downloadHead) {
	if !s.set.DownloadAdded || len(d.tracks) == 0 {
		return
	}
	if _, held := s.kept.Collection(d.c.ID); !held {
		return
	}
	memo := syncMemo{first: &d.tracks[0], of: len(d.tracks)}
	if s.syncMemos[d.c.ID] == memo {
		return
	}
	if s.syncMemos == nil {
		s.syncMemos = map[string]syncMemo{}
	}
	s.syncMemos[d.c.ID] = memo
	got := s.svc.Downloads.SyncAdded(d.c, d.tracks)
	switch {
	case got.Waiting > 0:
		s.tell(notice(locales.DownloadSyncWaiting(got.Waiting, collectionTitle(d.c), byteSize(got.Size))))
	case got.Started > 0:
		s.tell(notice(locales.DownloadSyncStarted(got.Started, collectionTitle(d.c))))
	}
}

// albumMemo is the tracks an album's page showed last, of the answer whose
// first track is of.
type albumMemo struct {
	of     *media.Track
	tracks []media.Track
}

// albumTracks is the tracks of an album as its page shows them, as its
// download holds them (Snapshot.AlbumTracks): the same slice while they
// stay the same, as syncMemo and missingMemo tell answers apart by it.
func (s *shell) albumTracks(a media.Album) []media.Track {
	tracks := s.kept.AlbumTracks(a)
	if len(tracks) == 0 {
		return tracks
	}
	if m := s.albumMemos[a.ID]; m.of == &a.Tracks[0] && sameTracks(m.tracks, tracks) {
		return m.tracks
	}
	if s.albumMemos == nil {
		s.albumMemos = map[string]albumMemo{}
	}
	s.albumMemos[a.ID] = albumMemo{of: &a.Tracks[0], tracks: tracks}
	return tracks
}

// sameTracks tells whether a and b hold the same tracks, by their IDs.
func sameTracks(a, b []media.Track) bool {
	return slices.EqualFunc(a, b, func(a, b media.Track) bool { return a.ID == b.ID })
}

func init() {
	addSettings(downloadRows, 10, (*shell).downloadAddedRow)
	addSettings(downloadRows, 11, (*shell).downloadLikedRow)
	addSettings(downloadRows, 12, (*shell).downloadCheckRow)
}

// downloadAddedRow chooses whether the tracks added to the collections
// downloaded download on their own, in Settings › Playback › Downloads.
func (s *shell) downloadAddedRow() {
	s.row(locales.DownloadAddedRowTitle(), downloadAddedAbout(), func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.DownloadAdded }, locales.DownloadAddedRowTitle()).Key("download-added")
	}, "sync", "new", "automatically")
}

// downloadLikedRow chooses whether every song liked from now on downloads,
// in Settings › Playback › Downloads, even when the liked songs aren't
// downloaded (#676).
func (s *shell) downloadLikedRow() {
	s.row(locales.DownloadLikedRowTitle(), locales.DownloadLikedAbout(), func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.DownloadLiked }, locales.DownloadLikedRowTitle()).Key("download-liked")
	}, "like", "liked", "automatically")
}

// downloadAddedAbout is what the row of Download songs added later says.
func downloadAddedAbout() string { return locales.DownloadAddedAbout() }

// downloadCheckRow chooses whether MixMusic looks for the songs added to
// the playlists and albums downloaded every 12 hours (#677), in Settings ›
// Playback › Downloads. It is off at first, and greyed out while Download
// songs added later is off, as what it finds goes through that.
func (s *shell) downloadCheckRow() {
	s.row(locales.DownloadCheckRowTitle(), locales.DownloadCheckAbout(), func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.CheckDownloadedLists }, locales.DownloadCheckRowTitle()).Disabled(!s.set.DownloadAdded).Key("download-check")
	}, "sync", "new", "playlists", "background", "12 hours")
}

// followListChecks has the window follow the check of the downloaded
// lists (#677): the page of a collection it found tracks added to asks
// again for its tracks, which the page then syncs (syncDownload), and
// another page gets a notice of those that wait for the user's word.
func (s *shell) followListChecks() func() {
	return s.svc.Downloads.OnListFound(func(c downloads.Collection, got app.Synced) {
		s.update(func() {
			switch {
			case s.router.Path() == app.ListPath(c):
				s.refreshPage()
			case got.Waiting > 0:
				s.tell(notice(locales.DownloadSyncWaiting(got.Waiting, collectionTitle(c), byteSize(got.Size))))
			}
		})
	})
}
