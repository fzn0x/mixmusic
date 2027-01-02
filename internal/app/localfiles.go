package app

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/locales"
)

// LocalFiles is the music on the user's computer, as the windows show it:
// the folders of the settings, their index and what it holds, and files
// opened without a folder. Nothing of it goes to a service: its tracks
// play from their files, match no recording on YouTube Music, and don't
// play on cast devices, which can't reach them.
type LocalFiles struct{ a *App }

// errFileMissing is why a local track whose file is gone doesn't play:
// fileMissing returns it, in the windows' words.
var errFileMissing = errors.New("File not found")

func fileMissing() error {
	return wordedLater(errFileMissing.Error(), missingFileWords, errFileMissing)
}

// notIndexed is why a track of id, which the index doesn't know, doesn't
// play.
func notIndexed(id string) error {
	return worded("not a file of this computer: "+id, notIndexedWords(), nil)
}

// missingFileWords and notIndexedWords say fileMissing and notIndexed on
// a phone or a tablet as on this device, and on a computer as on this
// computer.
func missingFileWords() string {
	if onPhone {
		return locales.ErrorLocalFilesMissingDevice()
	}
	return locales.ErrorLocalFilesMissing()
}

func notIndexedWords() string {
	if onPhone {
		return locales.ErrorLocalFilesNotIndexedDevice()
	}
	return locales.ErrorLocalFilesNotIndexed()
}

// localScans keeps the scans of the index: one at a time, the folders it
// scanned last, and its end, which Close waits for; and the watch of the
// folders (localwatch.go).
type localScans struct {
	mu      sync.Mutex
	started bool
	folders []string
	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	watch   *localfiles.Watcher
	// offline is set while the system tells the network is gone: the
	// folders on a network drive aren't scanned on their timer meanwhile
	// (localnetwork.go).
	offline atomic.Bool
}

// openLocalFiles opens the index of the music on the computer, in the
// data folder, its covers in the cache.
func (a *App) openLocalFiles() error {
	x, err := localfiles.Open(filepath.Join(a.opts.DataDir, "local-files.json"), filepath.Join(a.opts.CacheDir, "local-art"), audio.Probe)
	if err != nil {
		return err
	}
	a.localFiles = x
	a.followCopies()
	a.localScans.ctx, a.localScans.cancel = context.WithCancel(context.Background())
	return nil
}

// startLocalFiles scans the folders of the settings, quietly, as MixMusic
// starts, and from then on as the settings change them.
func (a *App) startLocalFiles() {
	a.localScans.mu.Lock()
	a.localScans.started = true
	a.localScans.mu.Unlock()
	a.followShares(a.settings.Get())
	a.scanLocalFiles(a.musicFolders(a.settings.Get()), false)
	a.startMeasures()
}

// followLocalFiles scans the folders the settings s name, once they differ
// from those scanned last, or the folders the settings leave out of them
// changed (localleaveout.go).
func (a *App) followLocalFiles(s settings.Settings) {
	if a.localFiles == nil {
		return
	}
	a.followShares(s)
	left := a.leaveOut(s)
	folders := a.musicFolders(s)
	a.localScans.mu.Lock()
	started, same := a.localScans.started, slices.Equal(a.localScans.folders, folders)
	a.localScans.mu.Unlock()
	if started && (!same || left) {
		a.scanLocalFiles(folders, left)
	}
	a.followNetworkRescan(s)
}

// scanLocalFiles scans folders beside the caller; again when force is set,
// though they are those scanned last.
func (a *App) scanLocalFiles(folders []string, force bool) {
	sc := &a.localScans
	sc.mu.Lock()
	defer sc.mu.Unlock()
	a.watchLocalFiles(folders)
	if sc.ctx.Err() != nil || !force && len(folders) == 0 && len(sc.folders) == 0 && len(a.localFiles.Tracks()) == 0 {
		sc.folders = slices.Clone(folders)
		return
	}
	sc.folders = slices.Clone(folders)
	sc.wg.Add(1)
	go func() {
		defer sc.wg.Done()
		a.scanFolders(func(folders []string) {
			if err := a.localFiles.Scan(sc.ctx, folders); err != nil && !errors.Is(err, context.Canceled) {
				log.Printf("mixmusic: scanning the music on this computer: %v", err)
			}
		})
	}()
}

