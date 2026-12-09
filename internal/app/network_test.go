package app

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/i18n"

	"github.com/fzn0x/mixmusic/builtin"
	"github.com/fzn0x/mixmusic/internal/netdial"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/stream"
	"github.com/fzn0x/mixmusic/internal/sysproxy"
)

// networkApp is an app whose settings set the network as set does, applied.
// The proxy and the IP version go back to the system's after the test.
func networkApp(t *testing.T, set func(d *settings.Desktop)) *App {
	t.Helper()
	dir := t.TempDir()
	a, err := New(Options{DataDir: filepath.Join(dir, "data"), CacheDir: filepath.Join(dir, "cache"), Builtin: builtin.FS, Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		a.Close()
		sysproxy.Choose(sysproxy.Choice{Mode: sysproxy.System})
		netdial.SetFamily(netdial.Any)
		netdial.SetDoH(nil)
	})
	st := a.settings.Get()
	set(&st.Desktop)
	if err := a.settings.Set(st); err != nil {
		t.Fatal(err)
	}
	a.applyNetwork(st.Clean())
	return a
}

// TestProxyPasswordStaysInTheStore signs in to the proxy of the settings
// with the password kept in the credential store, never settings.json
// (#660).
func TestProxyPasswordStaysInTheStore(t *testing.T) {
	a := networkApp(t, func(d *settings.Desktop) {
		d.Proxy, d.ProxyAddress, d.ProxyUser = settings.ProxyManual, "http://proxy.test:3128", "listener"
		d.IPVersion = settings.IPv4Only
	})
	if a.ProxyPasswordKept() {
		t.Error("a password is kept before one was typed")
	}
	if got := sysproxy.Through("https://music.youtube.com/"); got != "http://proxy.test:3128" {
		t.Errorf("the proxy: %q", got)
	}
	if netdial.CurrentFamily() != netdial.V4 {
		t.Error("the connections don't keep to IPv4")
	}
	if err := a.SetProxyPassword("s3cret"); err != nil {
		t.Fatal(err)
	}
	if !a.ProxyPasswordKept() {
		t.Error("the password isn't kept")
	}
	c := a.proxyChoice(a.settings.Get().Clean().Desktop)
	if pw, _ := c.Proxy.User.Password(); c.Proxy.User.Username() != "listener" || pw != "s3cret" {
		t.Errorf("signs in as %v", c.Proxy.User)
	}
	data, err := os.ReadFile(filepath.Join(a.opts.DataDir, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "s3cret") {
		t.Error("settings.json holds the password")
	}
	if err := a.ClearProxyPassword(); err != nil {
		t.Fatal(err)
	}
	if c := a.proxyChoice(a.settings.Get().Clean().Desktop); a.ProxyPasswordKept() || c.Proxy.User.String() != "listener" {
		t.Errorf("after Remove: kept %v, signs in as %v", a.ProxyPasswordKept(), c.Proxy.User)
	}
}

func TestProxyChoice(t *testing.T) {
	a := networkApp(t, func(d *settings.Desktop) {})
	for _, tc := range []struct {
		d    settings.Desktop
		want sysproxy.Choice
	}{
		{settings.Desktop{}, sysproxy.Choice{Mode: sysproxy.System}},
		{settings.Desktop{Proxy: settings.ProxyNone, ProxyAddress: "http://proxy.test:3128"}, sysproxy.Choice{Mode: sysproxy.None}},
		{settings.Desktop{Proxy: settings.ProxyManual, ProxyAddress: "socks4a://proxy.test:1080", ProxyBypass: "<local>", ProxyDirectStreams: true},
			sysproxy.Choice{Mode: sysproxy.Manual, Proxy: &url.URL{Scheme: "socks4a", Host: "proxy.test:1080"}, Bypass: "<local>", DirectStreams: true}},
		// An empty address connects directly.
		{settings.Desktop{Proxy: settings.ProxyManual}, sysproxy.Choice{Mode: sysproxy.Manual}},
	} {
		got := a.proxyChoice(tc.d)
		if got.Mode != tc.want.Mode || proxyString(got.Proxy) != proxyString(tc.want.Proxy) || got.Bypass != tc.want.Bypass || got.DirectStreams != tc.want.DirectStreams {
			t.Errorf("%+v: %+v, want %+v", tc.d, got, tc.want)
		}
	}
}

// proxyString is u in full, "" for none.
func proxyString(u *url.URL) string {
	if u == nil {
		return ""
	}
	return u.String()
}

func TestWebProxyArgs(t *testing.T) {
	for _, tc := range []struct {
		d    settings.Desktop
		want string
	}{
		{settings.Desktop{}, ""},
		{settings.Desktop{Proxy: settings.ProxyNone}, "--no-proxy-server"},
		{settings.Desktop{Proxy: settings.ProxyManual}, "--no-proxy-server"},
		{settings.Desktop{Proxy: settings.ProxyManual, ProxyAddress: "http://proxy.test:3128", ProxyBypass: "<local>; 10.0.0.0/8,*.lan"},
			"--proxy-server=http://proxy.test:3128 --proxy-bypass-list=<local>;10.0.0.0/8;*.lan"},
		// Chromium speaks SOCKS4 without 4a, and resolves SOCKS5's names
		// at the proxy.
		{settings.Desktop{Proxy: settings.ProxyManual, ProxyAddress: "socks4a://proxy.test:1080"}, "--proxy-server=socks4://proxy.test:1080"},
		{settings.Desktop{Proxy: settings.ProxyManual, ProxyAddress: "socks5h://proxy.test:1080"}, "--proxy-server=socks5://proxy.test:1080"},
	} {
		if got := webProxyArgs(tc.d); got != tc.want {
			t.Errorf("%+v: %q, want %q", tc.d, got, tc.want)
		}
	}
}

// TestProxyWords names the proxy in the errors of requests that failed at
// it, and in a track's that isn't available in its country (#660).
func TestProxyWords(t *testing.T) {
	was := i18n.Locale()
	i18n.SetLocaleFunc(func() string { return "en" })
	t.Cleanup(func() { i18n.SetLocaleFunc(func() string { return was }) })
	networkApp(t, func(d *settings.Desktop) {
		d.Proxy, d.ProxyAddress = settings.ProxyManual, "socks5://proxy.test:1080"
	})
	err := &url.Error{Op: "Get", URL: "https://music.youtube.com/youtubei/v1/search",
		Err: &net.OpError{Op: "proxyconnect", Net: "tcp", Err: errors.New("connection refused")}}
	if got := ErrorText(err); got != "the proxy at proxy.test:1080 did not answer" {
		t.Errorf("no answer: %q", got)
	}
	if !ProxyFailure(err) {
		t.Error("the failure at the proxy doesn't offer its settings")
	}
	// What was being done stays, before the proxy's words.
	if got := ErrorText(fmt.Errorf("fetching the registry: %w", err)); got != "fetching the registry: the proxy at proxy.test:1080 did not answer" {
		t.Errorf("in context: %q", got)
	}
	signIn := &url.Error{Op: "Get", URL: "https://music.youtube.com/", Err: &sysproxy.ConnectError{Proxy: "proxy.test:3128", Status: 407}}
	if got := ErrorText(signIn); got != "the proxy at proxy.test:3128 refused the sign-in" {
		t.Errorf("sign-in: %q", got)
	}
	if got, _ := streamReasonText(stream.ReasonCountry); !strings.Contains(got, "proxy.test:1080") {
		t.Errorf("country: %q", got)
	}
	if ProxyFailure(errors.New("this track is private")) {
		t.Error("another error offers the proxy's settings")
	}
}

// TestDoHChoice has the connections take the resolver the settings choose
// (#661): one of the four, Custom's address, or the system's DNS.
func TestDoHChoice(t *testing.T) {
	for _, tc := range []struct {
		d    settings.Desktop
		name string
		url  string
	}{
		{settings.Desktop{}, "", ""},
		{settings.Desktop{DoH: settings.DoHCloudflare}, "Cloudflare", "https://cloudflare-dns.com/dns-query"},
		{settings.Desktop{DoH: settings.DoHGoogle}, "Google", "https://dns.google/dns-query"},
		{settings.Desktop{DoH: settings.DoHQuad9}, "Quad9", "https://dns.quad9.net/dns-query"},
		{settings.Desktop{DoH: settings.DoHAdGuard}, "AdGuard", "https://unfiltered.adguard-dns.com/dns-query"},
		{settings.Desktop{DoH: settings.DoHCustom, DoHAddress: "https://dns.example.com:8443/q"}, "dns.example.com:8443", "https://dns.example.com:8443/q"},
		{settings.Desktop{DoH: settings.DoHCustom}, "", ""},
	} {
		a := networkApp(t, func(d *settings.Desktop) { *d = tc.d })
		c, on := netdial.CurrentDoH()
		if on != (tc.url != "") || c.Name != tc.name || c.URL != tc.url {
			t.Errorf("%+v: %+v, %v", tc.d, c, on)
		}
		_ = a
	}
}

// TestResolverWords names the DNS-over-HTTPS resolver in the errors of
// requests that failed at it, in the words around them (#661).
func TestResolverWords(t *testing.T) {
	was := i18n.Locale()
	i18n.SetLocaleFunc(func() string { return "en" })
	t.Cleanup(func() { i18n.SetLocaleFunc(func() string { return was }) })
	err := &url.Error{Op: "Get", URL: "https://music.youtube.com/", Err: &netdial.ResolverError{Resolver: "Cloudflare", Host: "music.youtube.com", Err: errors.New("answered HTTP 500")}}
	if got := ErrorText(err); got != "the DNS-over-HTTPS resolver Cloudflare could not look the name up" {
		t.Errorf("%q", got)
	}
	if got := ErrorText(fmt.Errorf("fetching the registry: %w", err)); got != "fetching the registry: the DNS-over-HTTPS resolver Cloudflare could not look the name up" {
		t.Errorf("in context: %q", got)
	}
	if ProxyFailure(err) {
		t.Error("a failure at the resolver offers the proxy's settings")
	}
}
