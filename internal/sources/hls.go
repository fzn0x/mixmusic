package sources

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	// maxHLSPlaylist bounds the size of an HLS playlist, in bytes.
	maxHLSPlaylist = 2 << 20
	// maxHLSSegments bounds the segments in one VOD HLS playlist.
	maxHLSSegments = 4000
	// maxHLSSegmentBytes bounds one HLS segment or initialization map.
	maxHLSSegmentBytes = 32 << 20
	// maxHLSBytes bounds the total audio fetched from one VOD HLS playlist.
	maxHLSBytes = 512 << 20
	// hlsSniffBytes covers "#EXTM3U" with an optional UTF-8 BOM.
	hlsSniffBytes = 10
)

// errHLS marks non-retryable HLS playlist errors.
var errHLS = errors.New("sources: unsupported HLS playlist")

type hlsPart struct {
	uri        string
	rangeStart int64
	rangeLen   int64
}

type hlsRange struct {
	length    int64
	offset    int64
	hasOffset bool
}

type hlsParsed struct {
	master   string
	init     *hlsPart
	segments []hlsPart
}

type stallResetReader struct {
	r     io.Reader
	stall *time.Timer
}

func (s stallResetReader) Read(p []byte) (int, error) {
	n, err := s.r.Read(p)
	if n > 0 {
		s.stall.Reset(stallTimeout)
	}
	return n, err
}

// readHLSStart detects whether res is an HLS playlist. For explicit HLS
// responses (format hint, mpegurl media type, or .m3u8/.m3u path) it reads
// the whole playlist. For text/* responses it peeks up to hlsSniffBytes and
// returns head untouched when the body does not begin with #EXTM3U. Other
// responses return immediately without touching res.Body.
func readHLSStart(ctx context.Context, stall *time.Timer, res *http.Response, format string) (head, playlist []byte, isHLS bool, err error) {
	f := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(format), "."))
	mediaType, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	mediaType = strings.ToLower(mediaType)
	urlPath := ""
	if res.Request != nil && res.Request.URL != nil {
		urlPath = strings.ToLower(res.Request.URL.Path)
	}
	explicit := f == "hls" || f == "m3u8" || strings.Contains(mediaType, "mpegurl") ||
		strings.HasSuffix(urlPath, ".m3u8") || strings.HasSuffix(urlPath, ".m3u")
	if !explicit && !strings.HasPrefix(mediaType, "text/") {
		return nil, nil, false, nil
	}
	sr := stallResetReader{r: res.Body, stall: stall}
	if !explicit {
		var buf [hlsSniffBytes]byte
		n := 0
		hitEOF := false
		for n < len(buf) {
			k, rerr := sr.Read(buf[n:])
			n += k
			if n > 0 && !couldBeEXTM3U(buf[:n]) {
				return buf[:n], nil, false, nil
			}
			if rerr != nil {
				if rerr != io.EOF {
					return nil, nil, false, rerr
				}
				hitEOF = true
				break
			}
		}
		head = buf[:n]
		if !hasEXTM3U(head) {
			return head, nil, false, nil
		}
		if hitEOF {
			return nil, head, true, nil
		}
		rest, rerr := io.ReadAll(io.LimitReader(sr, int64(maxHLSPlaylist-len(head)+1)))
		if rerr != nil {
			return nil, nil, false, rerr
		}
		if len(head)+len(rest) > maxHLSPlaylist {
			return nil, nil, false, fmt.Errorf("%w: playlist is larger than %d MB", errHLS, maxHLSPlaylist>>20)
		}
		playlist = make([]byte, 0, len(head)+len(rest))
		playlist = append(playlist, head...)
		playlist = append(playlist, rest...)
		return nil, playlist, true, nil
	}
	data, rerr := io.ReadAll(io.LimitReader(sr, int64(maxHLSPlaylist+1)))
	if rerr != nil {
		return nil, nil, false, rerr
	}
	if len(data) > maxHLSPlaylist {
		return nil, nil, false, fmt.Errorf("%w: playlist is larger than %d MB", errHLS, maxHLSPlaylist>>20)
	}
	if ctx.Err() != nil {
		return nil, nil, false, ctx.Err()
	}
	return nil, data, true, nil
}

