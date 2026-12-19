package webdav

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// blockSize is how much of a file a request asks for: reading in order
// asks for two blocks at once, the next one ahead. keepBlocks bounds the
// blocks a File keeps, the last read.
const (
	blockSize  = 256 << 10
	keepBlocks = 8
)

// File is a file of the folder, read as a scan of the library reads a
// file of music: its tags and its length, at its head and its tail. It
// reads by ranged GETs of whole blocks, keeping the last few, so that what
// is read again costs nothing and a file's middle is never fetched for
// them. It is safe for concurrent use; a Read and a Seek share where it
// reads.
type File struct {
	c    *Client
	path string
	ctx  context.Context
	stop context.CancelFunc

	mu sync.Mutex
	// size is the file's size, -1 until an answer tells it.
	size   int64
	pos    int64
	blocks map[int64][]byte
	// order are the blocks kept, the last read last; next is the block
	// after the last read, which a read in order asks for.
	order  []int64
	next   int64
	closed bool
}

// Open returns the file at p, a path in the folder, of size bytes, as the
// listing told: -1 when it didn't. Its reads stop once ctx ends, or Close.
func (c *Client) Open(ctx context.Context, p string, size int64) (*File, error) {
	if !validPath(p) || p == "" {
		return nil, fmt.Errorf("webdav: not a path in the folder: %q", p)
	}
	ctx, stop := context.WithCancel(ctx)
	return &File{c: c, path: p, ctx: ctx, stop: stop, size: max(size, -1), blocks: map[int64][]byte{}, next: -1}, nil
}

// ReadAt reads len(b) bytes of the file from off, fewer at its end, with
// io.EOF.
func (f *File) ReadAt(b []byte, off int64) (int, error) {
	if off < 0 {
		return 0, errors.New("webdav: negative offset")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for n < len(b) {
		if f.closed {
			return n, errors.New("webdav: file closed")
		}
		at := off + int64(n)
		if f.size >= 0 && at >= f.size {
			return n, io.EOF
		}
		i := at / blockSize
		data, err := f.block(i)
		if err != nil {
			return n, err
		}
		within := at - i*blockSize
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
	data, size, err := f.c.readRange(f.ctx, f.path, i*blockSize, count*blockSize)
	if err != nil {
		return nil, err
	}
	if size >= 0 {
		f.size = size
	}
	for k := range count {
		from := min(k*blockSize, int64(len(data)))
		to := min(from+blockSize, int64(len(data)))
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
// first when the listing didn't tell it.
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
			return 0, errors.New("webdav: the server doesn't tell the file's size")
		}
		offset += f.size
	default:
		return 0, errors.New("webdav: invalid whence")
	}
	if offset < 0 {
		return 0, errors.New("webdav: negative position")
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

// Wake does nothing: a read waits for its request alone, which Close
// stops.
func (f *File) Wake() {}

// Close stops a request under way, and drops the blocks.
func (f *File) Close() error {
	f.stop()
	f.mu.Lock()
	f.closed = true
	f.blocks, f.order = nil, nil
	f.mu.Unlock()
	return nil
}

// readRange reads n bytes of the file at p from off, fewer at its end,
// none past it, and returns the file's size when the answer tells it, -1
// when it doesn't.
func (c *Client) readRange(ctx context.Context, p string, off, n int64) ([]byte, int64, error) {
	u, err := c.urlOf(p, false)
	if err != nil {
		return nil, -1, err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, -1, err
	}
	req.Header.Set("Range", "bytes="+strconv.FormatInt(off, 10)+"-"+strconv.FormatInt(off+n-1, 10))
	// The bytes as the server keeps them, which a gzip of the transport
	// would number otherwise.
	req.Header.Set("Accept-Encoding", "identity")
	c.Authorize(req)
	res, err := c.hc.Do(req)
	if err != nil {
		return nil, -1, netError(err)
	}
	defer res.Body.Close()
	size := int64(-1)
	switch res.StatusCode {
	case http.StatusPartialContent:
		start, total, ok := contentRange(res.Header.Get("Content-Range"))
		if !ok || start != off {
			return nil, -1, &StatusError{Status: res.StatusCode}
		}
		size = total
	case http.StatusOK:
		if off > 0 {
			return nil, -1, ErrNoRanges
		}
		size = res.ContentLength
	case http.StatusRequestedRangeNotSatisfiable:
		// Past the file's end: its size is after "*/".
		if _, total, ok := contentRange(res.Header.Get("Content-Range")); ok {
			size = total
		}
		return nil, size, nil
	default:
		return nil, -1, statusError(res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, n))
	if err != nil {
		return nil, -1, netError(err)
	}
	return data, size, nil
}

// contentRange reads a Content-Range header, "bytes 100-199/1000" or
// "bytes */1000": where its bytes start, -1 for none, and the size of the
// whole, -1 when it's "*".
func contentRange(v string) (start, size int64, ok bool) {
	rest, ok := strings.CutPrefix(v, "bytes ")
	if !ok {
		return 0, 0, false
	}
	span, total, ok := strings.Cut(rest, "/")
	if !ok {
		return 0, 0, false
	}
	size = -1
	if total != "*" {
		n, err := strconv.ParseInt(total, 10, 64)
		if err != nil || n < 0 {
			return 0, 0, false
		}
		size = n
	}
	if span == "*" {
		return -1, size, true
	}
	from, _, ok := strings.Cut(span, "-")
	if !ok {
		return 0, 0, false
	}
	start, err := strconv.ParseInt(from, 10, 64)
	if err != nil || start < 0 {
		return 0, 0, false
	}
	return start, size, true
}
