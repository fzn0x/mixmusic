package app

// Settings › Desktop › Network (#660): the proxy MixMusic connects through,
// chosen there, with the password of its sign-in, which the credential
// store keeps, never settings.json, which plugins read; the version of
// IP; Test connection; and, on Windows, the web pages' proxy, which
// WebView2 takes from its arguments at start, with MyGo's auth handler
// answering the proxy's sign-in. macOS's and Linux's web views follow the
// system's proxy until MyGo can set theirs.

import (
	"context"
	"errors"
	"log"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/netdial"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/stream"
	"github.com/fzn0x/mixmusic/internal/sysproxy"
	"github.com/fzn0x/mixmusic/locales"
)

// proxySecret is the key of the proxy's password in the credential store.
const proxySecret = "proxy password"

// proxyTestURL is what Test connection asks: YouTube Music's address that
// answers 204 with no body, which the online check asks too, and which
// YouTube doesn't document.
const proxyTestURL = "https://music.youtube.com/generate_204"

// ProxyTestSeconds bounds Test connection: the seconds to connect, through
// the proxy, and as many to answer.
const ProxyTestSeconds = 10

// networkState is the network's: the proxy's password, read once, and
// Test connection.
type networkState struct {
	once     sync.Once
	password *secretStore

	mu sync.Mutex
	// read is set once the password was read: kept is whether there is
	// one, and value what it is.
	read  bool
	kept  bool
	value string
	// testing is set while Test connection runs; tested is what it found
	// last, and testedOK whether there is one.
	testing  bool
	tested   sysproxy.Check
	testedOK bool
	// webArgs is the web pages' proxy, as WebView2 took it at start.
	webArgs  string
	webTaken bool
}

// passwords returns the store of the proxy's password, made on first use.
func (a *App) passwords() *secretStore {
	st := &a.network
	st.once.Do(func() {
		st.password = newSecretStore(a.opts.DataDir, proxySecret, "proxy-password.json", "proxy-password.dpapi")
		if testing.Testing() {
			// Tests keep passwords apart from the user's credential store.
			st.password.keep, st.password.seal = &memorySecrets{}, nil
		}
	})
	return st.password
}

// proxyPassword returns the proxy's password, read from the credential
// store once: "" for none.
func (a *App) proxyPassword() (string, bool) {
	st := &a.network
	store := a.passwords()
	st.mu.Lock()
	defer st.mu.Unlock()
	if !st.read {
		data, err := store.Load()
		if err != nil && !errors.Is(err, mygo.ErrSecretNotFound) {
			log.Printf("mixmusic: reading the proxy's password: %v", err)
		}
		st.read, st.kept, st.value = true, err == nil, string(data)
	}
	return st.value, st.kept
}

// ProxyPasswordKept tells whether the credential store keeps a password
// for the proxy's sign-in.
func (a *App) ProxyPasswordKept() bool {
	_, kept := a.proxyPassword()
	return kept
}

// SetProxyPassword keeps password as the proxy's, in the credential store,
// and signs in with it from the next request on.
func (a *App) SetProxyPassword(password string) error {
	if err := a.passwords().Save([]byte(password)); err != nil {
		return err
	}
	st := &a.network
	st.mu.Lock()
	st.read, st.kept, st.value = true, true, password
	st.mu.Unlock()
	a.applyNetwork(a.settings.Get().Clean())
	notify()
	return nil
}

// ClearProxyPassword forgets the proxy's password.
func (a *App) ClearProxyPassword() error {
	err := a.passwords().Clear()
	st := &a.network
	st.mu.Lock()
	st.read, st.kept, st.value = true, false, ""
	st.mu.Unlock()
	a.applyNetwork(a.settings.Get().Clean())
	notify()
	return err
}

// applyNetwork has the requests that follow, and yt-dlp's runs, take the
// proxy and the version of IP the settings s choose.
func (a *App) applyNetwork(s settings.Settings) {
	netdial.SetFamily(ipFamily(s.IPVersion))
	a.applyDoH(s.Desktop)
	sysproxy.Choose(a.proxyChoice(s.Desktop))
}

// ipFamily is the version of IP of the setting v.
func ipFamily(v string) netdial.Family {
	switch v {
	case settings.IPv4Only:
		return netdial.V4
	case settings.IPv6Only:
		return netdial.V6
	}
	return netdial.Any
}

