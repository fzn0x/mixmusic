package tools

import (
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/netdial"
	"github.com/fzn0x/mixmusic/internal/sysproxy"
)

// TestYTDLPNetwork has yt-dlp keep to the version of IP of the settings,
// and take the sign-in of their proxy from its environment, off its
// command line (#660).
func TestYTDLPNetwork(t *testing.T) {
	m := New(t.TempDir())
	if env := m.YTDLPEnv(); env != nil {
		t.Errorf("the environment changes with no proxy of the settings: %q", env)
	}
	netdial.SetFamily(netdial.V6)
	defer netdial.SetFamily(netdial.Any)
	if args := m.YTDLPArgs(""); !slices.Contains(args, "--force-ipv6") {
		t.Errorf("IPv6 only: %q", args)
	}

	proxy := &url.URL{Scheme: "socks5", Host: "proxy.test:1080", User: url.UserPassword("who", "secret")}
	sysproxy.Choose(sysproxy.Choice{Mode: sysproxy.Manual, Proxy: proxy})
	defer sysproxy.Choose(sysproxy.Choice{Mode: sysproxy.System})
	args := m.YTDLPArgs("")
	if slices.Contains(args, "--proxy") || strings.Contains(strings.Join(args, " "), "secret") {
		t.Errorf("the sign-in is on the command line: %q", args)
	}
	if env := m.YTDLPEnv(); !slices.Contains(env, "https_proxy=socks5://who:secret@proxy.test:1080") {
		t.Errorf("the environment: %q", env)
	}
}
