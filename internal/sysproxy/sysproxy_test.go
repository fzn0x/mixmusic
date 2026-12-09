package sysproxy

import (
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/netdial"
)

// withEnv makes the environment hold vars, for the test.
func withEnv(t *testing.T, vars map[string]string) {
	old := environment
	e := readEnviron(func(name string) string { return vars[name] })
	environment = func() environ { return e }
	t.Cleanup(func() { environment = old })
}

// withSystem makes s the system's settings MixMusic follows, for the test;
// nil, none.
func withSystem(t *testing.T, s system) {
	var f *following
	if s != nil {
		f = &following{s}
	}
	old := current.Swap(f)
	t.Cleanup(func() { current.Store(old) })
}

func proxyOf(t *testing.T, raw string) string {
	t.Helper()
	u, err := Proxy(&http.Request{URL: mustURL(t, raw)})
	if err != nil {
		t.Fatal(err)
	}
	return address(u)
}

// TestDefaultTransportPicks checks that http.DefaultTransport, and so every
// client cloning it, picks its proxies here, on every system.
func TestDefaultTransportPicks(t *testing.T) {
	got := http.DefaultTransport.(*http.Transport).Proxy
	if reflect.ValueOf(got).Pointer() != reflect.ValueOf(Proxy).Pointer() {
		t.Error("http.DefaultTransport doesn't use Proxy")
	}
}

func TestProxyPrefersTheEnvironment(t *testing.T) {
	withSystem(t, NewPicker(Settings{Server: "system.test:3128"}))

	withEnv(t, nil)
	if got := proxyOf(t, "https://music.youtube.com/"); got != "http://system.test:3128" {
		t.Errorf("no environment: %q, want the system's proxy", got)
	}
	if got := proxyOf(t, "http://127.0.0.1:41234/yt/x"); got != "" {
		t.Errorf("loopback: %q", got)
	}

	// Each variable, in capitals or in lower case, hands the choice to
	// the environment.
	for _, tc := range []struct {
		vars        map[string]string
		https, http string // the environment's choice for each
	}{
		{map[string]string{"HTTPS_PROXY": "env.test:8080"}, "http://env.test:8080", ""},
		{map[string]string{"https_proxy": "http://env.test:8080"}, "http://env.test:8080", ""},
		// HTTP_PROXY leaves https direct, as in Go.
		{map[string]string{"HTTP_PROXY": "http://env.test:8080"}, "", "http://env.test:8080"},
		{map[string]string{"http_proxy": "http://env.test:8080"}, "", "http://env.test:8080"},
		// ALL_PROXY serves what has no proxy of its own, as in curl and
		// yt-dlp.
		{map[string]string{"ALL_PROXY": "socks5://env.test:1080"}, "socks5://env.test:1080", "socks5://env.test:1080"},
		{map[string]string{"all_proxy": "socks5://env.test:1080", "HTTP_PROXY": "http://env.test:8080"}, "socks5://env.test:1080", "http://env.test:8080"},
		// NO_PROXY alone names no proxy: everything connects directly.
		{map[string]string{"NO_PROXY": "intranet.test"}, "", ""},
		{map[string]string{"no_proxy": "intranet.test"}, "", ""},
	} {
		withEnv(t, tc.vars)
		if got := proxyOf(t, "https://music.youtube.com/"); got != tc.https {
			t.Errorf("%v, https: %q, want %q", tc.vars, got, tc.https)
		}
		if got := proxyOf(t, "http://example.test/"); got != tc.http {
			t.Errorf("%v, http: %q, want %q", tc.vars, got, tc.http)
		}
	}

	// Loopback connects directly whatever the environment says.
	withEnv(t, map[string]string{"HTTPS_PROXY": "http://env.test:8080", "HTTP_PROXY": "http://env.test:8080"})
	for _, raw := range []string{"http://127.0.0.1:41234/", "https://localhost/", "http://app.localhost/", "http://[::1]:80/"} {
		if got := proxyOf(t, raw); got != "" {
			t.Errorf("%s: %q", raw, got)
		}
	}

	// Before Install, the environment's alone.
	withEnv(t, nil)
	withSystem(t, nil)
	if got := proxyOf(t, "https://music.youtube.com/"); got != "" {
		t.Errorf("no settings read: %q", got)
	}
}

// TestTheEnvironmentLeavesTheSystemUnasked checks that the system isn't
// asked at all while the environment decides.
func TestTheEnvironmentLeavesTheSystemUnasked(t *testing.T) {
	sys := &fakeSystem{answer: "http://system.test:3128"}
	withSystem(t, newFollower(sys.Proxy, true))
	for _, name := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "ALL_PROXY", "all_proxy", "NO_PROXY", "no_proxy"} {
		withEnv(t, map[string]string{name: "env.test:8080"})
		proxyOf(t, "https://music.youtube.com/")
		YTDLPArgs("https://music.youtube.com/")
	}
	if sys.asked != 0 {
		t.Errorf("asked the system %d times", sys.asked)
	}
}

