package sysproxy

import (
	"net/http"
	"net/url"
	"sync"
)

// followed is how many addresses a follower remembers the answers of,
// before it forgets them all.
const followed = 256

// follower picks proxies by the system's settings as MyGo's netproxy reads
// them on macOS and Linux: CFNetwork's reading on macOS, of the proxies of
// System Settings › Network, their exceptions and setup scripts (PAC
// files); GIO's on Linux, of GNOME's settings, or KDE's and setup scripts
// through libproxy. netproxy keeps each answer for 5 seconds, so a change
// of the settings applies to the requests that follow. Where the system
// can't answer, as with a setup script that fails or no GIO, it connects
// directly.
type follower struct {
	// ask is netproxy.Proxy, which reads no more of a request than its
	// URL.
	ask func(*http.Request) (*url.URL, error)
	// ytdlpReads is whether yt-dlp reads the settings itself, as on macOS,
	// where it reads the manual proxies but not a setup script. What it
	// finds then can't be told: MixMusic sees only the settings' answer.
	ytdlpReads bool

	mu      sync.Mutex
	answers map[string]string // each address's last answer, as logged
	logged  map[string]bool   // the answers logged
	changed [2]string         // the change logged last: from, to
}

func newFollower(ask func(*http.Request) (*url.URL, error), ytdlpReads bool) *follower {
	return &follower{ask: ask, ytdlpReads: ytdlpReads, answers: map[string]string{}, logged: map[string]bool{}}
}

// Pick returns the proxy the settings give u; nil, to connect directly,
// when they give none or can't be read.
func (f *follower) Pick(u *url.URL) *url.URL {
	p, err := f.ask(&http.Request{URL: u})
	if err != nil {
		p = nil
	}
	f.note(u, p)
	return p
}

// ytdlpFinds returns what yt-dlp finds by itself: on Linux, where it reads
// only the environment, which names no proxy here, a direct connection.
func (f *follower) ytdlpFinds(*url.URL) (*url.URL, bool) {
	return nil, !f.ytdlpReads
}

// note logs the proxy the settings give u when no address had it yet, or
// when it isn't the one they gave u before: the settings changed. Every
// address then changes; the change is logged once.
func (f *follower) note(u *url.URL, p *url.URL) {
	answer := "directly"
	if p != nil {
		answer = "through " + redacted(p)
	}
	key := u.Scheme + "://" + u.Host
	f.mu.Lock()
	defer f.mu.Unlock()
	before, seen := f.answers[key]
	if !seen && len(f.answers) >= followed {
		f.answers = map[string]string{}
	}
	f.answers[key] = answer
	switch {
	case seen && before != answer:
		if f.changed == [2]string{before, answer} {
			return
		}
		f.changed = [2]string{before, answer}
		f.logged[answer] = true
		logf("mixmusic: the proxy settings changed: connecting %s, first to %s", answer, u.Host)
	case !seen && !f.logged[answer]:
		f.logged[answer] = true
		logf("mixmusic: the proxy settings: connecting %s, first to %s", answer, u.Host)
	}
}
