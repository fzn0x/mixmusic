package localfiles

// The folders of music on a network share (#925): a WebDAV folder, as a
// Nextcloud's files, or a folder of an SMB share, which MixMusic reads
// over the network without the system mounting it. A share is a music folder of its own, "share:<id>",
// and the paths of its files are "share:<id>/<path in it>", with the
// system's separators, so that the index, its views and its folders hold
// them as they hold files: a scan lists the share's folders and reads the
// heads and tails of its files through a Share, the timer of the folders
// on a network drive scans it again (watch.go), and a share that doesn't
// answer is the Problem of its folder, as a drive unplugged is, its tracks
// greyed meanwhile. Its tracks' IDs, "file:share:<path>", name no file of
// the computer, so that PathOf passes over them, and with it what edits,
// shows, measures or casts a file; the songs with copies and the files
// that play in place of a stream leave them out too.

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/tags"
)

// sharePrefix starts the path of a share's folder, and the native part of
// the IDs of its tracks: "file:share:<path>", the path with slashes, in
// base64.
const sharePrefix = "share:"

// Share is a network share, as the index reads it: Stat looks at a file or
// a folder of it, List lists what a folder of it holds, and Open opens a
// file of size bytes, -1 when unknown, to read. Their paths are those in
// the share, with slashes: "" for the share itself. Their errors are
// fs.ErrNotExist of what isn't there, and ErrShareRefused of a sign-in
// the share refuses.
type Share interface {
	Stat(ctx context.Context, path string) (RemoteFile, error)
	List(ctx context.Context, path string) ([]RemoteFile, error)
	Open(ctx context.Context, path string, size int64) (io.ReadSeekCloser, error)
}

// RemoteFile is a file or a folder of a share.
type RemoteFile struct {
	// Path is its path in the share, with slashes.
	Path string
	Dir  bool
	// Size is its size in bytes, -1 when the share doesn't tell, and
	// Modified its time of change, zero when it doesn't. ETag tells its
	// versions apart, "" when the share doesn't.
	Size     int64
	Modified time.Time
	ETag     string
}

// ShareFolder is a network share of the index, and its name, which its
// folder shows by, as its address.
type ShareFolder struct {
	Share Share
	Name  string
}

// The errors of a share that tell its folder's problem: it refuses the
// user name or the password, its certificate isn't trusted, it sends to
// another address, which the sign-in doesn't follow, its address of plain
// http isn't of the local network, its SMB server, off the local network,
// doesn't encrypt, or lets no guest in, of a share read as one.
var (
	ErrShareRefused      = errors.New("the share refused the user name or the password")
	ErrShareCertificate  = errors.New("the share's certificate isn't trusted")
	ErrShareRedirect     = errors.New("the share sent to another address")
	ErrSharePlain        = errors.New("plain http is for a share on the local network alone")
	ErrShareUnencrypted  = errors.New("SMB without encryption is for a share on the local network alone")
	ErrShareGuestRefused = errors.New("the share lets no guest in")
)

// The problems of a share's folder, as Folder.Problem says them in
// English; the windows word each in their language.
const (
	ProblemUnreachable  = "Can't reach the share"
	ProblemRefused      = "It refused the user name or the password"
	ProblemShareGone    = "The server has no folder at its address now"
	ProblemCertificate  = "Its certificate isn't one this computer trusts"
	ProblemRedirect     = "It sent MixMusic to another address"
	ProblemPlain        = "Plain http is for the local network alone"
	ProblemUnencrypted  = "SMB without encryption is for the local network alone"
	ProblemGuestRefused = "It lets no guest in"
)

// shareTimeout bounds a look at a share's folder, and maxShareDepth and
// maxShareItems what a scan walks of a share: past them, the folders left
// are unread, their tracks kept as they were.
var (
	shareTimeout        = 30 * time.Second
	maxShareDepth       = 64
	maxShareItems int64 = 250000
)

// errShareTooBig is why a scan didn't read the folders of a share past
// maxShareDepth or maxShareItems.
var errShareTooBig = errors.New("the share holds more folders than a scan reads")

// ShareRoot returns the music folder of the share of id.
func ShareRoot(id string) string { return sharePrefix + id }

// IsShare reports whether path is a share's folder, or a file or a folder
// in one.
func IsShare(path string) bool { return strings.HasPrefix(path, sharePrefix) }

// SharePath returns the path the index keeps the file or the folder at
// rel, a path with slashes, of the share of id by.
func SharePath(id, rel string) string {
	if rel == "" {
		return ShareRoot(id)
	}
	return ShareRoot(id) + string(filepath.Separator) + filepath.FromSlash(rel)
}

