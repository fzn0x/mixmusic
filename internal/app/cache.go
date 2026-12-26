package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/stream"
	"github.com/fzn0x/mixmusic/locales"
)

// cacheLimit converts a CacheSizeMB setting to bytes, keeping negative values
// as stream.Unlimited.
func cacheLimit(mb int) int64 {
	if mb < 0 {
		return stream.Unlimited
	}
	return int64(mb) << 20
}

func (a *App) defaultCacheDir() string {
	return filepath.Join(a.opts.CacheDir, "audio")
}

func (a *App) resolveCacheDir(s settings.Settings) (dir, root string, mustExist bool) {
	if s.CacheWithDownloads && a.downloads != nil {
		dl := a.downloads.Folder()
		return filepath.Join(dl, "audio"), dl, s.DownloadsFolder != ""
	}
	if s.CacheFolder != "" {
		return s.CacheFolder, s.CacheFolder, true
	}
	def := a.defaultCacheDir()
	return def, def, false
}

func (a *App) applyCache(s settings.Settings) {
	dir, root, mustExist := a.resolveCacheDir(s)
	a.cache.SetDir(dir, root, mustExist)
	a.cache.SetLimit(cacheLimit(s.CacheSizeMB))
}

func (a *App) cacheProtected(dir, name string) bool {
	return a.downloads != nil &&
		sameFolder(dir, filepath.Join(a.downloads.Folder(), "audio")) &&
		a.downloads.OwnsAudioFile(name)
}

func (a *App) downloadsAvoid() []string {
	avoid := []string{
		filepath.Join(a.opts.CacheDir, "artwork"),
		filepath.Join(a.opts.CacheDir, "moving-covers"),
		a.defaultCacheDir(),
	}
	if !a.settings.Get().Clean().CacheWithDownloads {
		avoid = append(avoid, a.cache.Folder())
	}
	return avoid
}

func (a *App) cacheAvoid() []string {
	avoid := []string{
		filepath.Join(a.opts.CacheDir, "artwork"),
		filepath.Join(a.opts.CacheDir, "moving-covers"),
	}
	if a.downloads != nil {
		avoid = append(avoid, filepath.Join(a.downloads.Folder(), "art"))
	}
	return avoid
}

