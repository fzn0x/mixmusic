package webdav

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/fzn0x/mixmusic/internal/blockfile"
)

// blockSize is how much of a file a request asks for: reading in order
// asks for two blocks at once, the next one ahead (internal/blockfile).
const blockSize = blockfile.BlockSize

// File is a file of the folder, read as a scan of the library reads a
// file of music: its tags and its length, at its head and its tail, by
// ranged GETs of whole blocks, of which it keeps the last few
// (blockfile.File). It is safe for concurrent use.
type File = blockfile.File

// Open returns the file at p, a path in the folder, of size bytes, as the
// listing told: -1 when it didn't. Its reads stop once ctx ends, or Close.
func (c *Client) Open(ctx context.Context, p string, size int64) (*File, error) {
	if !validPath(p) || p == "" {
		return nil, fmt.Errorf("webdav: not a path in the folder: %q", p)
	}
	return blockfile.New(ctx, size, func(ctx context.Context, off, n int64) ([]byte, int64, error) {
		return c.readRange(ctx, p, off, n)
	}, nil), nil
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
