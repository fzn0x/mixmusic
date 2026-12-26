package app

// Downloads: the tracks the user chose to play without the network.

import (
	"context"
	"path/filepath"
	"slices"
	"sync"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/downloads"
	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// Downloads keeps the tracks the user chose to play without the network,
// apart from the offline cache, for the windows.
type Downloads struct{ a *App }

// openDownloads opens the downloads in the folder of the settings, else
// opts.DownloadsDir, else the data folder's.
func (a *App) openDownloads(folder string) {
	a.stopDownloadsWatch()
	// A folder the user chose must be there: it may be on a drive that
	// isn't plugged in.
	chosen := folder != ""
	if !chosen {
		folder = a.defaultDownloads()
	}
	o := downloads.Options{Fetcher: a.proxy, Playing: a.playsAudio, Matcher: a.matcher, Cache: a.cache, Network: a.online, Art: a.artStore.Large,
		Avoid: []string{filepath.Join(a.opts.CacheDir, "audio"), filepath.Join(a.opts.CacheDir, "artwork")}, AvoidFunc: a.downloadsAvoid, Exists: chosen,
		// What's asked for while an SD card that holds them is out waits
		// on the device (#1440).
		Pending: filepath.Join(a.opts.DataDir, "downloads-waiting.json"), Default: a.defaultDownloads(),
		Hides: a.hidesExplicit, Done: a.downloadDone, Language: a.audioLanguage,
		AAC: a.asksForAAC}
	a.downloads = downloads.Open(folder, o)
	a.proxy.Kept = a.downloads
	a.watchDownloads(a.downloads)
	keepOutOfBackup(folder)
}

// watchDownloads invalidates the offline cache snapshot when dl's snapshot
// version changes while sharing the downloads audio folder. A promoted cache
// file stays at the same path and enters the downloads index right after
// Cache.Take; Version ignores per-tick progress updates.
func (a *App) watchDownloads(dl *downloads.Manager) {
	var (
		mu          sync.Mutex
		lastVersion = dl.Snapshot().Version()
		stopped     bool
	)
	cancel := dl.Watch(func() {
		mu.Lock()
		defer mu.Unlock()
		if stopped {
			return
		}
		v := dl.Snapshot().Version()
		if v <= lastVersion {
			return
		}
		lastVersion = v
		if a.cache != nil && a.settings != nil && a.settings.Get().Clean().CacheWithDownloads {
			a.cache.Invalidate()
		}
	})
	stop := func() {
		cancel()
		mu.Lock()
		stopped = true
		mu.Unlock()
	}
	a.mu.Lock()
	prev := a.stopDownloads
	a.stopDownloads = stop
	a.mu.Unlock()
	if prev != nil {
		prev()
	}
}

func (a *App) stopDownloadsWatch() {
	a.mu.Lock()
	stop := a.stopDownloads
	a.stopDownloads = nil
	a.mu.Unlock()
	if stop != nil {
		stop()
	}
}

// hidesExplicit reports whether the settings hide t, an explicit song or
// video, while they hide explicit content: it doesn't download, nor a
// Spotify track whose recording it is (#583).
func (a *App) hidesExplicit(t media.Track) bool {
	return a.settings.Get().HideExplicit && t.ExplicitSong()
}

// defaultDownloads is the folder the downloads are in unless the user
// chose another.
func (a *App) defaultDownloads() string {
	if a.opts.DownloadsDir != "" {
		return a.opts.DownloadsDir
	}
	return filepath.Join(a.opts.DataDir, "downloads")
}

// quality is the quality downloads are asked in now: Download quality's,
// or playback's while it follows playback (#550).
func (a *App) quality() string { return string(a.settings.Get().Clean().DownloadsIn()) }

// Snapshot returns what the downloads hold and do now: the windows read it
// in each frame.
func (d *Downloads) Snapshot() *downloads.Snapshot { return d.a.downloads.Snapshot() }

// Watch has fn told, from any goroutine, when what the downloads hold or do
// changes, or the places they may be kept in (Places), until cancel.
func (d *Downloads) Watch(fn func()) (cancel func()) {
	held, places := d.a.downloads.Watch(fn), d.a.watchPlaces(fn)
	return func() {
		held()
		places()
	}
}

// OnNetwork has fn told, from any goroutine, when the network goes, or
// comes back, until cancel.
func (d *Downloads) OnNetwork(fn func(online bool)) (cancel func()) {
	if d.a.online == nil {
		return func() {}
	}
	return d.a.online.OnChange(fn)
}

// Add downloads tracks, in the quality of the settings, and returns how
// many it added.
func (d *Downloads) Add(tracks []media.Track) int {
	return d.a.downloads.Add(withoutRadio(tracks), d.a.quality())
}

// withoutRadio is tracks without those of radio stations, which are live
// streams, with nothing to download (#924).
func withoutRadio(tracks []media.Track) []media.Track {
	return slices.DeleteFunc(slices.Clone(tracks), func(t media.Track) bool { return t.Source == media.SourceRadio })
}

// AddCollection downloads the tracks of an album, a playlist, a mix or the
// liked songs, and returns how many it added.
func (d *Downloads) AddCollection(c downloads.Collection, tracks []media.Track) int {
	return d.a.downloads.AddCollection(c, withoutRadio(tracks), d.a.quality())
}

// SyncCollection downloads the tracks added to a collection downloaded
// before, of tracks, those it holds now, and returns how many it added.
func (d *Downloads) SyncCollection(c downloads.Collection, tracks []media.Track) int {
	return d.a.downloads.SyncCollection(c, withoutRadio(tracks), d.a.quality())
}

// Synced is what SyncAdded did for a collection downloaded.
type Synced struct {
	// Started is how many tracks added to it started downloading.
	Started int
	// Waiting is how many tracks added to it are too many, or too big, to
	// download on their own, and Size about how many bytes they take.
	Waiting int
	Size    int64
}

// SyncAdded downloads the tracks added to a collection downloaded before,
// those of tracks, the tracks it holds now, that its download never held,
// as the page of a collection does (#227) and the check of the downloaded
// lists (#677). The tracks the download held stay as they are: one that
// failed isn't tried again, one whose download was removed isn't
// downloaded again, and a live stream isn't downloaded. As many as
// downloads.BigCount, or as big as downloads.BigBytes, wait for the user to ask,
// and Synced tells so.
func (d *Downloads) SyncAdded(c downloads.Collection, tracks []media.Track) Synced {
	snap := d.a.downloads.Snapshot()
	v, held := snap.Collection(c.ID)
	if !held {
		return Synced{}
	}
	had := make(map[string]bool, len(v.Tracks))
	for _, id := range v.Tracks {
		had[id] = true
	}
	var fits, added []media.Track
	for _, t := range tracks {
		if (t.Source != media.SourceYouTube && t.Source != media.SourceSpotify) || snap.Live(t.ID) {
			continue
		}
		fits = append(fits, t)
		if t.ID != "" && !had[t.ID] {
			had[t.ID] = true
			added = append(added, t)
		}
	}
	if len(added) == 0 {
		return Synced{}
	}
	if size := d.Estimate(added); len(added) > downloads.BigCount || size >= downloads.BigBytes {
		return Synced{Waiting: len(added), Size: size}
	}
	return Synced{Started: d.SyncCollection(c, fits)}
}

// Remove removes the downloads of tracks.
func (d *Downloads) Remove(ids ...string) { d.a.downloads.Remove(ids...) }

// RemoveCollection removes the download of a collection, and its tracks
// that no other download keeps.
func (d *Downloads) RemoveCollection(id string) { d.a.downloads.RemoveCollection(id) }

// RemoveAll removes every download.
func (d *Downloads) RemoveAll() { d.a.downloads.RemoveAll() }

// CancelAll stops the downloads under way and those that wait.
func (d *Downloads) CancelAll() { d.a.downloads.CancelAll() }

// Retry tries a download that failed again.
func (d *Downloads) Retry(id string) { d.a.downloads.Retry(id) }

// RetryFailed tries the downloads that failed again, and those that wait
// for YouTube.
func (d *Downloads) RetryFailed() { d.a.downloads.RetryFailed() }

// SetPaused pauses or resumes the downloads.
func (d *Downloads) SetPaused(paused bool) { d.a.downloads.SetPaused(paused) }

// Estimate is about how many bytes tracks take, downloaded in the quality
// of the settings.
func (d *Downloads) Estimate(tracks []media.Track) int64 {
	return downloads.Estimate(tracks, d.a.qualityGiven())
}

// Folder returns the folder the downloads are in, and Default the one they
// are in unless the user chose another.
func (d *Downloads) Folder() string  { return d.a.downloads.Folder() }
func (d *Downloads) Default() string { return d.a.defaultDownloads() }

// OpenFolder opens the folder of the downloads in the file manager.
func (d *Downloads) OpenFolder() error {
	dir := d.a.downloads.Folder()
	if dir == "" {
		return wordedLater("MixMusic keeps no downloads here", locales.DownloadsNoFolder, nil)
	}
	return mygo.Shell.OpenPath(dir)
}

// ChooseFolder asks the user for a folder to move the downloads to, over
// parent: "" when they chose none. It waits for their answer.
func (d *Downloads) ChooseFolder(parent *mygo.Window) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: parent, Title: locales.DownloadsFolderDialog(),
		Directory: true, CreateDirectories: true, DefaultPath: d.Folder()})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

