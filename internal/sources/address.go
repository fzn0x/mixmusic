package sources

import (
	"errors"
	"net/url"
	"strings"
)

// ErrNotAddress is ParseAddress's error for what isn't the address of a
// server.
var ErrNotAddress = errors.New("this isn't the address of a server: write it as https://music.example.com, or http://192.168.1.10:4533 on your own network")

// ParseAddress returns the address of the server addr names, as the user
// wrote it or copied it from their browser: one without a scheme is of
// https, and what follows the server's own address goes: the /rest of
// Subsonic's API and the /web of Jellyfin's pages, with what follows them.
// plain reports whether it is of plain http, unencrypted, which the app
// takes only on the local network.
func ParseAddress(addr string) (server string, plain bool, err error) {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return "", false, ErrNotAddress
	}
	if !strings.Contains(addr, "://") {
		addr = "https://" + addr
	}
	u, err := url.Parse(addr)
	if err != nil || u.Host == "" || u.User != nil || u.Scheme != "https" && u.Scheme != "http" {
		return "", false, ErrNotAddress
	}
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	u.RawQuery, u.Fragment, u.RawFragment, u.RawPath = "", "", "", ""
	p := strings.TrimRight(u.Path, "/") + "/"
	for _, part := range []string{"/rest/", "/web/"} {
		if i := strings.LastIndex(strings.ToLower(p), part); i >= 0 {
			p = p[:i+1]
		}
	}
	u.Path = strings.TrimRight(p, "/")
	return u.String(), u.Scheme == "http", nil
}
