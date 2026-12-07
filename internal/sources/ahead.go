package sources

import (
	"errors"
	"io"
	"sort"
)

// ErrNotDownloaded is why a read ahead of a Reader fails: the bytes it
// asks for haven't come yet.
var ErrNotDownloaded = errors.New("sources: the audio hasn't come yet")

// Ahead returns a reader of what came of the audio so far, more as it
// comes, apart from the Reader's own reads: a read of a byte that hasn't
// come fails with ErrNotDownloaded, rather than wait for it or start a
// download there. The engine reads ahead in a silence with it, to find
// whether it lasts to the end of the track (audio.Ahead, #552).
func (r *Reader) Ahead() (io.ReadSeekCloser, error) { return &ahead{r: r}, nil }

// ahead reads what a Reader downloaded, as Ahead returns it.
type ahead struct {
	r   *Reader
	pos int64
}

func (a *ahead) Read(b []byte) (int, error) {
	r := a.r
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.size >= 0 && a.pos >= r.size {
		return 0, io.EOF
	}
	i := sort.Search(len(r.spans), func(i int) bool { return r.spans[i].end() > a.pos })
	if i < len(r.spans) && r.spans[i].off <= a.pos {
		sp := r.spans[i]
		n := copy(b, sp.data[a.pos-sp.off:])
		a.pos += int64(n)
		return n, nil
	}
	return 0, ErrNotDownloaded
}

func (a *ahead) Seek(offset int64, whence int) (int64, error) {
	a.r.mu.Lock()
	size := a.r.size
	a.r.mu.Unlock()
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		offset += a.pos
	case io.SeekEnd:
		if size < 0 {
			return 0, errors.New("sources: the size is unknown")
		}
		offset += size
	default:
		return 0, errors.New("sources: invalid whence")
	}
	if offset < 0 {
		return 0, errors.New("sources: negative position")
	}
	a.pos = offset
	return offset, nil
}

func (a *ahead) Close() error { return nil }