// scanFolders runs a scan of the folders. A later change's scan may start
// before this one, so it takes the folders as they are by now, and runs
// again if they changed since, unless a scan of them came meanwhile: the
// index ends at those of the last change.
func (a *App) scanFolders(run func(folders []string)) {
	sc := &a.localScans
	now := func() []string {
		sc.mu.Lock()
		defer sc.mu.Unlock()
		return sc.folders
	}
	for folders, same := now(), false; !same && sc.ctx.Err() == nil; {
		run(folders)
		last := now()
		same, folders = slices.Equal(last, folders) || a.localFiles.ScannedLast(last), last
	}
}

// closeLocalFiles stops a scan and the watch of the folders, and waits for
// them, as MixMusic quits.
func (a *App) closeLocalFiles() {
	if a.localFiles == nil {
		return
	}
	a.localScans.cancel()
	a.closeLocalWatch()
	a.stopMeasures()
	a.localScans.wg.Wait()
}

// Status returns what the index holds and does: its folders, how many
// tracks each holds and how many files it skipped, and the scan under way.
func (l *LocalFiles) Status() localfiles.Status { return l.a.localFiles.Status() }

// Version counts the changes to what the index holds, which the windows'
// views are of.
func (l *LocalFiles) Version() uint64 { return l.a.localFiles.Version() }

// Watch has fn told, from any goroutine, when what the index holds or does
// changes, until cancel.
func (l *LocalFiles) Watch(fn func()) (cancel func()) { return l.a.localFiles.Watch(fn) }

// Rescan scans the folders of the settings again, now: on a phone, its
// own folder (phonemusic.go).
func (l *LocalFiles) Rescan() { l.a.scanLocalFiles(l.a.musicFolders(l.a.settings.Get()), true) }

// Tracks, Albums and Artists return what the index holds.
func (l *LocalFiles) Tracks() []media.Track   { return l.a.localFiles.Tracks() }
func (l *LocalFiles) Albums() []media.Album   { return l.a.localFiles.Albums() }
func (l *LocalFiles) Artists() []media.Artist { return l.a.localFiles.Artists() }

// Folders returns the folders that hold tracks, and Folder a folder's
// page (#645).
func (l *LocalFiles) Folders() []localfiles.TrackFolder { return l.a.localFiles.Folders() }
func (l *LocalFiles) Folder(id string) (localfiles.FolderPage, bool) {
	return l.a.localFiles.Folder(id)
}

// AddedRanks ranks the tracks by when their files came to the library,
// newest first, by their IDs.
func (l *LocalFiles) AddedRanks() map[string]int { return l.a.localFiles.AddedRanks() }

// Search returns the tracks, albums and artists of the index that hold the
// words of q, up to limit of each.
func (l *LocalFiles) Search(q string, limit int) media.SearchResults {
	return l.a.localFiles.Search(q, limit)
}

// SearchFiles returns the tracks Search finds that are a file each, not a
// part of one.
func (l *LocalFiles) SearchFiles(q string, limit int) []media.Track {
	return l.a.localFiles.SearchFiles(q, limit)
}

// SearchNewest is Search with the tracks whose files came last.
func (l *LocalFiles) SearchNewest(q string, limit int) media.SearchResults {
	return l.a.localFiles.SearchNewest(q, limit)
}

// Missing reports whether the file of a local track isn't there, as when
// it moved, or its drive is unplugged, or its share doesn't answer, unless
// the offline cache holds it: the windows show it greyed.
func (l *LocalFiles) Missing(id string) bool {
	return l.a.localFiles.Missing(id) && !(localfiles.IsShareTrack(id) && l.a.shareCached(id))
}

// ShareProblem tells why the share of the track of id can't be read, in
// the windows' words: "" while it answers, and of a track of no share.
func (l *LocalFiles) ShareProblem(id string) string { return l.a.shareProblemOf(id) }

// ArtworkFile returns the file of a cover the index keeps, by its address.
func (l *LocalFiles) ArtworkFile(url string) (string, bool) { return l.a.localFiles.ArtFile(url) }

