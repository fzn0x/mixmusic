package app

// Downloads kept up to date at once (#676): a song liked, or added to a
// mix, joins the download of the liked songs, or of the mix, as it
// happens, from wherever it happens, with no page to open. It is the
// queue of the downloads it joins, and the rules of Songs added later:
// the downloads wait offline, on a metered connection and while YouTube
// turns requests down, as any other.

import (
	"github.com/fzn0x/mixmusic/internal/downloads"
	"github.com/fzn0x/mixmusic/internal/media"
)

// likedDownloadID is the ID of the download of the liked songs, and
// mixDownloadID that of a mix, as the pages that download them name them.
const likedDownloadID = "liked"

func mixDownloadID(mix string) string { return "playlist:" + mix }

// downloadable reports whether t downloads: a track of YouTube Music, or a
// Spotify track, as its recording there, but a live stream, which has no
// file to keep, once playback or a download found it live. A song on this
// computer and a track of a music server don't.
func downloadable(snap *downloads.Snapshot, t media.Track) bool {
	return (t.Source == media.SourceYouTube || t.Source == media.SourceSpotify) && !snap.Live(t.ID)
}

// syncDownloaded downloads, with the download of the collection id, the
// tracks of now, the tracks it holds now, that it never held, when
// Download songs added later is on and the collection is downloaded, and
// returns how many it added. As the page that shows the collection does,
// it leaves the tracks the download held as they are, and leaves a
// backlog of more than a hundred, or a gigabyte, to that page, which asks
// before it downloads them.
func (a *App) syncDownloaded(id string, now []media.Track) int {
	if a.downloads == nil || a.settings == nil || !a.settings.Get().DownloadAdded {
		return 0
	}
	snap := a.downloads.Snapshot()
	v, held := snap.Collection(id)
	if !held {
		return 0
	}
	var tracks []media.Track
	for _, t := range now {
		if downloadable(snap, t) {
			tracks = append(tracks, t)
		}
	}
	added := snap.NotHeld(id, tracks)
	if len(added) == 0 || len(added) > downloads.BigCount || downloads.Estimate(added, a.qualityGiven()) >= downloads.BigBytes {
		return 0
	}
	c := v.Collection
	c.Tracks = nil
	return a.downloads.SyncCollection(c, tracks, a.quality())
}

// downloadLiked downloads the liked songs not downloaded yet with the
// liked songs, as a like asks, when they are downloaded.
func (a *App) downloadLiked() int {
	if a.library == nil {
		return 0
	}
	return a.syncDownloaded(likedDownloadID, a.library.Liked())
}

// downloadLike downloads track, a song just liked: with the liked songs
// when they are downloaded, as Download songs added later says, or, when
// Download songs as you like them is on, on its own, even when they
// aren't, unless it is downloaded or waits already.
func (a *App) downloadLike(track media.Track) {
	if a.downloads == nil || a.settings == nil {
		return
	}
	a.downloadLiked()
	if !a.settings.Get().DownloadLiked {
		return
	}
	snap := a.downloads.Snapshot()
	if downloadable(snap, track) && snap.State(track.ID).Kind == downloads.None {
		a.downloads.Add([]media.Track{track}, a.quality())
	}
}

// downloadMix downloads the tracks just added to the mix id, with the
// mix's download, when it is downloaded.
func (a *App) downloadMix(id string) {
	if a.downloads == nil || a.library == nil {
		return
	}
	native, err := localID(id)
	if err != nil {
		return
	}
	if mix, err := a.library.Playlist(native); err == nil {
		a.syncDownloaded(mixDownloadID(id), mix.Tracks)
	}
}
