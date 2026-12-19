package radio

import (
	"bufio"
	"bytes"
	"net/url"
	"strings"
)

// maxPlaylist bounds a playlist file MixMusic reads to find a stream: they
// hold a few lines.
const maxPlaylist = 64 << 10

// IsPlaylistType reports whether a Content-Type names a playlist that
// lists streams: .pls, or the M3U kinds. HLS playlists share the M3U types
// (see ParsePlaylist).
func IsPlaylistType(contentType string) bool {
	switch mediaType(contentType) {
	case "audio/x-scpls", "audio/scpls", "application/pls+xml", "audio/x-mpegurl", "audio/mpegurl",
		"application/x-mpegurl", "application/mpegurl", "application/vnd.apple.mpegurl", "audio/vnd.apple.mpegurl":
		return true
	}
	return false
}

// mediaType is a Content-Type without its parameters, in lower case.
func mediaType(contentType string) string {
	t, _, _ := strings.Cut(contentType, ";")
	return strings.ToLower(strings.TrimSpace(t))
}

// LooksLikePlaylist reports whether the path of an address, or its
// Content-Type, tells a playlist file rather than a stream.
func LooksLikePlaylist(address, contentType string) bool {
	if IsPlaylistType(contentType) {
		return true
	}
	u, err := url.Parse(address)
	if err != nil {
		return false
	}
	p := strings.ToLower(u.Path)
	return strings.HasSuffix(p, ".pls") || strings.HasSuffix(p, ".m3u") || strings.HasSuffix(p, ".m3u8")
}

// ParsePlaylist reads the streams a .pls or M3U playlist lists, in its
// order, as http or https addresses; a relative one is read against base.
// hls is true for a playlist of HLS (RFC 8216), which lists segments of one
// stream, not stations: MixMusic doesn't play it as radio.
func ParsePlaylist(body []byte, base *url.URL) (streams []string, hls bool) {
	if len(body) > maxPlaylist {
		body = body[:maxPlaylist]
	}
	body = bytes.TrimPrefix(body, []byte("\xef\xbb\xbf"))
	pls := false
	sc := bufio.NewScanner(bytes.NewReader(body))
	sc.Buffer(make([]byte, 0, 4096), maxPlaylist)
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" {
			return
		}
		u, err := url.Parse(s)
		if err != nil {
			return
		}
		if base != nil {
			u = base.ResolveReference(u)
		}
		if u.Scheme == "http" || u.Scheme == "https" {
			streams = append(streams, u.String())
		}
	}
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case line == "":
		case strings.EqualFold(line, "[playlist]"):
			pls = true
		case strings.HasPrefix(line, "#EXT-X-"):
			return nil, true
		case strings.HasPrefix(line, "#"):
		case pls:
			// File1=http://…, which numbers its entries.
			key, value, ok := strings.Cut(line, "=")
			if ok && len(key) > 4 && strings.EqualFold(key[:4], "file") {
				add(value)
			}
		default:
			add(line)
		}
	}
	return streams, false
}