func TestNoProxy(t *testing.T) {
	withSystem(t, nil)
	withEnv(t, map[string]string{
		"HTTPS_PROXY": "http://env.test:8080",
		"HTTP_PROXY":  "http://env.test:8080",
		"NO_PROXY":    "corp.test, .dotted.test,10.0.0.0/8,ported.test:8443,192.168.1.5",
	})
	for _, tc := range []struct {
		url    string
		direct bool
	}{
		{"https://music.youtube.com/", false},
		// A name matches itself and the names under it.
		{"https://corp.test/", true},
		{"https://wiki.corp.test/", true},
		{"https://notcorp.test/", false},
		// A leading dot, only those under it.
		{"https://a.dotted.test/", true},
		{"https://dotted.test/", false},
		{"http://10.1.2.3/", true},
		{"http://11.1.2.3/", false},
		{"http://192.168.1.5:8080/", true},
		{"http://192.168.1.6/", false},
		// A port, that port alone.
		{"https://ported.test:8443/", true},
		{"https://ported.test/", false},
	} {
		want := "http://env.test:8080"
		if tc.direct {
			want = ""
		}
		if got := proxyOf(t, tc.url); got != want {
			t.Errorf("%s: %q, want %q", tc.url, got, want)
		}
	}
	withEnv(t, map[string]string{"ALL_PROXY": "socks5://env.test:1080", "no_proxy": "*"})
	if got := proxyOf(t, "https://music.youtube.com/"); got != "" {
		t.Errorf("NO_PROXY=*: %q", got)
	}
}

func TestReadEnvironPrefersLowerCase(t *testing.T) {
	e := readEnviron(func(name string) string {
		return map[string]string{"HTTPS_PROXY": "http://upper.test:1", "https_proxy": "http://lower.test:2"}[name]
	})
	got, err := e.proxy(mustURL(t, "https://music.youtube.com/"))
	if err != nil || address(got) != "http://lower.test:2" {
		t.Errorf("proxy = %q, %v, want the lower-case variable's", address(got), err)
	}
	if e.from != "HTTPS_PROXY" || e.server != "http://lower.test:2" {
		t.Errorf("from %s, server %q", e.from, e.server)
	}
	if e := readEnviron(func(string) string { return "" }); e.decides {
		t.Error("an empty environment decides")
	}
}

