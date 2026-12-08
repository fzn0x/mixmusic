package sysproxy

import (
	"net/url"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/fzn0x/mixmusic/internal/netdial"
)

// Mode is how MixMusic's settings pick the proxy (#660).
type Mode int

const (
	// System takes the environment's proxy, or else the system's
	// settings', as before there were settings of MixMusic's own.
	System Mode = iota
	// None connects directly.
	None
	// Manual connects through the proxy of the settings.
	Manual
)

// Choice is the proxy chosen in MixMusic's settings, in Settings ›
// Desktop › Network (#660). None and Manual come before the environment
// and the system's settings, so that a choice made in the app isn't
// overridden unseen; System keeps their order.
type Choice struct {
	Mode Mode
	// Proxy is Manual's proxy, of a scheme of settings.ProxySchemes; nil
	// connects directly. Its User has the sign-in, which nothing logs.
	Proxy *url.URL
	// Bypass is the addresses that connect directly under Manual, in the
	// form of Windows' bypass list.
	Bypass string
	// DirectStreams has YouTube's streams connect directly under Manual:
	// the player API's answers and the audio, and yt-dlp, together, as a
	// stream found from one address may be refused from another.
	DirectStreams bool
}

// manual is the choice, ready to pick by.
type manual struct {
	Choice
	bypass bypass
	// via is the proxy Go's transport is given: Proxy, but a SOCKS4 or
	// SOCKS4a proxy's address as a SOCKS5 proxy's, whose tunnels netdial
	// opens.
	via *url.URL
}

// chosen is the choice, once the settings made one; nil, or System, follows
// the environment and the system's settings.
var chosen atomic.Pointer[manual]

// systemsLine is the log's line of System, which is the choice until the
// settings make another: Install logs what it follows.
const systemsLine = "the system's, as the environment or the system's settings name it"

// choosing keeps Choose's changes, and their log, in turn; logged is the
// line it logged last.
var (
	choosing sync.Mutex
	logged   = systemsLine
)

// Choose has the requests that follow, and yt-dlp's runs, take c's proxy,
// and logs it when it changed, without its sign-in. Connections open stay
// as they are.
func Choose(c Choice) {
	m := &manual{Choice: c, bypass: parseBypass(c.Bypass)}
	if c.Mode != Manual {
		m.Proxy, m.Bypass, m.DirectStreams, m.bypass = nil, "", false, bypass{}
	}
	var tunnel *netdial.SOCKS4
	if p := m.Proxy; p != nil {
		m.via = p
		if p.Scheme == "socks4" || p.Scheme == "socks4a" {
			m.via = &url.URL{Scheme: "socks5", Host: p.Host}
			tunnel = &netdial.SOCKS4{Addr: p.Host, Names: p.Scheme == "socks4a", User: p.User.Username()}
		}
	}
	choosing.Lock()
	defer choosing.Unlock()
	if c.Mode == System {
		chosen.Store(nil)
	} else {
		chosen.Store(m)
	}
	netdial.SetSOCKS4(tunnel)
	if line := m.String(); line != logged {
		logged = line
		logf("mixmusic: the proxy of MixMusic's settings: %s", line)
	}
}

// pick returns the proxy of u under the choice, as Go's transport is to
// reach it; nil to connect directly.
func (m *manual) pick(u *url.URL) *url.URL {
	if m.Mode != Manual || m.via == nil || m.bypass.matches(u) || m.DirectStreams && streamRequest(u) {
		return nil
	}
	return m.via
}

// named returns the proxy of u under the choice as the settings name it,
// SOCKS4 as SOCKS4; nil to connect directly.
func (m *manual) named(u *url.URL) *url.URL {
	if m.pick(u) == nil {
		return nil
	}
	return m.Proxy
}

// ytdlpProxy returns the proxy yt-dlp reaches u through under the choice,
// sign-in and all; nil to connect directly, as when the streams do.
func (m *manual) ytdlpProxy(u *url.URL) *url.URL {
	if m.Mode != Manual || m.Proxy == nil || m.DirectStreams || m.bypass.matches(u) {
		return nil
	}
	return m.Proxy
}

// String says what the choice connects through, for the log: without the
// sign-in, but whether there is one.
func (m *manual) String() string {
	switch {
	case m.Mode == System:
		return systemsLine
	case m.Mode == None || m.Proxy == nil:
		return "connecting directly"
	}
	parts := []string{"connecting through " + redacted(m.Proxy)}
	if m.Proxy.User != nil {
		parts = append(parts, "with a sign-in")
	}
	if b := m.bypass.String(); m.Bypass != "" {
		parts = append(parts, "except "+b)
	}
	if m.DirectStreams {
		parts = append(parts, "YouTube's streams directly")
	}
	return strings.Join(parts, ", ")
}

// streamRequest reports whether u is a request of a YouTube stream's,
// which DirectStreams sends directly: its audio, from googlevideo.com,
// and the answers of YouTube's player API, whose addresses are tied to
// the network that asked.
func streamRequest(u *url.URL) bool {
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "googlevideo.com" || strings.HasSuffix(host, ".googlevideo.com") {
		return true
	}
	youtube := host == "youtube.com" || strings.HasSuffix(host, ".youtube.com") || host == "youtubei.googleapis.com"
	return youtube && strings.HasPrefix(u.Path, "/youtubei/v1/player")
}
