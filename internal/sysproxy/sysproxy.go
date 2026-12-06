// Package sysproxy picks the proxy of MixMusic's requests: the one the
// environment names, as Go's own clients do, and failing that the one set
// in the system's settings, which browsers, the web views and yt-dlp use
// too. On Windows MixMusic reads Windows' settings itself; on macOS and
// Linux MyGo's netproxy reads them, through CFNetwork and GIO. It sets it
// as the Proxy of http.DefaultTransport as it initializes, so that every
// client using it, or cloning it later, picks it up. A package that clones
// http.DefaultTransport as it initializes imports this one, as
// internal/online does, so that its clone has it too.
package sysproxy

import (
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
)

func init() {
	if t, ok := http.DefaultTransport.(*http.Transport); ok {
		t.Proxy = Proxy
	}
}

// A system picks proxies by the system's settings: a Picker of Windows'
// settings, or a follower of netproxy's answers on macOS and Linux.
type system interface {
	// Pick returns the proxy of u, nil to connect directly.
	Pick(u *url.URL) *url.URL
	// ytdlpFinds returns the proxy yt-dlp finds for u in the settings by
	// itself; known is false where MixMusic can't tell it.
	ytdlpFinds(u *url.URL) (proxy *url.URL, known bool)
}

// following holds the system MixMusic follows.
type following struct{ system }

// current follows the system's settings, once Install ran; nil before.
var current atomic.Pointer[following]

// logf logs, and environment returns the environment's proxy setup, read
// the first time it is asked, as Go's own clients read it; variables for
// tests.
var (
	logf        = log.Printf
	environment = sync.OnceValue(func() environ { return readEnviron(os.Getenv) })
)

// Proxy returns the proxy of r: none for a loopback address; then the
// environment's, when it decides; then the system's settings', once
// Install read them.
func Proxy(r *http.Request) (*url.URL, error) {
	if loopback(r.URL.Hostname()) {
		return nil, nil
	}
	if e := environment(); e.decides {
		return e.proxy(r.URL)
	}
	if f := current.Load(); f != nil {
		return f.Pick(r.URL), nil
	}
	return nil, nil
}

// Install follows the proxy of the system's settings from now on, as it
// changes, logging what MixMusic connects through; when the environment
// decides, it logs that instead.
func Install() {
	if e := environment(); e.decides {
		logf("mixmusic: %s", e)
		return
	}
	install()
}

// YTDLPArgs returns the --proxy yt-dlp needs to reach target through the
// proxy MixMusic would use, when yt-dlp wouldn't find it itself. yt-dlp
// reads the environment, a little differently: it takes HTTP_PROXY for
// https too. Of the system's settings it reads the proxy server of
// Windows' and the manual proxies of macOS's, but not a setup script,
// automatic detection or Windows' bypass list; on Linux it reads none.
func YTDLPArgs(target string) []string {
	u, err := url.Parse(target)
	if err != nil {
		return nil
	}
	var got, own *url.URL
	known := true
	if e := environment(); e.decides {
		if got, err = e.proxy(u); err != nil {
			return nil
		}
		own, _ = e.ytdlp(u)
	} else {
		f := current.Load()
		if f == nil {
			return nil
		}
		got = f.Pick(u)
		own, known = f.ytdlpFinds(u)
	}
	if known && address(got) == address(own) {
		return nil
	}
	// An empty --proxy connects directly.
	return []string{"--proxy", address(got)}
}

// address is u in full, or "" for none.
func address(u *url.URL) string {
	if u == nil {
		return ""
	}
	return u.String()
}

// loopback reports whether host is this computer, which no proxy can reach
// for MixMusic: the player's own stream proxy, say.
func loopback(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