func sameFolder(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func insideFolder(a, b string) bool {
	rel, err := filepath.Rel(b, a)
	return err == nil && rel != "." && rel != ".." &&
		!strings.HasPrefix(rel, ".."+string(filepath.Separator)) &&
		!filepath.IsAbs(rel)
}

// MoveCacheResult describes the resulting cache location after moving or
// toggling downloads merge.
type MoveCacheResult struct {
	Folder string
	Merged bool
	Active string
}

// CacheFolder returns the active directory storing cached audio.
func (s *System) CacheFolder() string { return s.a.cache.Folder() }

// CacheSnapshot returns the last built immutable view of exact keys stored in
// the offline audio cache without touching the filesystem.
func (s *System) CacheSnapshot() *stream.CacheSnapshot { return s.a.cache.Snapshot() }

// WatchCache notifies fn whenever the set of cached tracks changes, until
// cancel is called.
func (s *System) WatchCache(fn func()) (cancel func()) { return s.a.cache.Watch(fn) }

// MatchesVersion counts the changes to the recordings matched to tracks of
// other services, which TrackCacheKeys reads, so that what was made of
// them can be kept until it changes: 0 with no matcher.
func (s *System) MatchesVersion() uint64 {
	if s == nil || s.a == nil || s.a.matcher == nil {
		return 0
	}
	return s.a.matcher.Version()
}

// SourcesVersion counts the changes to what TrackCacheKeys reads of the
// user's music server and of plugins: sign-ins and sign-outs, plugins'
// sources as they come and go, and the streams they found last. It takes
// no lock, so that a frame may read it: 0 with no app.
func (s *System) SourcesVersion() uint64 {
	if s == nil || s.a == nil {
		return 0
	}
	return s.a.server.version.Load() + s.a.musicPlugins.version.Load()
}

// TrackCacheKeys returns, using only in-memory state, the audio key checked
// against downloads and the exact offline cache key that playback would use
// for t under set (and now when t is the actively playing entry).
func (s *System) TrackCacheKeys(t media.Track, now *player.Source, snap *stream.CacheSnapshot, set settings.Settings) (audioKey, cacheKey string) {
	return s.a.trackCacheKeys(t, now, snap, set)
}

func (a *App) trackCacheKeys(t media.Track, now *player.Source, snap *stream.CacheSnapshot, set settings.Settings) (audioKey, cacheKey string) {
	if a == nil || t.Source == media.SourceFile {
		return "", ""
	}
	if now != nil {
		if now.Mode != player.ModeStream || now.Live || now.File || strings.HasSuffix(now.URL, stream.SignedOutSuffix) {
			return "", ""
		}
	}
	if t.Source == media.SourceServer {
		c := a.serverConnection()
		_, native, err := media.ParseID(t.ID)
		if c == nil || err != nil {
			return "", ""
		}
		key := serverCacheKey(c, native, a.serverQualityOf(set))
		if snap != nil && !snap.Has(key) && a.meteredCopies(set) {
			// A copy of any quality plays there (serverAnyCopy).
			for _, q := range serverQualities {
				if kept := serverCacheKey(c, native, q); snap.Has(kept) {
					return "", kept
				}
			}
		}
		return "", key
	}
	if t.Source.FromPlugin() {
		_, native, err := media.ParseID(t.ID)
		if err != nil || a.pluginNoCache(t.Source, native) {
			return "", ""
		}
		if key := pluginCacheKey(t.Source, native); snap != nil && snap.Has(key) {
			return "", key
		}
		if now == nil && !a.pluginUsesRecording(t, native) {
			return "", ""
		}
	}
	if t.Source == media.SourceSpotify && t.IsEpisode() {
		return "", ""
	}
	video := a.knownVideoID(t, now)
	if video == "" {
		return "", ""
	}
	if now != nil {
		plays := a.audioKeyOf(t, now, video)
		if set.Surround && now.SurroundURL != "" {
			return plays, stream.SurroundKey(plays)
		}
		return plays, plays
	}
	plays := video
	if want := set.AudioLanguage; want != "" {
		// As heldKey tells.
		wantKey := stream.AudioKey(video, want)
		st, known := a.knownStream(wantKey)
		if known && st.Track != "" {
			plays = stream.AudioKey(video, st.Track)
		} else if a.downloads != nil && a.downloads.Snapshot().HasVideo(wantKey) {
			plays = wantKey
		} else if found, ok := snap.FindTrack(video, want); ok {
			plays = found
		} else if !known {
			plays = wantKey
		}
	}
	if surround := stream.SurroundKey(plays); set.Surround && !onPhone &&
		(!a.surroundAside(set) || snap != nil && snap.Has(surround)) {
		return plays, surround
	}
	return plays, plays
}

// SurroundAside reports whether data saver sets 5.1 surround aside under
// the settings set, over the connection there is, which TrackCacheKeys
// reads. It takes no lock, so that a frame may read it: false with no app.
func (s *System) SurroundAside(set settings.Settings) bool {
	return s != nil && s.a != nil && s.a.surroundAside(set)
}

// Metered reports whether the connection is metered, as a phone's mobile data,
// which has some settings take values of their own. It takes no lock, so that a
// frame may read it: false with no app.
func (s *System) Metered() bool { return s != nil && s.a != nil && s.a.metered.Load() }

func (a *App) knownStream(key string) (stream.Stream, bool) {
	if a.resolver == nil {
		return stream.Stream{}, false
	}
	return a.resolver.Known(key)
}

func (a *App) pluginUsesRecording(t media.Track, native string) bool {
	if s, ok := a.musicPlugins.get(t.Source); ok && s.Stream == nil {
		return true
	}
	f, ok := a.musicPlugins.lastFound(t.Source, native)
	return ok && f.none
}

func (a *App) knownVideoID(t media.Track, now *player.Source) string {
	if now != nil && now.Track.ID != "" {
		if src, id, err := media.ParseID(now.Track.ID); err == nil && src == media.SourceYouTube && stream.ValidVideoID(id) {
			return id
		}
		return ""
	}
	if src, id, err := media.ParseID(t.ID); err == nil && src == media.SourceYouTube && stream.ValidVideoID(id) {
		return id
	}
	if a.matcher != nil {
		if yt, ok := a.matcher.Matched(t); ok {
			if src, id, err := media.ParseID(yt.ID); err == nil && src == media.SourceYouTube && stream.ValidVideoID(id) {
				return id
			}
		}
	}
	return ""
}

// DefaultCacheFolder returns the system default directory for cached audio.
func (s *System) DefaultCacheFolder() string { return s.a.defaultCacheDir() }

// UnmergeCacheTarget returns the folder cached tracks move to when un-merging
// from Downloads.
func (s *System) UnmergeCacheTarget() string {
	target, _ := s.unmergeTarget(s.a.settings.Get().Clean(), s.a.downloads.Folder())
	return target
}

func (s *System) unmergeTarget(cur settings.Settings, dl string) (target string, mustExist bool) {
	def := s.DefaultCacheFolder()
	if cur.CacheFolder != "" &&
		!sameFolder(cur.CacheFolder, dl) &&
		!insideFolder(cur.CacheFolder, dl) &&
		!insideFolder(dl, cur.CacheFolder) {
		return cur.CacheFolder, true
	}
	return def, false
}

// CacheProblem returns a localized description if the configured cache
// folder cannot be reached, or "" otherwise.
func (s *System) CacheProblem() string {
	if s.a.settings.Get().Clean().CacheWithDownloads && s.a.downloads != nil {
		st := s.a.downloads.Snapshot().Status()
		if st.Problem != "" {
			return downloadsProblem(st)
		}
	}
	if u := s.a.cache.Unreachable(); u != "" {
		return locales.CacheHoldUnreachable(u)
	}
	return ""
}

// OpenCacheFolder opens the active audio cache directory in the file manager.
func (s *System) OpenCacheFolder() error {
	dir := s.a.cache.Folder()
	if dir == "" {
		return wordedLater("MixMusic keeps no offline cache here", locales.CacheNoFolder, nil)
	}
	cur := s.a.settings.Get().Clean()
	if (!cur.CacheWithDownloads && sameFolder(dir, s.a.defaultCacheDir())) ||
		(cur.CacheWithDownloads && cur.DownloadsFolder == "") {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return mygo.Shell.OpenPath(dir)
}

// ChooseCacheFolder opens a directory picker for the audio cache folder.
func (s *System) ChooseCacheFolder(parent *mygo.Window) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:            parent,
		Title:             locales.CacheFolderDialog(),
		Directory:         true,
		CreateDirectories: true,
		DefaultPath:       s.CacheFolder(),
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

// MoveCache moves the audio cache to dir (or merges with downloads if dir
// names the downloads folder or its audio folder).
func (s *System) MoveCache(ctx context.Context, dir string, progress func(done, total int64)) (MoveCacheResult, error) {
	dl := s.a.downloads.Folder()
	dlAudio := filepath.Join(dl, "audio")
	if sameFolder(dir, dl) || sameFolder(dir, dlAudio) {
		return s.SetCacheMerged(ctx, true, progress)
	}
	if insideFolder(dir, dl) {
		return MoveCacheResult{}, stream.ErrCacheConflict
	}
	def := s.DefaultCacheFolder()
	exact := sameFolder(dir, def)
	avoid := append(s.a.cacheAvoid(), dl)
	got, err := s.a.cache.Move(ctx, dir, stream.MoveOptions{
		Exact:     exact,
		MustExist: !exact,
		Avoid:     avoid,
		Progress:  progress,
	})
	if err != nil {
		return MoveCacheResult{}, err
	}
	folder := got
	if sameFolder(got, def) {
		folder = ""
	}
	return MoveCacheResult{Folder: folder, Merged: false, Active: got}, nil
}

// SetCacheMerged moves the audio cache into or out of the downloads audio
// folder. An eject of the SD card or the USB drive it moves from or to
// stops it, as a move of the downloads (sdcard.go), with ErrCardWent.
func (s *System) SetCacheMerged(ctx context.Context, merged bool, progress func(done, total int64)) (MoveCacheResult, error) {
	cur := s.a.settings.Get().Clean()
	dl := s.a.downloads.Folder()
	// Held, as on a card that's out, the downloads' folder can't be
	// moved into, nor the cache in it moved out of: it finds no file
	// there, and would leave them on the card, of neither.
	if st := s.a.downloads.Snapshot().Status(); st.Problem != "" {
		return MoveCacheResult{}, wordedLater(st.Problem, func() string { return downloadsProblem(st) }, errors.New(st.Problem))
	}
	if merged {
		target := filepath.Join(dl, "audio")
		mustExist := cur.DownloadsFolder != ""
		if !sameFolder(s.a.cache.Folder(), target) {
			ctx, done := s.a.watchCardMove(ctx, s.a.cache.Folder(), target)
			_, err := s.a.cache.Move(ctx, target, stream.MoveOptions{
				Exact:     true,
				RootDir:   dl,
				MustExist: mustExist,
				Avoid:     s.a.cacheAvoid(),
				Progress:  progress,
			})
			if err := done(err); err != nil {
				return MoveCacheResult{}, err
			}
		} else {
			s.a.cache.SetDir(target, dl, mustExist)
		}
		return MoveCacheResult{Folder: cur.CacheFolder, Merged: true, Active: target}, nil
	}

	target, mustExist := s.unmergeTarget(cur, dl)
	if !sameFolder(s.a.cache.Folder(), target) {
		ctx, done := s.a.watchCardMove(ctx, s.a.cache.Folder(), target)
		got, err := s.a.cache.Move(ctx, target, stream.MoveOptions{
			Exact:     true,
			RootDir:   target,
			MustExist: mustExist,
			Avoid:     append(s.a.cacheAvoid(), dl),
			Progress:  progress,
		})
		if err = done(err); err != nil {
			return MoveCacheResult{}, err
		}
		target = got
	} else {
		s.a.cache.SetDir(target, target, mustExist)
	}
	folder := target
	if sameFolder(target, s.DefaultCacheFolder()) {
		folder = ""
	}
	return MoveCacheResult{Folder: folder, Merged: false, Active: target}, nil
}