// proxyChoice is the proxy the settings d choose, with the sign-in of its
// user name and the password kept.
func (a *App) proxyChoice(d settings.Desktop) sysproxy.Choice {
	switch d.Proxy {
	case settings.ProxyNone:
		return sysproxy.Choice{Mode: sysproxy.None}
	case settings.ProxyManual:
		u, _ := settings.ParseProxyAddress(d.ProxyAddress)
		if u != nil && d.ProxyUser != "" {
			if password, kept := a.proxyPassword(); kept {
				u.User = url.UserPassword(d.ProxyUser, password)
			} else {
				u.User = url.User(d.ProxyUser)
			}
		}
		return sysproxy.Choice{Mode: sysproxy.Manual, Proxy: u, Bypass: d.ProxyBypass, DirectStreams: d.ProxyDirectStreams}
	}
	return sysproxy.Choice{Mode: sysproxy.System}
}

// TestProxy has Test connection ask YouTube Music the way MixMusic's
// requests go, beside the caller, unless it runs already: ProxyTest tells
// what it found.
func (a *App) TestProxy() {
	st := &a.network
	st.mu.Lock()
	if st.testing {
		st.mu.Unlock()
		return
	}
	st.testing = true
	st.mu.Unlock()
	notify()
	go func() {
		limit := ProxyTestSeconds * time.Second
		ck := sysproxy.Test(context.Background(), proxyTestURL, limit, limit)
		st.mu.Lock()
		st.testing, st.tested, st.testedOK = false, ck, true
		st.mu.Unlock()
		notify()
	}()
}

// ProxyTest is what Test connection found last, with ok, and whether it
// runs.
func (a *App) ProxyTest() (ck sysproxy.Check, ok, running bool) {
	st := &a.network
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.tested, st.testedOK, st.testing
}

// ProxyFailure tells whether err failed at the proxy MixMusic connects
// through, or is a track not available in the country of the proxy's
// address, which the windows name the proxy for (#660), and offer the
// settings of.
func ProxyFailure(err error) bool {
	if _, ok := sysproxy.Failed(err); ok {
		return true
	}
	return stream.Reason(err) == stream.ReasonCountry && youtubeProxy() != ""
}

// proxyText is err as the windows show it when it failed at the proxy
// MixMusic connects through, naming the proxy (#660).
func proxyText(err error) (string, bool) {
	f, ok := sysproxy.Failed(err)
	switch {
	case !ok:
		return "", false
	case f.SignIn:
		return locales.ErrorProxySignIn(f.Proxy), true
	case f.Status != 0:
		return locales.ErrorProxyStatus(f.Proxy, strconv.Itoa(f.Status)), true
	}
	return locales.ErrorProxyNoAnswer(f.Proxy), true
}

// proxyPart is the words of the request of err that failed at the proxy,
// "" when err has no request's: the shallowest *url.Error of its chain,
// whose words the proxy's take the place of, after what was being done.
func proxyPart(err error) string {
	for e := range errorChain(err) {
		if ue, ok := e.(*url.Error); ok {
			if _, failed := sysproxy.Failed(ue); failed {
				return ue.Error()
			}
		}
	}
	return ""
}

// youtubeProxy is the host and port of the proxy MixMusic reaches YouTube
// through, whose address decides the country YouTube sees; "" directly.
func youtubeProxy() string {
	_, host, _ := strings.Cut(sysproxy.Through("https://www.youtube.com/"), "://")
	return host
}

// WebProxyArgs returns the arguments that have WebView2's pages, as
// Google's sign-in, take the proxy the settings choose, on Windows, where
// MyGo's windows take them at start (#660): Chromium's proxy server and
// bypass list for Manual, none for No proxy, and "" for System, whose
// proxy WebView2 follows itself. Chromium speaks SOCKS4 without its 4a
// extension, and resolves the names itself then, and SOCKS5 without a
// sign-in. It notes them as taken: WebProxyChanged tells a change after.
func (a *App) WebProxyArgs() string {
	args := webProxyArgs(a.settings.Get().Clean().Desktop)
	st := &a.network
	st.mu.Lock()
	st.webArgs, st.webTaken = args, true
	st.mu.Unlock()
	return args
}

// WebProxyChanged tells whether the web pages' proxy changed since
// WebView2 took it, which it takes again at the next start: on Windows
// alone, where it takes the settings'.
func (a *App) WebProxyChanged() bool {
	if runtime.GOOS != "windows" {
		return false
	}
	st := &a.network
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.webTaken && st.webArgs != webProxyArgs(a.settings.Get().Clean().Desktop)
}