// controlsArtwork is the cover the system's media controls show of a
// track: its largest https image, else the cover the index keeps of a
// track on this computer.
func controlsArtwork(images []media.Image) string {
	if u := largeArtwork(images); u != "" {
		return u
	}
	for _, img := range images {
		if localfiles.IsArt(img.URL) {
			return img.URL
		}
	}
	return ""
}

// coverBytes returns the cover at an address, for the system's media
// controls: one the index of the music on the computer or the downloads
// keep from its file, else the artwork store's, which downloads it unless
// it has it, at the largest still YouTube keeps of a video where it keeps
// more than one.
func (a *App) coverBytes(ctx context.Context, rawURL string) ([]byte, error) {
	if path, ok := a.localFiles.ArtFile(rawURL); ok {
		return os.ReadFile(path)
	}
	if path, ok := a.downloads.ArtworkFile(rawURL); ok {
		// A downloads folder on a drive that isn't plugged in has no file to
		// read: the store has the cover, or downloads it.
		if data, err := os.ReadFile(path); err == nil {
			return data, nil
		}
	}
	return a.artStore.Large(ctx, rawURL)
}

// ChooseFolder asks for a folder of music to add to the library.
func (l *LocalFiles) ChooseFolder(parent *mygo.Window) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: parent, Title: locales.LocalFolderDialog(),
		Directory: true, ButtonLabel: locales.LocalFolderDialogAdd()})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

// ChooseFiles asks for music files to play, of the kinds the library
// takes.
func (l *LocalFiles) ChooseFiles(parent *mygo.Window) ([]string, error) {
	return mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: parent, Title: locales.LocalFilesDialog(), Multiple: true,
		Filters: []mygo.FileFilter{{Name: locales.LocalFilesDialogFilter(), Extensions: localfiles.Extensions()}}})
}

// maxOpened bounds the files opened at once, of folders dropped whole.
const maxOpened = 2000

// Opened is what opening files found: the tracks that play, how many files
// they're of, and how many files didn't play. An album kept as one file is
// the tracks of its cue sheet.
type Opened struct {
	Tracks         []media.Track
	Files, Skipped int
}

// Open reads files the user opened or dropped, and the music files of the
// folders among them, in the order of their names: those that play, as
// tracks, and how many don't. The index keeps none of them; their tracks
// play as long as their files are there.
func (l *LocalFiles) Open(paths []string) Opened {
	var files []string
	for _, p := range paths {
		info, err := os.Stat(p)
		switch {
		case err != nil:
			continue
		case info.IsDir():
			var in []string
			_ = localfiles.WalkRoot(p, func(path string, d fs.DirEntry, err error) error {
				if err != nil || len(files)+len(in) >= maxOpened {
					return nil
				}
				if d.IsDir() && path != p && strings.HasPrefix(d.Name(), ".") {
					return filepath.SkipDir
				}
				if !d.IsDir() && localfiles.Plays(path) {
					in = append(in, path)
				}
				return nil
			})
			slices.Sort(in)
			files = append(files, in...)
		default:
			files = append(files, p)
		}
	}
	var out Opened
	for _, f := range files[:min(len(files), maxOpened)] {
		e, err := l.a.localFiles.ReadFile(f)
		if err != nil {
			out.Skipped++
			continue
		}
		out.Files++
		out.Tracks = append(out.Tracks, localfiles.TracksOf(e)...)
	}
	return out
}

// prepareFile is how a local track plays: from its file, in the engine,
// without the network; a song with copies, from its best copy that's
// there. One whose file is gone doesn't, and shows as missing from then
// on.
func (a *App) prepareFile(ctx context.Context, track media.Track) (PlaybackSource, error) {
	if localfiles.IsShareTrack(track.ID) {
		return a.prepareShareFile(ctx, track)
	}
	if localfiles.IsPart(track.ID) {
		return a.preparePart(track)
	}
	for {
		path, ok := a.localFiles.FileOf(track.ID)
		switch {
		case !ok && localfiles.IsSong(track.ID):
			return PlaybackSource{}, fileMissing()
		case !ok:
			return PlaybackSource{}, notIndexed(track.ID)
		}
		id := localfiles.TrackID(path)
		if info, err := os.Stat(path); err != nil || info.IsDir() {
			a.localFiles.Gone(id)
			if localfiles.IsSong(track.ID) {
				continue // its next copy
			}
			return PlaybackSource{}, fileMissing()
		}
		a.localFiles.Found(id)
		_, native, _ := media.ParseID(id)
		return PlaybackSource{Mode: PlaybackStream, URL: schemeURL(streamScheme) + "file/" + native, Track: track, Cached: true}, nil
	}
}