// Move moves the downloads to dir, telling progress how many of their bytes
// moved, and returns the folder they are in then, which the settings keep
// as DownloadsFolder: "" for the default one, where they move whole.
func (d *Downloads) Move(ctx context.Context, dir string, progress func(done, total int64)) (string, error) {
	return d.move(ctx, dir, filepath.Clean(dir) == filepath.Clean(d.Default()), progress)
}

// move moves the downloads to dir, or to a folder in it, unless exact, as
// Move.
func (d *Downloads) move(ctx context.Context, dir string, exact bool, progress func(done, total int64)) (string, error) {
	def := d.Default()
	merged := d.a.settings.Get().Clean().CacheWithDownloads
	if merged && !d.a.cache.BeginExternalMove() {
		return "", downloads.ErrMoving
	}
	// An eject of the card it moves from or to stops it (sdcard.go).
	ctx, done := d.a.watchCardMove(ctx, d.a.downloads.Folder(), dir)
	got, err := d.a.downloads.Move(ctx, dir, exact, progress)
	err = done(err)
	if merged {
		if err != nil {
			d.a.cache.EndExternalMove("", "", false)
		} else {
			d.a.cache.EndExternalMove(filepath.Join(got, "audio"), got, !exact)
		}
	}
	if err != nil {
		return "", err
	}
	if filepath.Clean(got) == filepath.Clean(def) {
		return "", nil
	}
	return got, nil
}

