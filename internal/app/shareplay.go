package app

// Playing the tracks of a network share (#925) in MixMusic's own engine:
// from the offline cache when it holds the file as the share has it now,
// else from the share, which isn't a file of this computer (audio.Local):
// a read that fails is the network's, which the engine waits through. A
// file read whole from its start joins the cache, by its share, its path
// and its version, so that it plays while the share doesn't answer; a long
// one, which the cache doesn't keep, is read in blocks, as a scan reads
// it, rather than held whole in memory. An SMB share's file is read in
// blocks always, and kept once its blocks came in order to its end.

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/blockfile"
	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/smb"
	"github.com/fzn0x/mixmusic/internal/sources"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/internal/stream"
	"github.com/fzn0x/mixmusic/internal/webdav"
	"github.com/fzn0x/mixmusic/locales"
)

// sharePath starts the path of the audio of a track of a share, which the
// engine opens: /share/<the native part of its ID>.
const sharePath = "/share/"

// shareCacheKey is the name the offline cache keeps the file of e, of a
// share, by: of its share, its path and its version, its ETag, else its
// size and time of change.
func shareCacheKey(e localfiles.Entry) string {
	id, rel, _ := localfiles.ShareOf(e.Path)
	version := e.ETag
	if version == "" {
		version = strconv.FormatInt(e.Size, 10) + "/" + strconv.FormatInt(e.Modified, 10)
	}
	return stream.TrackKey("share", id+"\x00"+rel+"\x00"+version)
}

// shareEntry is the entry of the file of the track of id, of a share.
func (a *App) shareEntry(id string) (localfiles.Entry, bool) {
	p, ok := localfiles.SharePathOf(id)
	if !ok || a.localFiles == nil {
		return localfiles.Entry{}, false
	}
	e, ok := a.localFiles.Entry(p)
	return e, ok && e.Skipped == ""
}

// shareCached reports whether the offline cache holds the file of the
// track of id, of a share, as the share has it now: from what it knows,
// without looking at the disk, as the rows ask each frame.
func (a *App) shareCached(id string) bool {
	e, ok := a.shareEntry(id)
	return ok && a.cache != nil && a.cache.Snapshot().Has(shareCacheKey(e))
}

// shareProblemOf words the problem of the share of the track of id, as
// the last scan found it: "" while it answers.
func (a *App) shareProblemOf(id string) string {
	problem := a.localFiles.ShareProblem(id)
	if problem == "" {
		return ""
	}
	p, _ := localfiles.SharePathOf(id)
	shareID, _, _ := localfiles.ShareOf(p)
	host := shareID
	if c := a.shareConnOf(shareID); c != nil {
		host = c.share.Host()
	}
	return ShareProblemWords(problem, host)
}

// shareLooks bounds how long playing a track of a share whose last scan
// didn't reach it waits for it to answer now.
const shareLooks = 5 * time.Second

// shareOnLAN reports whether the track of id is of a share of the local
// network, as a NAS.
func (a *App) shareOnLAN(id string) bool {
	p, ok := localfiles.SharePathOf(id)
	shareID, _, _ := localfiles.ShareOf(p)
	c := a.shareConnOf(shareID)
	return ok && c != nil && c.onLAN(context.Background())
}

// answers reports whether the share answers a look, within shareLooks.
func (c *shareConn) answers(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, shareLooks)
	defer cancel()
	_, err := c.Stat(ctx, "")
	return err == nil
}

// errShareDown is why a track of a share that doesn't answer doesn't play.
var errShareDown = errors.New("can't reach the share")

// fileGoneFromShare is why a track of a share whose file is gone from it
// doesn't play.
func fileGoneFromShare() error {
	return wordedLater("the file isn't on the share anymore", locales.ErrorShareFileMissing, fs.ErrNotExist)
}

