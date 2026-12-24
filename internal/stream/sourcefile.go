package stream

import (
	"bytes"
	"io"
	"io/fs"
	"strings"

	"github.com/fzn0x/mixmusic/internal/store"
)

// A Source whose audio all came, which this computer keeps a copy of
// with the same bytes, as a download or the cache's, reads that copy from
// then on, and drops the bytes it holds: a song of 7 minutes is about
// 7 MB in memory less, as it plays to its end and when it's played again
// (#1511). The copy is opened once, sharing deletes, so that clearing the
// cache or removing the download while the song plays still works, and
// the song plays on from the file it opened. A copy on storage that may
// go as the song plays, as an SD card or a USB drive, isn't read: the
// song stays in memory, as an eject would end it otherwise, and the file
// held open would keep the drive from being taken out.

// localCopy is a copy on this computer that a Source reads.
type localCopy interface {
	io.ReaderAt
	io.Closer
	Name() string
	Stat() (fs.FileInfo, error)
}

// lasting reports whether the file at path is on storage that stays as a
// song plays. Tests replace it.
var lasting = lastingFile

// lastingPath reports whether the file at path, on the system goos, is on
// storage that stays: not on a drive that is taken out, or unmounted, as
// an SD card or a USB drive. Windows asks the drive (lasting_windows.go).
func lastingPath(goos, path string) bool {
	switch goos {
	case "ios":
		return true
	case "android":
		// What the device keeps is under /data, and /storage/emulated or
		// /storage/self; a card or a USB drive is under /storage by its
		// ID, or /mnt/media_rw.
		if strings.HasPrefix(path, "/storage/") {
			return strings.HasPrefix(path, "/storage/emulated/") || strings.HasPrefix(path, "/storage/self/")
		}
		return !strings.HasPrefix(path, "/mnt/")
	case "darwin":
		// macOS mounts the disks besides its own under /Volumes.
		return !strings.HasPrefix(path, "/Volumes/")
	}
	for _, root := range []string{"/media/", "/run/media/", "/mnt/"} {
		if strings.HasPrefix(path, root) {
			return false
		}
	}
	return true
}

// spareWhole has the source read its audio from a copy on this computer
// once all of it came, as spare does, unless it did, or tries already. A
// download still under way, as the one from the start beside one ahead
// (KeepWhole), has the cache keep the track as it ends: the source waits
// for it. Its caller holds mu.
func (s *Source) spareWhole() {
	if s.p == nil || s.file != nil || s.sparing || s.closed || s.dl != nil || s.first != nil || s.size <= 0 ||
		len(s.spans) != 1 || s.spans[0].off != 0 || s.spans[0].end() != s.size {
		return
	}
	s.sparing = true
	// The span holds the whole audio: nothing writes over its bytes, as
	// put adds only those beyond its end.
	go s.spare(s.spans[0].data)
}

// spare looks for a copy on this computer of the audio data, with the
// same bytes, and reads it from then on in place of data.
func (s *Source) spare(data []byte) {
	f := s.p.sameCopy(s.videoID, s.path, data)
	if f == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		f.Close()
		return
	}
	s.file, s.spans, s.local = f, nil, true
	s.cond.Broadcast()
}

// readCopy reads the copy f at off, which its caller does without holding
// mu, so that a disk that answers slowly holds up no one else.
func readCopy(f localCopy, b []byte, off int64) (int, error) {
	n, err := f.ReadAt(b, off)
	if err == io.EOF && n > 0 {
		err = nil
	}
	return n, err
}

// sameCopy opens the first copy on this computer of the audio at path of
// a video whose bytes are data, on storage that stays, or returns nil: a
// download, as what is kept holds stereo audio only, or the cache's copy.
// Another, as a download of another quality made while the song played,
// isn't read.
func (p *Proxy) sameCopy(videoID, path string, data []byte) localCopy {
	var opens []func() (io.ReadSeekCloser, bool)
	switch path {
	case Path(videoID):
		opens = append(opens, func() (io.ReadSeekCloser, bool) { return p.openKept(videoID) })
		if p.Cache != nil {
			opens = append(opens, func() (io.ReadSeekCloser, bool) { return p.Cache.openFile(videoID) })
		}
	case SurroundPath(videoID):
		if p.Cache != nil {
			opens = append(opens, func() (io.ReadSeekCloser, bool) { return p.Cache.openFile(SurroundKey(videoID)) })
		}
	}
	for _, open := range opens {
		r, ok := open()
		if !ok {
			continue
		}
		if f, ok := r.(localCopy); ok && lasting(f.Name()) && sameBytes(f, data) {
			return f
		}
		r.Close()
	}
	return nil
}

// openKept opens the download of a video, if there is one.
func (p *Proxy) openKept(videoID string) (io.ReadSeekCloser, bool) {
	switch k := p.Kept.(type) {
	case Opener:
		return k.OpenFile(videoID)
	case Filed:
		if path, ok := k.File(videoID); ok {
			if f, err := store.OpenShared(path); err == nil {
				return f, true
			}
		}
	}
	return nil, false
}

// sameBytes reports whether f holds data, and no more.
func sameBytes(f localCopy, data []byte) bool {
	if st, err := f.Stat(); err != nil || st.Size() != int64(len(data)) {
		return false
	}
	buf := make([]byte, 64<<10)
	for off := 0; off < len(data); {
		n := min(len(buf), len(data)-off)
		if m, _ := f.ReadAt(buf[:n], int64(off)); m != n || !bytes.Equal(buf[:n], data[off:off+n]) {
			return false
		}
		off += n
	}
	return true
}
