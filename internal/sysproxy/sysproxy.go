// Package sysproxy picks the proxy of MixMusic's requests: the one chosen
// in MixMusic's settings, when they choose one or none (choice.go); else
// the one the environment names, as Go's own clients do, and failing that
// the one set in the system's settings, which browsers, the web views and
// yt-dlp use too. On Windows MixMusic reads Windows' settings itself; on
// macOS and Linux MyGo's netproxy reads them, through CFNetwork and GIO.
// It sets it as the Proxy of http.DefaultTransport as it initializes, with
// internal/netdial's dialer, so that every client using it, or cloning it
// later, picks them up. A package that clones http.DefaultTransport as it
// initializes imports this one, as internal/online does, so that its
// clone has them too.
package sysproxy

import (
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/fzn0x/mixmusic/internal/netdial"
)

func init() {
	if t, ok := http.DefaultTransport.(*http.Transport); ok {
		t.Proxy = Proxy
		t.DialContext = netdial.Default.DialContext
		t.OnProxyConnectResponse = connectResponse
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
// one of MixMusic's settings, when they choose one or none; then the
// environment's, when it decides; then the system's settings', once
// Install read them.
func Proxy(r *http.Request) (*url.URL, error) {
	u, err := pickProxy(r)
	if u != nil {
		// The proxy's own name is the system's to look up, even with a
		// DNS-over-HTTPS resolver set (#661).
		netdial.NoteProxy(u.Hostname())
	}
	return u, err
}

// pickProxy is Proxy before the proxy it picks is noted.
func pickProxy(r *http.Request) (*url.URL, error) {
	if loopback(r.URL.Hostname()) {
		return nil, nil
	}
	if m := chosen.Load(); m != nil {
		return m.pick(r.URL), nil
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
// The proxy of MixMusic's settings it always gets, or an empty --proxy
// to connect directly; but one with a sign-in, which it gets in its
// environment instead (YTDLPEnv).
func YTDLPArgs(target string) []string {
	u, err := url.Parse(target)
	if err != nil {
		return nil
	}
	if m := chosen.Load(); m != nil {
		switch p := m.ytdlpProxy(u); {
		case p == nil:
			return []string{"--proxy", ""}
		case p.User != nil:
			return nil
		default:
			return []string{"--proxy", p.String()}
		}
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

// ytdlpVariables are the variables of the environment yt-dlp takes its
// proxy from, as Python's urllib reads them, in lower case.
var ytdlpVariables = []string{"http_proxy", "https_proxy", "all_proxy", "no_proxy"}

// YTDLPEnv returns the environment yt-dlp runs with to reach target
// through the proxy of MixMusic's settings, when it has a sign-in, which
// stays off yt-dlp's command line, where the computer's other programs
// read it: environ, the environment of MixMusic, without its proxy
// variables, in any case, and with the proxy, sign-in and all, in
// http_proxy, https_proxy and all_proxy, which yt-dlp reads, as Python
// does, when it isn't given --proxy. It returns nil to keep MixMusic's.
func YTDLPEnv(target string, environ []string) []string {
	u, err := url.Parse(target)
	m := chosen.Load()
	if err != nil || m == nil {
		return nil
	}
	p := m.ytdlpProxy(u)
	if p == nil || p.User == nil {
		return nil
	}
	env := make([]string, 0, len(environ)+3)
	for _, kv := range environ {
		name, _, _ := strings.Cut(kv, "=")
		if !slices.Contains(ytdlpVariables, strings.ToLower(name)) {
			env = append(env, kv)
		}
	}
	for _, name := range ytdlpVariables[:3] {
		env = append(env, name+"="+p.String())
	}
	return env
}

// Through names the proxy a request to target goes through, as the log,
// Track info and the errors name it: its scheme, host and port, without
// its sign-in; "" when it connects directly.
func Through(target string) string {
	u, err := url.Parse(target)
	if err != nil || loopback(u.Hostname()) {
		return ""
	}
	if m := chosen.Load(); m != nil {
		if p := m.named(u); p != nil {
			return redacted(p)
		}
		return ""
	}
	p, err := Proxy(&http.Request{URL: u})
	if err != nil || p == nil {
		return ""
	}
	return redacted(p)
}

// Systems reports whether MixMusic follows the system's proxy settings,
// rather than its own or the environment's: the system's settings change
// what it connects through then.
func Systems() bool {
	return chosen.Load() == nil && !environment().decides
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