// downloadHLS parses playlist (following at most one master-to-media hop),
// buffers the initialization map and first segment before calling ready, then
// fetches the remaining segments in order into r.
func (r *Reader) downloadHLS(ctx context.Context, d *download, ready func(), initialURL, playlistURL *url.URL, requireHTTPS bool, authHeaders []string, playlist []byte) error {
	client := safeClient(r.client, initialURL, requireHTTPS, authHeaders)
	parsed, err := parseHLSPlaylist(string(playlist), playlistURL, requireHTTPS)
	if err != nil {
		return err
	}
	if parsed.master != "" {
		mediaURL, err := url.Parse(parsed.master)
		if err != nil || !validScheme(mediaURL, requireHTTPS) {
			return fmt.Errorf("%w: invalid media playlist URL", errHLS)
		}
		data, finalURL, _, err := r.fetchHLSPart(ctx, client, initialURL, hlsPart{uri: parsed.master}, maxHLSPlaylist, 0)
		if err != nil {
			return err
		}
		parsed, err = parseHLSPlaylist(string(data), finalURL, requireHTTPS)
		if err != nil {
			return err
		}
		if parsed.master != "" {
			return fmt.Errorf("%w: nested master playlists aren't supported", errHLS)
		}
	}

	var parts []hlsPart
	firstReady := 0
	if parsed.init != nil {
		parts = append(parts, *parsed.init)
		firstReady = 1
	}
	parts = append(parts, parsed.segments...)

	var total int64
	var discarded int64
	answered := false
	for i, part := range parts {
		maxDiscard := maxHLSBytes - total - discarded
		data, _, discardedNow, err := r.fetchHLSPart(ctx, client, initialURL, part, maxHLSSegmentBytes, maxDiscard)
		if err != nil {
			return err
		}
		discarded += discardedNow
		total += int64(len(data))
		if total > maxHLSBytes {
			return fmt.Errorf("%w: stream is larger than %d MB", errHLS, maxHLSBytes>>20)
		}
		r.mu.Lock()
		if r.dl != d {
			r.mu.Unlock()
			return nil
		}
		r.put(d.at, data)
		d.at += int64(len(data))
		r.cond.Broadcast()
		r.mu.Unlock()
		if !answered && i >= firstReady {
			answered = true
			ready()
		}
	}
	if !answered {
		ready()
	}
	return nil
}

// fetchHLSPart fetches one playlist, initialization map, or segment with
// stall timeout and retries for transient errors. Authorize runs only when
// the target shares origin with initialURL.
func (r *Reader) fetchHLSPart(ctx context.Context, client *http.Client, initialURL *url.URL, part hlsPart, limit, maxDiscard int64) ([]byte, *url.URL, int64, error) {
	var err error
	var totalDiscarded int64
	for try := 0; ; try++ {
		var data []byte
		var finalURL *url.URL
		var lost bool
		var discarded int64
		data, finalURL, discarded, lost, err = r.requestHLSPart(ctx, client, initialURL, part, limit, maxDiscard-totalDiscarded)
		totalDiscarded += discarded
		if err == nil {
			return data, finalURL, totalDiscarded, nil
		}
		if ctx.Err() != nil || !lost || try == reconnectTries {
			return nil, nil, totalDiscarded, err
		}
		select {
		case <-time.After(time.Duration(try+1) * time.Second):
		case <-ctx.Done():
			return nil, nil, totalDiscarded, ctx.Err()
		}
	}
}

