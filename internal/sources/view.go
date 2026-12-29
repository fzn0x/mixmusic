package sources

import (
	"context"
	"errors"
	"io"
)

// View reads the audio of a Reader from a place of its own, beside the
// Reader's reads and its other views, as each request of a cast device
// does. Of the original of a source that answers byte ranges, views far
// apart take the one download from each other, but with Options.Once: Ranged
// reads that.
type View struct {
	r   *Reader
	ctx context.Context
	pos int64
}

// View returns a view of the audio from its start, whose waits for bytes
// that haven't come yet end with ctx.
func (r *Reader) View(ctx context.Context) *View {
	context.AfterFunc(ctx, r.Wake)
	return &View{r: r, ctx: ctx}
}

// Read reads the audio, waiting for bytes that haven't come yet.
func (v *View) Read(b []byte) (int, error) {
	v.r.mu.Lock()
	defer v.r.mu.Unlock()
	n, err := v.r.read(b, v.pos, v.ctx.Err)
	v.pos += int64(n)
	return n, err
}

// Seek moves where Read reads. From the end, it waits for the audio's size
// (Size).
func (v *View) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		offset += v.pos
	case io.SeekEnd:
		size, err := v.r.Size(v.ctx)
		if err != nil {
			return 0, err
		}
		offset += size
	default:
		return 0, errors.New("sources: invalid whence")
	}
	if offset < 0 {
		return 0, errors.New("sources: negative position")
	}
	v.pos = offset
	return offset, nil
}

// Size returns the size of the audio, waiting for it until ctx ends: that
// of a transcode is known once it came whole.
func (r *Reader) Size(ctx context.Context) (int64, error) {
	defer context.AfterFunc(ctx, r.Wake)()
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.whole(ctx.Err)
}

// Err returns why the last download of the audio failed, or nil.
func (r *Reader) Err() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.err
}
