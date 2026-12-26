package stream

import (
	"errors"
	"io"
	"net/http"
	"sort"

	"github.com/fzn0x/mixmusic/internal/store"
)

// ErrNotDownloaded is why audio can't be read without the network: the
// bytes asked for aren't on this computer yet.
var ErrNotDownloaded = errors.New("stream: the audio isn't downloaded yet")

// Filed is a Store that tells the file it keeps a video's audio in, as
// the downloads do.
type Filed interface {
	File(videoID string) (string, bool)
}

// Replaced is a Store whose file of a video's audio another may take the place
// of, as a download made again in a better quality (#1618): it serves the one
// before too, of size bytes, to a song that started with it.
type Replaced interface {
	ServeReplaced(w http.ResponseWriter, r *http.Request, videoID string, size int64) bool
}

// serveKept answers r with what is kept of the audio of a video, of which src
// asks for a part: the file it started with, if it did.
func (p *Proxy) serveKept(src client, w http.ResponseWriter, r *http.Request, videoID string) bool {
	if p.Kept == nil {
		return false
	}
	if src.fromHere(func() bool { return p.Kept.Serve(w, r, videoID) }) {
		return true
	}
	before, ok := p.Kept.(Replaced)
	size, here := src.startedHere()
	return ok && here && src.fromHere(func() bool { return before.ServeReplaced(w, r, videoID, size) })
}

// Opener is a Store that opens the file it keeps a video's audio in, and
// closes it once the storage it is on goes, as an SD card that ejects,
// as the downloads do (#1440).
type Opener interface {
	OpenFile(videoID string) (io.ReadSeekCloser, bool)
}

// Downloaded returns a reader of the audio of a video that reads only
// what is on this computer already: its download, the cache's copy, or
// the bytes a Source open of it downloaded so far, more as they come. A
// read of a byte that isn't there fails with ErrNotDownloaded, rather
// than download it, which would move the Source's download there: as
// Automix measures the end of a song as it plays (#551). It fails with
// ErrNotDownloaded when there is none of the audio.
func (p *Proxy) Downloaded(videoID string) (io.ReadSeekCloser, error) {
	if o, ok := p.Kept.(Opener); ok {
		if file, ok := o.OpenFile(videoID); ok {
			return file, nil
		}
	} else if f, ok := p.Kept.(Filed); ok {
		if path, ok := f.File(videoID); ok {
			if file, err := store.OpenShared(path); err == nil {
				return file, nil
			}
		}
	}
	if p.Cache != nil {
		if file, ok := p.Cache.openFile(videoID); ok {
			return file, nil
		}
	}
	p.mu.Lock()
	var s *Source
	for _, path := range []string{Path(videoID), SurroundPath(videoID), AACPath(videoID)} {
		if s = p.sources[path]; s != nil {
			break
		}
	}
	p.mu.Unlock()
	if s == nil {
		return nil, ErrNotDownloaded
	}
	return &downloaded{s: s}, nil
}

// opened keeps s, open, for Downloaded to read.
func (p *Proxy) opened(s *Source) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.sources == nil {
		p.sources = map[string]*Source{}
	}
	p.sources[s.path] = s
}

// closed forgets s, as it closes.
func (p *Proxy) closed(s *Source) {
	p.mu.Lock()
	open := p.sources[s.path] == s
	if open {
		delete(p.sources, s.path)
	}
	p.mu.Unlock()
	if open && p.Closed != nil {
		p.Closed()
	}
}

// downloaded reads the bytes a Source downloaded, as Downloaded returns
// it.
type downloaded struct {
	s   *Source
	pos int64
}

func (d *downloaded) Read(b []byte) (int, error) {
	s := d.s
	s.mu.Lock()
	if s.size >= 0 && d.pos >= s.size {
		s.mu.Unlock()
		return 0, io.EOF
	}
	if f := s.file; f != nil {
		s.mu.Unlock()
		n, err := readCopy(f, b, d.pos)
		d.pos += int64(n)
		return n, err
	}
	defer s.mu.Unlock()
	i := sort.Search(len(s.spans), func(i int) bool { return s.spans[i].end() > d.pos })
	if i < len(s.spans) && s.spans[i].off <= d.pos {
		sp := s.spans[i]
		n := copy(b, sp.data[d.pos-sp.off:])
		d.pos += int64(n)
		return n, nil
	}
	return 0, ErrNotDownloaded
}

func (d *downloaded) Seek(offset int64, whence int) (int64, error) {
	d.s.mu.Lock()
	size := d.s.size
	d.s.mu.Unlock()
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		offset += d.pos
	case io.SeekEnd:
		if size < 0 {
			return 0, errors.New("stream: the size is unknown")
		}
		offset += size
	default:
		return 0, errors.New("stream: invalid whence")
	}
	if offset < 0 {
		return 0, errors.New("stream: negative position")
	}
	d.pos = offset
	return offset, nil
}

func (d *downloaded) Close() error { return nil }