// preparePart is prepareFile of a track of a cue sheet, which plays from
// its part of the sheet's file: one whose sheet lists it no longer is
// missing, as one whose file is gone (#1926).
func (a *App) preparePart(track media.Track) (PlaybackSource, error) {
	path, _, _ := localfiles.PartOf(track.ID)
	if info, err := os.Stat(path); err != nil || info.IsDir() {
		a.localFiles.Gone(track.ID)
		return PlaybackSource{}, fileMissing()
	}
	if _, ok := a.localFiles.Part(track.ID); !ok {
		return PlaybackSource{}, fileMissing()
	}
	a.localFiles.Found(track.ID)
	return PlaybackSource{Mode: PlaybackStream, URL: fileURLOf(track.ID), Track: track, Cached: true}, nil
}

// fileURLOf is the address the engine plays the local track of id from,
// of a file's or of a track's of a cue sheet.
func fileURLOf(id string) string {
	_, native, _ := media.ParseID(id)
	return schemeURL(streamScheme) + "file/" + native
}

// openPart opens the file p is a part of, as the engine reads it: that
// part alone plays.
func openPart(p localfiles.Part) (fileSource, error) {
	f, err := store.OpenShared(p.Path)
	if err != nil {
		return fileSource{}, err
	}
	s := newFileSource(f)
	s.from, s.to = p.From, p.To
	return s, nil
}

// openFile opens, for the engine, the file of a local track, by the native
// part of its ID that the address of prepareFile ends with. Its tags can
// change meanwhile, the new file taking its place, as the engine goes on
// playing it (store.OpenShared).
func (a *App) openFile(native string) (audio.Source, error) {
	if id := media.ID(media.SourceFile, native); localfiles.IsPart(id) {
		p, ok := a.localFiles.Part(id)
		if !ok {
			return nil, fileMissing()
		}
		s, err := openPart(p)
		if err != nil {
			a.localFiles.Gone(id)
			return nil, fileMissing()
		}
		return a.withLoudness(p.Path, s), nil
	}
	path, ok := localfiles.PathOf(media.ID(media.SourceFile, native))
	if !ok {
		return nil, notIndexed(native)
	}
	f, err := store.OpenShared(path)
	if err != nil {
		a.localFiles.Gone(media.ID(media.SourceFile, native))
		return nil, fileMissing()
	}
	// With its loudness, for Even loudness to bring it to its level
	// (fileloudness.go).
	return a.withLoudness(path, newFileSource(f)), nil
}

// fileSource is a file as the engine reads it: all of it is there, so a
// read never waits, and one that fails is the file's failure, not the
// network's. size is the file's when it was opened, and from and to the
// part of it that plays, as audio.Parted tells it: 0 and 0 for all of it.
type fileSource struct {
	*os.File
	size     int64
	from, to time.Duration
}

func newFileSource(f *os.File) fileSource {
	s := fileSource{File: f, size: -1}
	if info, err := f.Stat(); err == nil {
		s.size = info.Size()
	}
	return s
}

func (fileSource) Wake() {}

func (fileSource) Local() bool { return true }

// Part returns the part of the file that plays, as of a track of a cue
// sheet.
func (s fileSource) Part() (from, to time.Duration) { return s.from, s.to }

// Shortened reports whether the file is shorter now than when it was
// opened: cut short as it played, it ends at the cut, which isn't the end
// of the track (#456). A file whose tags are written meanwhile is a new one
// put in its place, and the one open stays whole.
func (s fileSource) Shortened() bool {
	info, err := s.Stat()
	return err == nil && s.size >= 0 && info.Size() < s.size
}