// webProxyArgs are WebView2's arguments of the proxy the settings d
// choose.
func webProxyArgs(d settings.Desktop) string {
	switch d.Proxy {
	case settings.ProxyNone:
		return "--no-proxy-server"
	case settings.ProxyManual:
	default:
		return ""
	}
	u, _ := settings.ParseProxyAddress(d.ProxyAddress)
	if u == nil {
		return "--no-proxy-server"
	}
	switch u.Scheme {
	case "socks4a":
		u.Scheme = "socks4"
	case "socks5h":
		u.Scheme = "socks5"
	}
	args := "--proxy-server=" + u.String()
	if rules := strings.FieldsFunc(d.ProxyBypass, func(r rune) bool { return r == ';' || r == ',' || r == ' ' || r == '\t' }); len(rules) > 0 {
		args += " --proxy-bypass-list=" + strings.Join(rules, ";")
	}
	return args
}

// answerProxySignIn has the web pages of win sign in to the proxy of
// MixMusic's settings, on Windows, where they take it (WebProxyArgs):
// WebView2 names the proxy's host for its challenge. Any other challenge
// is turned down, as no page MixMusic opens asks one.
func (a *App) answerProxySignIn(win *mygo.Window) {
	if runtime.GOOS != "windows" {
		return
	}
	d := a.settings.Get().Clean().Desktop
	u, _ := settings.ParseProxyAddress(d.ProxyAddress)
	if d.Proxy != settings.ProxyManual || u == nil || d.ProxyUser == "" || !strings.HasPrefix(u.Scheme, "http") {
		return
	}
	win.Page().SetAuthHandler(func(req mygo.AuthRequest) mygo.AuthResponse {
		if !strings.EqualFold(strings.Trim(req.Host, "[]"), u.Hostname()) {
			return mygo.AuthResponse{}
		}
		password, _ := a.proxyPassword()
		return mygo.AuthResponse{Username: d.ProxyUser, Password: password}
	})
}

// applyDoH has the names of the connections that follow resolve with the
// DNS-over-HTTPS resolver the settings d choose (#661), or the system's
// DNS, and logs a change of resolver.
func (a *App) applyDoH(d settings.Desktop) {
	was, wasOn := netdial.CurrentDoH()
	c := dohChoice(d)
	netdial.SetDoH(c)
	switch {
	case c != nil && (!wasOn || was.URL != c.URL):
		log.Printf("mixmusic: looking names up over DNS-over-HTTPS with %s", c.Name)
	case c == nil && wasOn:
		log.Printf("mixmusic: looking names up through the system's DNS")
	}
}

// dohChoice is the resolver the settings d choose: a preset, or Custom's
// address, which is looked up through the system's DNS unless it is an IP
// address; nil for none, and for Custom with no address yet.
func dohChoice(d settings.Desktop) *netdial.DoH {
	if d.DoH == settings.DoHCustom {
		u, _ := settings.ParseDoHAddress(d.DoHAddress)
		if u == nil {
			return nil
		}
		return &netdial.DoH{Name: u.Host, URL: u.String()}
	}
	if p, ok := netdial.Preset(d.DoH); ok {
		return &p
	}
	return nil
}

// resolverText is err as the windows show it when the DNS-over-HTTPS
// resolver chosen failed, naming it (#661).
func resolverText(err error) (string, bool) {
	f, ok := netdial.Failed(err)
	if !ok {
		return "", false
	}
	return locales.ErrorDoHFailed(f.Resolver), true
}

// resolverPart is the words of the request of err that failed at the
// resolver, "" when err has no request's: as proxyPart.
func resolverPart(err error) string {
	for e := range errorChain(err) {
		if ue, ok := e.(*url.Error); ok {
			if _, failed := netdial.Failed(ue); failed {
				return ue.Error()
			}
		}
	}
	return ""
}

// networkText is err as the windows show it when it failed at the proxy
// MixMusic connects through or at the DNS-over-HTTPS resolver chosen,
// naming it, and the words of its request, which it takes the place of.
func networkText(err error) (said, part string, ok bool) {
	if said, ok = proxyText(err); ok {
		return said, proxyPart(err), true
	}
	if said, ok = resolverText(err); ok {
		return said, resolverPart(err), true
	}
	return "", "", false
}