func (r *Reader) requestHLSPart(ctx context.Context, client *http.Client, initialURL *url.URL, part hlsPart, limit, maxDiscard int64) ([]byte, *url.URL, int64, bool, error) {
	pctx, cancel := context.WithCancel(ctx)
	defer cancel()
	req, err := http.NewRequestWithContext(pctx, http.MethodGet, part.uri, nil)
	if err != nil {
		return nil, nil, 0, false, err
	}
	if r.s.Authorize != nil && sameOrigin(req.URL, initialURL) {
		r.s.Authorize(req)
	}
	if part.rangeLen > 0 {
		end := part.rangeStart + part.rangeLen - 1
		req.Header.Set("Range", "bytes="+strconv.FormatInt(part.rangeStart, 10)+"-"+strconv.FormatInt(end, 10))
	}
	stall := time.AfterFunc(stallTimeout, cancel)
	defer stall.Stop()
	res, err := client.Do(req)
	if err != nil {
		if stalled(pctx, stall) {
			err = errStalled
		}
		return nil, nil, 0, !errors.Is(err, errHLS), err
	}
	defer res.Body.Close()
	sr := stallResetReader{r: res.Body, stall: stall}
	switch res.StatusCode {
	case http.StatusPartialContent:
		if part.rangeLen <= 0 {
			return nil, nil, 0, false, &StatusError{Status: res.StatusCode}
		}
		start, _, ok := contentRange(res.Header.Get("Content-Range"))
		if !ok || start != part.rangeStart {
			return nil, nil, 0, false, &StatusError{Status: res.StatusCode}
		}
		if part.rangeLen > limit {
			return nil, nil, 0, false, fmt.Errorf("%w: segment is larger than %d MB", errHLS, limit>>20)
		}
		data, rerr := io.ReadAll(io.LimitReader(sr, part.rangeLen+1))
		if rerr != nil {
			if stalled(pctx, stall) {
				rerr = errStalled
			}
			return nil, nil, 0, true, rerr
		}
		if int64(len(data)) != part.rangeLen {
			return nil, nil, 0, true, io.ErrUnexpectedEOF
		}
		return data, res.Request.URL, 0, false, nil
	case http.StatusOK:
		if part.rangeLen > 0 {
			if part.rangeLen > limit {
				return nil, nil, 0, false, fmt.Errorf("%w: segment is larger than %d MB", errHLS, limit>>20)
			}
			if part.rangeStart > maxDiscard {
				return nil, nil, 0, false, fmt.Errorf("%w: byte-range fallback exceeds %d MB", errHLS, maxHLSBytes>>20)
			}
			if res.ContentLength >= 0 && res.ContentLength < part.rangeStart+part.rangeLen {
				return nil, nil, 0, true, io.ErrUnexpectedEOF
			}
			var discarded int64
			if part.rangeStart > 0 {
				var rerr error
				discarded, rerr = io.CopyN(io.Discard, sr, part.rangeStart)
				if rerr != nil {
					if stalled(pctx, stall) {
						rerr = errStalled
					}
					return nil, nil, discarded, true, rerr
				}
			}
			data, rerr := io.ReadAll(io.LimitReader(sr, part.rangeLen))
			if rerr != nil {
				if stalled(pctx, stall) {
					rerr = errStalled
				}
				return nil, nil, discarded, true, rerr
			}
			if int64(len(data)) != part.rangeLen {
				return nil, nil, discarded, true, io.ErrUnexpectedEOF
			}
			return data, res.Request.URL, discarded, false, nil
		}
		data, rerr := io.ReadAll(io.LimitReader(sr, limit+1))
		if rerr != nil {
			if stalled(pctx, stall) {
				rerr = errStalled
			}
			return nil, nil, 0, true, rerr
		}
		if int64(len(data)) > limit {
			return nil, nil, 0, false, fmt.Errorf("%w: segment is larger than %d MB", errHLS, limit>>20)
		}
		return data, res.Request.URL, 0, false, nil
	default:
		return nil, nil, 0, false, &StatusError{Status: res.StatusCode}
	}
}