// prepareShareFile is how a track of a share plays: from the offline
// cache's copy of its file, else from the share. One of a share that
// doesn't answer, or refuses the sign-in, fails with a player.SourceDown,
// so that the queue passes over its other tracks the cache doesn't hold;
// while the network is gone, with player.ErrOffline, but of a share of
// the local network, as a NAS, which answers without the internet, once
// a look finds it answering. A share the last scan didn't reach is looked
// at once: one that answers now plays, and is scanned again, as the timer
// may be off or wait for the network.
func (a *App) prepareShareFile(ctx context.Context, track media.Track) (PlaybackSource, error) {
	e, ok := a.shareEntry(track.ID)
	if !ok {
		return PlaybackSource{}, fileGoneFromShare()
	}
	_, native, _ := media.ParseID(track.ID)
	src := PlaybackSource{Mode: PlaybackStream, URL: schemeURL(streamScheme) + strings.TrimPrefix(sharePath, "/") + native, Track: track}
	if a.shareCached(track.ID) {
		src.Cached = true
		return src, nil
	}
	shareID, _, _ := localfiles.ShareOf(e.Path)
	c := a.shareConnOf(shareID)
	if a.offline() {
		// Of a share of the local network, one that answers plays: a
		// laptop away from it skips its tracks quietly, as tracks of
		// the network's.
		refused := a.localFiles.ShareProblem(track.ID) == localfiles.ProblemRefused
		if c == nil || refused || !c.onLAN(ctx) || !c.answers(ctx) {
			return PlaybackSource{}, player.ErrOffline
		}
		return src, nil
	}
	problem := a.localFiles.ShareProblem(track.ID)
	if problem == "" {
		return src, nil
	}
	// A share that refused the sign-in isn't asked again with the same
	// password (localfiles.lookAt).
	if c != nil && problem != localfiles.ProblemRefused {
		if c.answers(ctx) {
			a.scanNetworkFolders([]string{localfiles.ShareRoot(shareID)})
			return src, nil
		}
	}
	down := func(t media.Track) bool {
		p, ok := localfiles.SharePathOf(t.ID)
		id, _, _ := localfiles.ShareOf(p)
		return ok && id == shareID && !a.shareCached(t.ID)
	}
	return PlaybackSource{}, &player.SourceDown{Message: a.shareProblemOf(track.ID), Down: down, Err: errShareDown}
}

// openShareFile opens, for the engine, the file of the track of a share
// whose ID's native part is native: the offline cache's copy, else the
// share's file, which joins the cache once it came whole.
func (a *App) openShareFile(ctx context.Context, native string, interrupted func() bool) (audio.Source, error) {
	id := media.ID(media.SourceFile, native)
	e, ok := a.shareEntry(id)
	if !ok {
		return nil, fileGoneFromShare()
	}
	key := shareCacheKey(e)
	if a.cache != nil {
		if p, _, ok := a.cache.Find(key); ok {
			if f, err := store.OpenShared(p); err == nil {
				now := time.Now()
				os.Chtimes(p, now, now) // played again: the last to go
				return newFileSource(f), nil
			}
		}
	}
	shareID, rel, _ := localfiles.ShareOf(e.Path)
	c := a.shareConnOf(shareID)
	if c == nil {
		return nil, wordedLater("can't reach the share", locales.ComputerShareUnreachable, errShareDown)
	}
	cl, err := c.client(ctx)
	if err != nil {
		return nil, a.shareFileErr(id, c.share.Host(), err)
	}
	dc, isDAV := cl.(davClient)
	if e.Size <= 0 || stream.Long(e.Size) || !isDAV {
		// Too long to hold whole, as the cache doesn't keep it, or of a
		// size the share didn't tell, which may be as long; or of SMB,
		// whose file is read in blocks, and kept once read whole.
		size := e.Size
		if size <= 0 {
			size = -1
		}
		f, err := cl.Open(ctx, rel, size)
		if err != nil {
			if !isDAV {
				return nil, a.shareFileErr(id, c.share.Host(), err)
			}
			return nil, err
		}
		if !isDAV && e.Size > 0 && !stream.Long(e.Size) && a.cache != nil {
			return &keepWhole{File: f, keep: func(data []byte) {
				if mime := sources.Sniff(data); mime != "" {
					a.cache.Put(key, mime, data)
				}
			}}, nil
		}
		return f, nil
	}
	dav := dc.dav
	u, err := dav.URL(rel)
	if err != nil {
		return nil, err
	}
	r, err := sources.Open(ctx, dav.HTTP(), sources.Stream{URL: u, Authorize: dav.Authorize, Original: true,
		Format: strings.TrimPrefix(strings.ToLower(path.Ext(rel)), ".")}, sources.Options{
		Interrupted: interrupted,
		Keep: func(data []byte, mime string) {
			if a.cache != nil && mime != "" {
				a.cache.Put(key, mime, data)
			}
		},
	})
	if err != nil {
		return nil, a.shareFileErr(id, c.share.Host(), err)
	}
	return r, nil
}