// ArtworkFile returns the file that keeps the cover at url, if a download
// keeps it.
func (d *Downloads) ArtworkFile(url string) (string, bool) { return d.a.downloads.ArtworkFile(url) }

// Online reports whether the network answers, as last checked.
func (d *Downloads) Online() bool { return d.a.online == nil || !d.a.online.Offline() }

// offline reports, without checking, whether the network was found gone.
func (a *App) offline() bool { return a.online != nil && a.online.Offline() }

// playsOffline reports whether a track plays without the network: it is
// downloaded, or its recording's audio is, or in the offline cache, or it
// is on this computer.
func (a *App) playsOffline(t media.Track) bool {
	if t.Source == media.SourceFile {
		// From its file; a network share's, from the offline cache, or,
		// while the internet is gone, from a share of the local network
		// (#925): online, one that fails is the network's, which the
		// player retries and waits for.
		return !localfiles.IsShareTrack(t.ID) || a.shareCached(t.ID) || a.offline() && a.shareOnLAN(t.ID)
	}
	if apiSource(t.Source) && !a.playsRecording(t) {
		return a.sourcedOffline(t)
	}
	if _, ok := a.downloads.Lookup(t.ID); ok || a.ownPlays(t) {
		return true
	}
	if a.matcher == nil {
		return false
	}
	yt, ok := a.matcher.Matched(t)
	if !ok {
		return false
	}
	_, video, err := media.ParseID(yt.ID)
	if err != nil {
		return false
	}
	return a.downloads.Snapshot().HasVideo(video) || a.cache != nil && a.cache.Has(video)
}