// parseHLSPlaylist parses a VOD media playlist or master playlist per RFC 8216.
// Errors wrap errHLS and never quote playlist URLs.
func parseHLSPlaylist(text string, base *url.URL, requireHTTPS bool) (hlsParsed, error) {
	text, ok := strings.CutPrefix(strings.TrimPrefix(text, "\ufeff"), "#EXTM3U")
	if !ok {
		return hlsParsed{}, fmt.Errorf("%w: no #EXTM3U", errHLS)
	}
	type streamVariant struct {
		bandwidth  int64
		audioGroup string
		uri        string
	}
	type audioRendition struct {
		groupID   string
		isDefault bool
		uri       string
	}
	var (
		isMaster    bool
		variants    []streamVariant
		audioTracks []audioRendition
		pendingVar  *streamVariant

		ended        bool
		initPart     *hlsPart
		segments     []hlsPart
		pendingRange *hlsRange
		lastRangeEnd = map[string]int64{}
	)
	for text != "" {
		var line string
		line, text, _ = strings.Cut(text, "\n")
		line = strings.TrimSpace(line)
		switch {
		case line == "":
		case strings.HasPrefix(line, "#EXT"):
			tag, value, _ := strings.Cut(line, ":")
			switch tag {
			case "#EXT-X-STREAM-INF":
				isMaster = true
				attrs := hlsAttributes(value)
				bw, _ := strconv.ParseInt(attrs["BANDWIDTH"], 10, 64)
				pendingVar = &streamVariant{bandwidth: bw, audioGroup: attrs["AUDIO"]}
			case "#EXT-X-MEDIA":
				isMaster = true
				attrs := hlsAttributes(value)
				if attrs["TYPE"] == "AUDIO" {
					var uri string
					if attrs["URI"] != "" {
						var err error
						uri, err = resolveHLSURL(base, attrs["URI"], requireHTTPS)
						if err != nil {
							return hlsParsed{}, err
						}
					}
					audioTracks = append(audioTracks, audioRendition{
						groupID:   attrs["GROUP-ID"],
						isDefault: attrs["DEFAULT"] == "YES",
						uri:       uri,
					})
				}
			case "#EXT-X-I-FRAME-STREAM-INF":
				isMaster = true
			case "#EXT-X-KEY":
				if method := hlsAttributes(value)["METHOD"]; method != "" && method != "NONE" {
					return hlsParsed{}, fmt.Errorf("%w: encrypted HLS audio isn't supported", errHLS)
				}
			case "#EXT-X-ENDLIST":
				ended = true
			case "#EXT-X-MAP":
				attrs := hlsAttributes(value)
				rawURI := attrs["URI"]
				if rawURI == "" {
					return hlsParsed{}, fmt.Errorf("%w: initialization map has no URI", errHLS)
				}
				uri, err := resolveHLSURL(base, rawURI, requireHTTPS)
				if err != nil {
					return hlsParsed{}, err
				}
				part := hlsPart{uri: uri}
				if br := attrs["BYTERANGE"]; br != "" {
					rng, err := parseHLSByteRange(br)
					if err != nil {
						return hlsParsed{}, err
					}
					part.rangeLen = rng.length
					if rng.hasOffset {
						part.rangeStart = rng.offset
					}
				}
				if initPart != nil && *initPart != part {
					return hlsParsed{}, fmt.Errorf("%w: HLS playlists that switch initialization segments aren't supported", errHLS)
				}
				initPart = &part
			case "#EXT-X-BYTERANGE":
				rng, err := parseHLSByteRange(value)
				if err != nil {
					return hlsParsed{}, err
				}
				pendingRange = &rng
			}
		case strings.HasPrefix(line, "#"):
		default:
			uri, err := resolveHLSURL(base, line, requireHTTPS)
			if err != nil {
				return hlsParsed{}, err
			}
			if pendingVar != nil {
				pendingVar.uri = uri
				variants = append(variants, *pendingVar)
				pendingVar = nil
				continue
			}
			if isMaster {
				continue
			}
			part := hlsPart{uri: uri}
			if pendingRange != nil {
				if pendingRange.hasOffset {
					part.rangeStart = pendingRange.offset
				} else if prev, ok := lastRangeEnd[uri]; ok {
					part.rangeStart = prev
				} else {
					return hlsParsed{}, fmt.Errorf("%w: byte range has no offset", errHLS)
				}
				part.rangeLen = pendingRange.length
				if part.rangeStart > math.MaxInt64-part.rangeLen {
					return hlsParsed{}, fmt.Errorf("%w: byte range overflows", errHLS)
				}
				lastRangeEnd[uri] = part.rangeStart + part.rangeLen
				pendingRange = nil
			}
			segments = append(segments, part)
			if len(segments) > maxHLSSegments {
				return hlsParsed{}, fmt.Errorf("%w: playlist has more than %d segments", errHLS, maxHLSSegments)
			}
		}
	}
	if isMaster {
		if len(variants) > 0 {
			best := variants[0]
			for _, v := range variants[1:] {
				if v.bandwidth > best.bandwidth {
					best = v
				}
			}
			if best.audioGroup != "" {
				var pick string
				for _, a := range audioTracks {
					if a.groupID != best.audioGroup {
						continue
					}
					if a.isDefault {
						if a.uri != "" {
							return hlsParsed{master: a.uri}, nil
						}
						return hlsParsed{master: best.uri}, nil
					}
					if pick == "" && a.uri != "" {
						pick = a.uri
					}
				}
				if pick != "" {
					return hlsParsed{master: pick}, nil
				}
			}
			return hlsParsed{master: best.uri}, nil
		}
		var pick string
		for _, a := range audioTracks {
			if a.uri == "" {
				continue
			}
			if a.isDefault {
				return hlsParsed{master: a.uri}, nil
			}
			if pick == "" {
				pick = a.uri
			}
		}
		if pick != "" {
			return hlsParsed{master: pick}, nil
		}
		return hlsParsed{}, fmt.Errorf("%w: master playlist has no playable stream", errHLS)
	}
	if !ended {
		return hlsParsed{}, fmt.Errorf("%w: live HLS playlists aren't supported", errHLS)
	}
	if len(segments) == 0 {
		return hlsParsed{}, fmt.Errorf("%w: playlist has no segments", errHLS)
	}
	return hlsParsed{init: initPart, segments: segments}, nil
}

