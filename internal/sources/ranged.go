package sources

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/fzn0x/mixmusic/internal/blockfile"
)

// ErrNoRanges is why Ranged can't read a file: its source answers a range
// of it with the whole.
var ErrNoRanges = errors.New("sources: the server answers no byte ranges")

// Ranged reads the original file of s by byte ranges, only the parts asked
// for, of which it keeps the last few: as each request of a cast device
// does, which knows nothing of the others. size is the file's, -1 when it
// isn't known. A range whose connection is lost is asked for again, as a
// Reader does, but for one from the file's start that the source didn't answer
// at all. Its reads stop once ctx ends, or Close.
func Ranged(ctx context.Context, client *http.Client, s Stream, size int64) *blockfile.File {
	return blockfile.New(ctx, size, func(ctx context.Context, off, n int64) ([]byte, int64, error) {
		for try := 0; ; try++ {
			data, size, answered, err := readRange(ctx, client, s, off, n)
			var refused *StatusError
			if err == nil || off == 0 && !answered || ctx.Err() != nil || errors.As(err, &refused) || errors.Is(err, ErrNoRanges) || try == reconnectTries {
				return data, size, err
			}
			select {
			case <-time.After(time.Duration(try+1) * time.Second):
			case <-ctx.Done():
			}
		}
	}, nil)
}

// readRange reads n bytes of the file of s from off, fewer at its end, and
// returns its size, -1 when the answer doesn't tell it, and whether the source
// answered.
func readRange(ctx context.Context, client *http.Client, s Stream, off, n int64) (data []byte, size int64, answered bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, stallTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.URL, nil)
	if err != nil {
		return nil, -1, false, err
	}
	asked := *req.URL
	var headers []string
	if s.Authorize != nil {
		s.Authorize(req)
		for k := range req.Header {
			headers = append(headers, k)
		}
	}
	req.Header.Set("Range", "bytes="+strconv.FormatInt(off, 10)+"-"+strconv.FormatInt(off+n-1, 10))
	// The bytes as the source keeps them, which a gzip of the transport
	// would number otherwise.
	req.Header.Set("Accept-Encoding", "identity")
	res, err := safeClient(client, &asked, strings.EqualFold(asked.Scheme, "https"), headers).Do(req)
	if err != nil {
		// Without the address, whose query may carry the sign-in.
		if ue := (*url.Error)(nil); errors.As(err, &ue) {
			ue.URL = ""
		}
		return nil, -1, false, err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusPartialContent:
		start, total, ok := contentRange(res.Header.Get("Content-Range"))
		if !ok || start != off {
			return nil, -1, true, &StatusError{Status: res.StatusCode}
		}
		size = total
	case http.StatusOK:
		// The whole file, which may be no longer than what was asked for.
		if off > 0 || res.ContentLength < 0 || res.ContentLength > n {
			return nil, -1, true, ErrNoRanges
		}
		size = res.ContentLength
	default:
		return nil, -1, true, &StatusError{Status: res.StatusCode}
	}
	data, err = io.ReadAll(io.LimitReader(res.Body, n))
	return data, size, true, err
}
