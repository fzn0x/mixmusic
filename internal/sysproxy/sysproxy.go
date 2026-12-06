// Package sysproxy picks the proxy of MixMusic's requests: the one the
// environment names, as Go's own clients do, and on Windows, failing that,
// the one set in Windows' settings, which browsers, WebView2 and yt-dlp use
// too. It sets it as the Proxy of http.DefaultTransport as it initializes,
// so that every client using it, or cloning it later, picks it up. A
// package that clones http.DefaultTransport as it initializes imports this
// one, as internal/online does, so that its clone has it too.
//
// macOS and Linux keep the environment's proxy alone, as before.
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

// current picks the proxies of Windows' settings, once Install read them;
// nil before and elsewhere.
var current atomic.Pointer[Picker]

// logf logs, and environment returns the environment's proxy setup, read
// the first time it is asked, as Go's own clients read it; variables for
// tests.
var (
	logf        = log.Printf
	environment = sync.OnceValue(func() environ { return readEnviron(os.Getenv) })
)

// Proxy returns the proxy of r: none for a loopback address; then the
// environment's, when it decides; then Windows' setting, once Install read
// it.
func Proxy(r *http.Request) (*url.URL, error) {
	if loopback(r.URL.Hostname()) {
		return nil, nil
	}
	if e := environment(); e.decides {
		return e.proxy(r.URL)
	}
	if p := current.Load(); p != nil {
		return p.Proxy(r)
	}
	return nil, nil
}

// Install reads the proxy of Windows' settings and follows it as it
// changes, logging what MixMusic connects through; when the environment
// decides, it logs that instead. Elsewhere it does nothing more.
func Install() {
	if e := environment(); e.decides {
		logf("mixmusic: %s", e)
		return
	}
	install()
}

// YTDLPArgs returns the --proxy yt-dlp needs to reach target through the
// proxy MixMusic would use, when yt-dlp wouldn't find it itself: it reads
// the environment and the proxy server of Windows' settings, but not a
// setup script, automatic detection or the bypass list.
func YTDLPArgs(target string) []string {
	p := current.Load()
	if p == nil || environment().decides {
		return nil
	}
	u, err := url.Parse(target)
	if err != nil {
		return nil
	}
	got := p.Pick(u)
	if address(got) == address(p.servers.forScheme(u.Scheme)) {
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