func TestYTDLPArgs(t *testing.T) {
	captureLogs(t)
	withEnv(t, nil)
	const target = "https://music.youtube.com/"
	now := time.Unix(1_800_000_000, 0)
	for _, tc := range []struct {
		name     string
		settings Settings
		auto     string // automatic setup's answer, with AutoDetect
		want     []string
	}{
		{"no proxy", Settings{}, "", nil},
		// yt-dlp reads the proxy server itself.
		{"the server", Settings{Server: "server.test:3128"}, "", nil},
		{"the server, per scheme", Settings{Server: "http=one.test:80;https=two.test:443"}, "", nil},
		// It takes the http proxy for https when none is set for it, where
		// MixMusic connects directly, as browsers do.
		{"http= alone", Settings{Server: "http=one.test:80"}, "", []string{"--proxy", ""}},
		// It doesn't read the bypass list…
		{"bypassed", Settings{Server: "server.test:3128", Bypass: "*.youtube.com"}, "", []string{"--proxy", ""}},
		// …or automatic setup.
		{"automatic", Settings{AutoDetect: true}, "PROXY auto.test:8080", []string{"--proxy", "http://auto.test:8080"}},
		{"automatic, direct", Settings{AutoDetect: true, Server: "server.test:3128"}, "DIRECT", []string{"--proxy", ""}},
		{"automatic, direct, no server", Settings{AutoDetect: true}, "DIRECT", nil},
		{"automatic, the server", Settings{AutoDetect: true, Server: "server.test:3128"}, "PROXY server.test:3128", nil},
	} {
		f := &fakeAuto{answers: map[string]string{target: tc.auto}}
		withSystem(t, autoPicker(tc.settings, f, &now))
		if got := YTDLPArgs(target); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}

	// On Linux yt-dlp reads none of the settings: it is given the proxy
	// they name, and nothing when they name none.
	withSystem(t, newFollower((&fakeSystem{answer: "http://system.test:3128"}).Proxy, false))
	if got, want := YTDLPArgs(target), []string{"--proxy", "http://system.test:3128"}; !slices.Equal(got, want) {
		t.Errorf("Linux, a proxy: %q, want %q", got, want)
	}
	withSystem(t, newFollower((&fakeSystem{}).Proxy, false))
	if got := YTDLPArgs(target); got != nil {
		t.Errorf("Linux, no proxy: %q", got)
	}
	// On macOS it reads the manual proxies but not a setup script, which
	// MixMusic can't tell apart: it is always given the settings' answer.
	withSystem(t, newFollower((&fakeSystem{answer: "http://system.test:3128"}).Proxy, true))
	if got, want := YTDLPArgs(target), []string{"--proxy", "http://system.test:3128"}; !slices.Equal(got, want) {
		t.Errorf("macOS, a proxy: %q, want %q", got, want)
	}
	withSystem(t, newFollower((&fakeSystem{}).Proxy, true))
	if got, want := YTDLPArgs(target), []string{"--proxy", ""}; !slices.Equal(got, want) {
		t.Errorf("macOS, no proxy: %q, want %q", got, want)
	}

	// With the environment deciding, yt-dlp reads it too, but takes
	// HTTP_PROXY for https as well.
	withSystem(t, NewPicker(Settings{Server: "server.test:3128", Bypass: "*.youtube.com"}))
	for _, tc := range []struct {
		vars map[string]string
		want []string
	}{
		{map[string]string{"HTTPS_PROXY": "http://env.test:8080"}, nil},
		{map[string]string{"ALL_PROXY": "socks5://env.test:1080"}, nil},
		{map[string]string{"NO_PROXY": "intranet.test"}, nil},
		{map[string]string{"HTTPS_PROXY": "http://env.test:8080", "NO_PROXY": "youtube.com"}, nil},
		{map[string]string{"HTTP_PROXY": "http://env.test:8080"}, []string{"--proxy", ""}},
		{map[string]string{"HTTP_PROXY": "http://env.test:8080", "ALL_PROXY": "socks5://env.test:1080"}, []string{"--proxy", "socks5://env.test:1080"}},
		{map[string]string{"HTTP_PROXY": "http://env.test:8080", "NO_PROXY": ".youtube.com"}, nil},
	} {
		withEnv(t, tc.vars)
		if got := YTDLPArgs(target); !slices.Equal(got, tc.want) {
			t.Errorf("environment %v: %q, want %q", tc.vars, got, tc.want)
		}
	}
	withSystem(t, nil)
	withEnv(t, nil)
	if got := YTDLPArgs(target); got != nil {
		t.Errorf("no settings read: %q", got)
	}
}

func TestInstallLogsTheEnvironmentsProxyWithoutCredentials(t *testing.T) {
	for _, tc := range []struct {
		vars map[string]string
		want string
	}{
		{map[string]string{"HTTPS_PROXY": "http://who:secret@env.test:8080"}, "connecting through http://env.test:8080, from HTTPS_PROXY"},
		{map[string]string{"all_proxy": "socks5://who:secret@env.test:1080"}, "connecting through socks5://env.test:1080, from ALL_PROXY"},
		{map[string]string{"NO_PROXY": "intranet.test"}, "connecting directly, from NO_PROXY"},
	} {
		logs := captureLogs(t)
		withSystem(t, nil)
		withEnv(t, tc.vars)
		Install()
		got := logs.String()
		if !strings.Contains(got, tc.want) {
			t.Errorf("%v, log:\n%s", tc.vars, got)
		}
		if strings.Contains(got, "who") || strings.Contains(got, "secret") {
			t.Errorf("the log names the credentials:\n%s", got)
		}
		if current.Load() != nil {
			t.Errorf("%v: read the system's settings, though the environment decides", tc.vars)
		}
	}
}

func TestLoopback(t *testing.T) {
	for host, want := range map[string]bool{
		"localhost":         true,
		"LOCALHOST.":        true,
		"app.localhost":     true,
		"127.0.0.1":         true,
		"127.8.9.10":        true,
		"::1":               true,
		"10.0.0.1":          false,
		"music.youtube.com": false,
		"localhost.test":    false,
	} {
		if got := loopback(host); got != want {
			t.Errorf("loopback(%q) = %v", host, got)
		}
	}
}

// TestProxyNotedForDoH has the proxy a request goes through noted, so that
// its own name stays with the system's DNS under DNS over HTTPS (#661).
func TestProxyNotedForDoH(t *testing.T) {
	Choose(Choice{Mode: Manual, Proxy: &url.URL{Scheme: "http", Host: "gate.example.net:3128"}})
	t.Cleanup(func() { Choose(Choice{Mode: System}) })
	u, _ := url.Parse("https://music.youtube.com/")
	if p, err := Proxy(&http.Request{URL: u}); err != nil || p == nil {
		t.Fatalf("%v, %v", p, err)
	}
	if !netdial.SystemDNS("gate.example.net") {
		t.Error("the proxy's own name isn't the system's to look up")
	}
}
