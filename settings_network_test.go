package main

import (
	"errors"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/sysproxy"
	"github.com/fzn0x/mixmusic/locales"
)

// TestProxyTestSaid tells each thing Test connection can find (#660).
func TestProxyTestSaid(t *testing.T) {
	for _, tc := range []struct {
		ck   sysproxy.Check
		want string
	}{
		{sysproxy.Check{Proxy: "socks5://proxy.test:1080", Took: 142 * time.Millisecond, Status: 204},
			locales.NetworkTestThrough("socks5://proxy.test:1080", 142)},
		{sysproxy.Check{Took: 80 * time.Millisecond, Status: 204}, locales.NetworkTestDirect(80)},
		{sysproxy.Check{AtProxy: true, Failure: sysproxy.Failure{Proxy: "proxy.test:1080"}, Err: errors.New("refused")},
			sentenceStart(locales.ErrorProxyNoAnswer("proxy.test:1080")) + "."},
		{sysproxy.Check{AtProxy: true, Failure: sysproxy.Failure{Proxy: "proxy.test:3128", SignIn: true}, Err: errors.New("407")},
			sentenceStart(locales.ErrorProxySignIn("proxy.test:3128")) + "."},
		{sysproxy.Check{AtProxy: true, Failure: sysproxy.Failure{Proxy: "proxy.test:3128", Status: 403}, Err: errors.New("403")},
			sentenceStart(locales.ErrorProxyStatus("proxy.test:3128", "403")) + "."},
		{sysproxy.Check{TimedOut: true, Err: errors.New("timeout")}, locales.NetworkTestTimedOut()},
		{sysproxy.Check{Err: errors.New("no route")}, locales.NetworkTestFailed("no route")},
		{sysproxy.Check{Status: 403, Took: time.Second}, locales.NetworkTestStatus("403")},
	} {
		if got := proxyTestSaid(tc.ck); got != tc.want {
			t.Errorf("%+v: %q, want %q", tc.ck, got, tc.want)
		}
	}
}

// TestProxyType writes the scheme the Type list chooses in place of the
// address's own, and reads the one typed.
func TestProxyType(t *testing.T) {
	for _, tc := range []struct{ address, chosen, want string }{
		{"socks5://192.168.1.2:1080", "", "socks5"},
		{"HTTPS://proxy.test:443", "socks4", "https"},
		{"proxy.test:3128", "socks4a", "socks4a"},
		{"", "", "http"},
	} {
		if got := proxySchemeOf(tc.address, tc.chosen); got != tc.want {
			t.Errorf("%q, %q: %q, want %q", tc.address, tc.chosen, got, tc.want)
		}
	}
}