func parseHLSByteRange(s string) (hlsRange, error) {
	s = strings.TrimSpace(s)
	lenStr, offStr, hasOff := strings.Cut(s, "@")
	length, err := strconv.ParseInt(lenStr, 10, 64)
	if err != nil || length <= 0 {
		return hlsRange{}, fmt.Errorf("%w: invalid byte range", errHLS)
	}
	out := hlsRange{length: length}
	if hasOff {
		off, err := strconv.ParseInt(offStr, 10, 64)
		if err != nil || off < 0 {
			return hlsRange{}, fmt.Errorf("%w: invalid byte range offset", errHLS)
		}
		if off > math.MaxInt64-length {
			return hlsRange{}, fmt.Errorf("%w: byte range overflows", errHLS)
		}
		out.offset = off
		out.hasOffset = true
	}
	return out, nil
}

func resolveHLSURL(base *url.URL, raw string, requireHTTPS bool) (string, error) {
	ref, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", fmt.Errorf("%w: URI doesn't parse", errHLS)
	}
	var resolved *url.URL
	if ref.IsAbs() {
		resolved = ref
	} else if base != nil {
		resolved = base.ResolveReference(ref)
	}
	if !validScheme(resolved, requireHTTPS) {
		return "", fmt.Errorf("%w: URI scheme isn't allowed", errHLS)
	}
	return resolved.String(), nil
}

func hlsAttributes(list string) map[string]string {
	out := map[string]string{}
	for list != "" {
		name, rest, ok := strings.Cut(list, "=")
		if !ok {
			break
		}
		var value string
		if quoted, ok := strings.CutPrefix(rest, `"`); ok {
			value, rest, _ = strings.Cut(quoted, `"`)
			_, rest, _ = strings.Cut(rest, ",")
		} else {
			value, rest, _ = strings.Cut(rest, ",")
		}
		out[strings.TrimSpace(name)] = strings.TrimSpace(value)
		list = rest
	}
	return out
}

func couldBeEXTM3U(b []byte) bool {
	for _, want := range [][]byte{[]byte("#EXTM3U"), []byte("\xef\xbb\xbf#EXTM3U")} {
		m := min(len(b), len(want))
		if bytes.Equal(b[:m], want[:m]) {
			return true
		}
	}
	return false
}
