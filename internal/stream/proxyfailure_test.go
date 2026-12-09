package stream

import (
	"errors"
	"net"
	"net/url"
	"testing"

	"github.com/fzn0x/mixmusic/internal/sysproxy"
)

// TestFailuresNameTheProxy: a stream whose request, or run of yt-dlp,
// failed at the proxy of the settings says so, naming it, rather than
// blaming YouTube's servers (#660).
func TestFailuresNameTheProxy(t *testing.T) {
	sysproxy.Choose(sysproxy.Choice{Mode: sysproxy.Manual, Proxy: &url.URL{Scheme: "http", Host: "proxy.test:3128"}})
	defer sysproxy.Choose(sysproxy.Choice{Mode: sysproxy.System})

	err := &url.Error{Op: "Get", URL: "https://rr1---sn-test.googlevideo.com/videoplayback",
		Err: &net.OpError{Op: "proxyconnect", Net: "tcp", Err: errors.New("connection refused")}}
	se := serveError(err)
	if se.Error() != "the proxy at proxy.test:3128 did not answer" || se.Unreachable {
		t.Errorf("the audio's: %q, unreachable %v", se, se.Unreachable)
	}

	f := ytdlpFailure("ERROR: [youtube] abc: Unable to download API page: ('Unable to connect to proxy', " +
		"OSError('Tunnel connection failed: 407 Proxy Authentication Required'))\n")
	if !errors.Is(f, sysproxy.ErrSignIn) {
		t.Errorf("yt-dlp's: %v", f)
	}
	if got, ok := sysproxy.Failed(f); !ok || !got.SignIn || got.Proxy != "proxy.test:3128" {
		t.Errorf("Failed(yt-dlp's): %+v, %v", got, ok)
	}
}