// ShareOf returns the ID of the share of path, and the path in it, with
// slashes: false for a path of no share.
func ShareOf(p string) (id, rel string, ok bool) {
	rest, ok := strings.CutPrefix(p, sharePrefix)
	if !ok {
		return "", "", false
	}
	id, rel, _ = strings.Cut(filepath.ToSlash(rest), "/")
	return id, rel, id != ""
}

// shareTrackID is the ID of the track of the file at path, of a share: of
// its path with slashes, the same on every system.
func shareTrackID(p string) string {
	return media.ID(media.SourceFile, sharePrefix+b64.EncodeToString([]byte(filepath.ToSlash(p))))
}

// SharePathOf returns the path of the file of a share's track's ID, and
// false for an ID that names none.
func SharePathOf(id string) (string, bool) {
	source, native, err := media.ParseID(id)
	if err != nil || source != media.SourceFile {
		return "", false
	}
	rest, ok := strings.CutPrefix(native, sharePrefix)
	if !ok {
		return "", false
	}
	b, err := b64.DecodeString(rest)
	if err != nil {
		return "", false
	}
	shareID, rel, ok := ShareOf(string(b))
	if !ok || rel == "" || !validShare(rel) {
		return "", false
	}
	return SharePath(shareID, rel), true
}

// validShare reports whether rel is a path in a share: no part of it
// empty, "." or "..".
func validShare(rel string) bool {
	for part := range strings.SplitSeq(rel, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

// IsShareTrack reports whether id is the ID of a track of a share.
func IsShareTrack(id string) bool {
	_, ok := SharePathOf(id)
	return ok
}

// SetShares has the index read the shares of folders, by their IDs: a
// scan of their folders, ShareRoot of each, reads them, and one it no
// longer has, as one removed, isn't there.
func (x *Index) SetShares(folders map[string]ShareFolder) {
	x.mu.Lock()
	x.shares = make(map[string]ShareFolder, len(folders))
	for id, f := range folders {
		x.shares[id] = f
	}
	x.version++
	x.mu.Unlock()
	x.changed()
}

// shareAt returns the share of path, a share's, and the path in it.
func (x *Index) shareAt(p string) (Share, string, error) {
	id, rel, ok := ShareOf(p)
	if !ok {
		return nil, "", fs.ErrInvalid
	}
	x.mu.Lock()
	f, ok := x.shares[id]
	x.mu.Unlock()
	if !ok || f.Share == nil {
		return nil, "", errNoShare
	}
	return f.Share, rel, nil
}

// errNoShare is why a share the index wasn't given can't be read.
var errNoShare = errors.New("the share isn't one of the settings")

// shareNames are the names of the shares' folders, by their paths, as
// their tiles show them.
func (x *Index) shareNamesLocked() map[string]string {
	names := make(map[string]string, len(x.shares))
	for id, f := range x.shares {
		names[ShareRoot(id)] = f.Name
	}
	return names
}

// lookAt looks at the folder at root: a share's, at the share, else on the
// computer. It fails as the folder can't be read. A share that refused the
// sign-in at the last scan isn't asked again, so that a password gone
// stale isn't sent on each tick of the timer, which a server counts as
// guesses: until it's given again (SetShares), or a scan of all the
// folders, as a rescan, asks, which full is set for.
func (x *Index) lookAt(ctx context.Context, root string, full bool) error {
	if !IsShare(root) {
		_, err := os.Stat(root)
		return err
	}
	sh, rel, err := x.shareAt(root)
	if err != nil {
		return err
	}
	if id, _, _ := ShareOf(root); !full && x.refusedBy(id, sh) {
		return ErrShareRefused
	}
	ctx, cancel := context.WithTimeout(ctx, shareTimeout)
	defer cancel()
	f, err := sh.Stat(ctx, rel)
	if err == nil && !f.Dir {
		return errors.New("it's a file, not a folder")
	}
	return err
}

// problemAt words why the folder of music at root can't be read, as err
// tells: a share's in words of its own.
func problemAt(root string, err error) string {
	if !IsShare(root) {
		return problemOf(err)
	}
	switch {
	case errors.Is(err, ErrShareRefused):
		return ProblemRefused
	case errors.Is(err, ErrShareCertificate):
		return ProblemCertificate
	case errors.Is(err, ErrShareRedirect):
		return ProblemRedirect
	case errors.Is(err, ErrSharePlain):
		return ProblemPlain
	case errors.Is(err, ErrShareUnencrypted):
		return ProblemUnencrypted
	case errors.Is(err, ErrShareGuestRefused):
		return ProblemGuestRefused
	case errors.Is(err, fs.ErrNotExist):
		return ProblemShareGone
	}
	return ProblemUnreachable
}

// refusedBy reports whether the share of id, sh as the index has it,
// refused the sign-in at the last scan.
func (x *Index) refusedBy(id string, sh Share) bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.refused[id] == sh && sh != nil
}

// keepRefused keeps the shares whose folders refused the sign-in, of
// status, as the scan found them: the caller holds mu.
func (x *Index) keepRefusedLocked(status []Folder) {
	for _, f := range status {
		id, rel, ok := ShareOf(f.Path)
		if !ok || rel != "" {
			continue
		}
		if s, ok := x.shares[id]; ok && f.Problem == ProblemRefused {
			if x.refused == nil {
				x.refused = map[string]Share{}
			}
			x.refused[id] = s.Share
		} else {
			delete(x.refused, id)
		}
	}
}

// walkShare walks root, a share's folder, as filepath.WalkDir walks one of
// the computer: each folder is listed, in the order of its names, and fn
// is told of each file and folder in it, and again of a folder that can't
// be listed, with why. A folder past maxShareDepth, or once the walk
// listed maxShareItems, isn't listed. What may be the cover of a folder's
// files is kept, for the files read after (shareCover).
func (x *Index) walkShare(ctx context.Context, root string, fn fs.WalkDirFunc) error {
	sh, rel, err := x.shareAt(root)
	if err != nil {
		return fn(root, nil, err)
	}
	listed := int64(0)
	var walk func(dir, rel string, d fs.DirEntry, depth int) error
	walk = func(dir, rel string, d fs.DirEntry, depth int) error {
		if depth > maxShareDepth || listed >= maxShareItems {
			return skipped(fn(dir, d, errShareTooBig))
		}
		items, err := sh.List(ctx, rel)
		if err != nil {
			return skipped(fn(dir, d, err))
		}
		listed += int64(len(items))
		// What a share lists is in the folder, or isn't one of its items.
		items = slices.DeleteFunc(items, func(it RemoteFile) bool { return !validShare(it.Path) || parentOf(it.Path) != rel })
		x.keepCovers(dir, items)
		id, _, _ := ShareOf(dir)
		for _, it := range items {
			p := SharePath(id, it.Path)
			e := remoteEntry{it}
			if err := fn(p, e, nil); err != nil {
				if errors.Is(err, fs.SkipDir) {
					if it.Dir {
						continue
					}
					return nil // the rest of the folder
				}
				return err
			}
			if it.Dir {
				if err := walk(p, it.Path, e, depth+1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	d := remoteEntry{RemoteFile{Path: rel, Dir: true, Size: -1}}
	if err := fn(root, d, nil); err != nil {
		return skipped(err)
	}
	return walk(root, rel, d, 0)
}

// parentOf is the folder of rel, a path in a share: "" for its own.
func parentOf(rel string) string {
	if dir := path.Dir(rel); dir != "." {
		return dir
	}
	return ""
}

// skipped is err of a walk's function, but nil for one that skips a
// folder, as filepath.WalkDir takes it.
func skipped(err error) error {
	if errors.Is(err, fs.SkipDir) || errors.Is(err, fs.SkipAll) {
		return nil
	}
	return err
}

// remoteEntry is a file or a folder of a share, as a walk tells of it, and
// as its information.
type remoteEntry struct{ f RemoteFile }

func (e remoteEntry) Name() string { return path.Base("/" + e.f.Path) }
func (e remoteEntry) IsDir() bool  { return e.f.Dir }
func (e remoteEntry) Type() fs.FileMode {
	if e.f.Dir {
		return fs.ModeDir
	}
	return 0
}
func (e remoteEntry) Info() (fs.FileInfo, error) { return e, nil }
func (e remoteEntry) Size() int64                { return max(e.f.Size, 0) }
func (e remoteEntry) Mode() fs.FileMode {
	if e.f.Dir {
		return fs.ModeDir | 0o555
	}
	return 0o444
}

// ModTime is the time of change the share tells, 1970 when it tells none,
// whose nanoseconds the index keeps.
func (e remoteEntry) ModTime() time.Time {
	if e.f.Modified.IsZero() {
		return time.Unix(0, 0)
	}
	return e.f.Modified
}
func (e remoteEntry) Sys() any { return e.f }

// etagOf is the ETag of a file of a share, as the walk found it: "" of a
// file of the computer.
func etagOf(info fs.FileInfo) string {
	if f, ok := info.Sys().(RemoteFile); ok {
		return f.ETag
	}
	return ""
}

// keepCovers keeps, of the items of the folder of a share at dir, those
// that may be the cover of its files, for the scan's reading of them.
func (x *Index) keepCovers(dir string, items []RemoteFile) {
	var covers []RemoteFile
	for _, it := range items {
		name := strings.ToLower(path.Base("/" + it.Path))
		ext := path.Ext(name)
		if !it.Dir && slices.Contains(coverNames, strings.TrimSuffix(name, ext)) {
			covers = append(covers, it)
		}
	}
	x.mu.Lock()
	if x.shareCovers == nil {
		x.shareCovers = map[string][]RemoteFile{}
	}
	x.shareCovers[dir] = covers
	x.mu.Unlock()
}

// readShareFile reads a file of a share as readFile reads one of the
// computer, over the network: only what its tags and its length are read
// of, as a ranged read fetches. ok is false when the share failed as the
// file was read, rather than the file being broken: the scan keeps the
// entry it had, and reads it again the next time.
func (x *Index) readShareFile(ctx context.Context, p string, info fs.FileInfo) (e Entry, ok bool) {
	e = Entry{Path: p, Size: info.Size(), Modified: info.ModTime().UnixNano(), ETag: etagOf(info)}
	sh, rel, err := x.shareAt(p)
	if err != nil {
		return e, false
	}
	// The size the share told, -1 when it told none, which the file
	// learns as it's read.
	size := info.Size()
	if rf, ok := info.Sys().(RemoteFile); ok {
		size = rf.Size
	}
	f, err := sh.Open(ctx, rel, size)
	if err != nil {
		return e, false
	}
	defer f.Close()
	r := &failedReads{r: f}
	defer func() {
		// Tags made to break what reads them are a broken file.
		if v := recover(); v != nil {
			e = Entry{Path: p, Size: e.Size, Modified: e.Modified, ETag: e.ETag, Skipped: "it's broken"}
			ok = r.err == nil
		}
	}()
	d, err := x.probe(r)
	if r.err != nil || ctx.Err() != nil {
		return e, false
	}
	if err != nil {
		e.Skipped = skipReason(err)
		return e, true
	}
	e.DurationMs = int(d / time.Millisecond)
	t, err := x.readTags(r)
	if r.err != nil || ctx.Err() != nil {
		return e, false
	}
	if err == nil || errors.Is(err, tags.ErrUnknown) {
		e.setTags(t)
		if t.Picture != nil {
			e.Art = x.keepArt(t.Picture.Data, t.Picture.MIME)
		}
	}
	if e.Art == "" {
		e.Art = x.shareCover(ctx, sh, p)
	}
	return e, true
}

// shareCover keeps the image beside a file of a share that is its album's
// cover, as cover.jpg, of those the walk kept: "" when there is none.
func (x *Index) shareCover(ctx context.Context, sh Share, p string) string {
	x.mu.Lock()
	items := x.shareCovers[filepath.Dir(p)]
	x.mu.Unlock()
	for _, want := range coverNames {
		for _, kinds := range coverKinds {
			for _, it := range items {
				name := strings.ToLower(path.Base("/" + it.Path))
				ext := path.Ext(name)
				mime := kinds[ext]
				if strings.TrimSuffix(name, ext) != want || mime == "" || it.Size > maxCover {
					continue
				}
				f, err := sh.Open(ctx, it.Path, it.Size)
				if err != nil {
					continue
				}
				data, err := io.ReadAll(io.LimitReader(f, maxCover+1))
				f.Close()
				if err != nil || len(data) > maxCover {
					continue
				}
				return x.keepArt(data, mime)
			}
		}
	}
	return ""
}

// failedReads reads r, keeping the first failure of a read, but its end:
// the share's, as its network failing, not the file's.
type failedReads struct {
	r   io.ReadSeeker
	err error
}

func (f *failedReads) Read(b []byte) (int, error) {
	n, err := f.r.Read(b)
	if err != nil && err != io.EOF && f.err == nil {
		f.err = err
	}
	return n, err
}

func (f *failedReads) Seek(off int64, whence int) (int64, error) {
	n, err := f.r.Seek(off, whence)
	if err != nil && f.err == nil {
		f.err = err
	}
	return n, err
}

// shareMissing reports whether the file at p, of a share, isn't there: as
// a scan didn't find it, playing found it gone, or its share doesn't
// answer, or refuses the sign-in, as the last scan found. The caller
// holds mu.
func (x *Index) shareMissingLocked(p string) bool {
	if x.gone[p] {
		return true
	}
	e, ok := x.entries[p]
	if !ok || e.Skipped != "" {
		return true
	}
	for _, f := range x.folders {
		if f.Problem != "" && within(p, f.Path) {
			return true
		}
	}
	return false
}

// ShareProblem returns the problem of the share of the track of id, as the
// last scan found it: "" while it answers, and for a track of no share.
func (x *Index) ShareProblem(id string) string {
	p, ok := SharePathOf(id)
	if !ok {
		return ""
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	for _, f := range x.folders {
		if f.Problem != "" && within(p, f.Path) {
			return f.Problem
		}
	}
	return ""
}