// keepWhole is a file of a share the engine reads, whose bytes, once all
// came in order from its start, join the offline cache, as a WebDAV
// file's download does: reads of its tail first, as for its length, and
// again of what came, are passed over, and a file longer than the cache
// keeps (stream.Long) holds nothing.
type keepWhole struct {
	*blockfile.File
	keep func(data []byte)

	mu sync.Mutex
	// data is what came in order from the start; kept is set once it was
	// given to keep, which Close waits for, or once the file, or what
	// came, is too long to keep, when nothing is.
	data    []byte
	kept    bool
	keeping sync.WaitGroup
}

func (k *keepWhole) Read(b []byte) (int, error) {
	at, err := k.File.Seek(0, io.SeekCurrent)
	if err != nil {
		return 0, err
	}
	n, err := k.File.Read(b)
	k.mu.Lock()
	defer k.mu.Unlock()
	size := k.File.Size()
	if !k.kept && stream.Long(size) {
		// Longer than the cache keeps, whatever the listing told: none
		// of it is held.
		k.kept, k.data = true, nil
	}
	if end := at + int64(n); !k.kept && at <= int64(len(k.data)) && end > int64(len(k.data)) {
		k.data = append(k.data, b[int64(len(k.data))-at:n]...)
		if stream.Long(int64(len(k.data))) {
			k.kept, k.data = true, nil
		}
	}
	if !k.kept && size > 0 && int64(len(k.data)) == size {
		k.kept = true
		data := k.data
		k.data = nil
		k.keeping.Go(func() { k.keep(data) })
	}
	return n, err
}

// Close closes the file, once what it keeps is kept.
func (k *keepWhole) Close() error {
	err := k.File.Close()
	k.keeping.Wait()
	k.mu.Lock()
	k.data = nil
	k.mu.Unlock()
	return err
}

// shareFileErr is err, of opening the file of the track of id, of a
// share of host, in the windows' words: a file gone from the share shows
// as missing from then on.
func (a *App) shareFileErr(id, host string, err error) error {
	switch {
	case errors.Is(err, smb.ErrNoShare):
		return wordedLater("the server has no folder at its address now", locales.ComputerShareGone, err)
	case errors.Is(err, fs.ErrNotExist):
		a.localFiles.Gone(id)
		return fileGoneFromShare()
	case errors.Is(err, smb.ErrRefused), errors.Is(err, smb.ErrGuestOnly):
		return wordedLater("the share refused the user name or the password", locales.ComputerShareRefused, err)
	case errors.Is(err, smb.ErrGuestRefused):
		return wordedLater(host+" lets no guest in", func() string { return locales.ErrorShareGuestRefused(host) }, err)
	case errors.Is(err, smb.ErrUnencrypted), errors.Is(err, smb.ErrGuestOff), errors.Is(err, smb.ErrNotSMB):
		return wordedLater("can't reach the share", locales.ComputerShareUnreachable, err)
	}
	var se *sources.StatusError
	if errors.As(err, &se) {
		switch se.Status {
		case 404, 410:
			a.localFiles.Gone(id)
			return fileGoneFromShare()
		case 401, 403:
			return wordedLater("the share refused the user name or the password", locales.ComputerShareRefused, webdav.ErrRefused)
		}
	}
	if errors.Is(err, webdav.ErrRedirect) || errors.Is(err, webdav.ErrCertificate) || errors.Is(err, errSharePlain) || unreachable(err) {
		return wordedLater("can't reach the share", locales.ComputerShareUnreachable, err)
	}
	return err
}
