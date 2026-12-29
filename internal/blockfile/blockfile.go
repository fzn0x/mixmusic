// Package blockfile reads a file of a server over the network in blocks,
// as a scan of the library reads a file of music: its tags and its length,
// at its head and its tail. A File fetches whole blocks of the file through
// the function its server's client gives, keeping the last few, so that
// what is read again costs nothing and a file's middle is never fetched for
// them; a read in order fetches the next block with its own. The network
// folders of music (#925) read their files through it: a WebDAV server's
// by ranged GETs, an SMB server's by its reads.
package blockfile

import (
	"context"
	"errors"
	"io"
	"slices"
	"sync"
)

// ErrNoSize is why a File can't be read from its end: its server doesn't tell
// its size.
var ErrNoSize = errors.New("blockfile: the server doesn't tell the file's size")

// BlockSize is how much of a file a fetch asks for: reading in order asks
// for two blocks at once, the next one ahead. keepBlocks bounds the blocks
// a File keeps, the last read.
const (
	BlockSize  = 256 << 10
	keepBlocks = 8
)

// Fetch reads n bytes of a file from off, fewer at its end, none past it,
// and returns the file's size when its server tells it, -1 when it
// doesn't. It stops once ctx ends.
type Fetch func(ctx context.Context, off, n int64) (data []byte, size int64, err error)

// File is a file of a server, read through a Fetch. It is safe for
// concurrent use; a Read and a Seek share where it reads.
type File struct {
	fetch Fetch
	ctx   context.Context
	stop  context.CancelFunc
	// closed, if set, is called once as the file is closed.
	onClose func()

	mu sync.Mutex
	// size is the file's size, -1 until a fetch tells it.
	size   int64
	pos    int64
	blocks map[int64][]byte
	// order are the blocks kept, the last read last; next is the block
	// after the last read, which a read in order asks for.
	order  []int64
	next   int64
	closed bool
}

// New returns a file of size bytes, -1 when unknown, read through fetch.
// Its reads stop once ctx ends, or Close; onClose, if set, is called as it
// closes.
func New(ctx context.Context, size int64, fetch Fetch, onClose func()) *File {
	ctx, stop := context.WithCancel(ctx)
	return &File{fetch: fetch, ctx: ctx, stop: stop, onClose: onClose, size: max(size, -1), blocks: map[int64][]byte{}, next: -1}
}

// ReadAt reads len(b) bytes of the file from off, fewer at its end, with
// io.EOF.
func (f *File) ReadAt(b []byte, off int64) (int, error) {
	if off < 0 {
		return 0, errors.New("blockfile: negative offset")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for n < len(b) {
		if f.closed {
			return n, errors.New("blockfile: file closed")
		}
		at := off + int64(n)
		if f.size >= 0 && at >= f.size {
			return n, io.EOF
		}
		i := at / BlockSize
		data, err := f.block(i)
		if err != nil {
			return n, err
		}
		within := at - i*BlockSize
		if within >= int64(len(data)) {
			return n, io.EOF // the file ends in this block
		}
		n += copy(b[n:], data[within:])
	}
	return n, nil
}

// block returns block i of the file, kept or fetched: with the next one,
// when it follows the last block read. Its caller holds mu.
func (f *File) block(i int64) ([]byte, error) {
	if data, ok := f.blocks[i]; ok {
		f.touch(i)
		return data, nil
	}
	count := int64(1)
	if i == f.next && i > 0 {
		count = 2
	}
	data, size, err := f.fetch(f.ctx, i*BlockSize, count*BlockSize)
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > count*BlockSize {
		data = data[:count*BlockSize]
	}
	if size >= 0 {
		f.size = size
	}
	for k := range count {
		from := min(k*BlockSize, int64(len(data)))
		to := min(from+BlockSize, int64(len(data)))
		f.blocks[i+k] = data[from:to:to]
		f.touch(i + k)
	}
	f.touch(i)
	f.next = i + 1
	return f.blocks[i], nil
}

// touch keeps block i as the last read, dropping the oldest past
// keepBlocks. Its caller holds mu.
func (f *File) touch(i int64) {
	f.order = slices.DeleteFunc(f.order, func(j int64) bool { return j == i })
	f.order = append(f.order, i)
	for len(f.order) > keepBlocks {
		delete(f.blocks, f.order[0])
		f.order = f.order[1:]
	}
}

// Read reads from where the file is read.
func (f *File) Read(b []byte) (int, error) {
	f.mu.Lock()
	pos := f.pos
	f.mu.Unlock()
	n, err := f.ReadAt(b, pos)
	f.mu.Lock()
	f.pos = pos + int64(n)
	f.mu.Unlock()
	if n > 0 && err == io.EOF {
		err = nil
	}
	return n, err
}

// Seek moves where the file is read. From its end, the size is fetched
// first when it isn't known.
func (f *File) Seek(offset int64, whence int) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		offset += f.pos
	case io.SeekEnd:
		if f.size < 0 {
			if _, err := f.block(0); err != nil {
				return 0, err
			}
		}
		if f.size < 0 {
			return 0, ErrNoSize
		}
		offset += f.size
	default:
		return 0, errors.New("blockfile: invalid whence")
	}
	if offset < 0 {
		return 0, errors.New("blockfile: negative position")
	}
	f.pos = offset
	return offset, nil
}

// Size is the file's size, -1 while it's unknown.
func (f *File) Size() int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.size
}

// Wake does nothing: a read waits for its fetch alone, which Close stops.
func (f *File) Wake() {}

// Close stops a fetch under way, and drops the blocks.
func (f *File) Close() error {
	f.stop()
	f.mu.Lock()
	closed := f.closed
	f.closed = true
	f.blocks, f.order = nil, nil
	f.mu.Unlock()
	if !closed && f.onClose != nil {
		f.onClose()
	}
	return nil
}
