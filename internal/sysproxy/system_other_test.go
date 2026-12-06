//go:build !windows

package sysproxy

import (
	"os"
	"runtime"
	"testing"

	"github.com/egoist/mygo/netproxy"
)

// TestAskTheSystem asks this computer's settings for the proxy of YouTube
// Music, as Install follows them, changing nothing. With
// MIXMUSIC_SYSTEM_PROXY set, it checks that the settings give that proxy,
// or none for "direct": set one in the system's settings, then run
//
//	MIXMUSIC_SYSTEM_PROXY=http://proxy.example:3128 go test ./internal/sysproxy -run TestAskTheSystem -v
func TestAskTheSystem(t *testing.T) {
	captureLogs(t)
	f := newFollower(netproxy.Proxy, runtime.GOOS == "darwin")
	p := f.Pick(mustURL(t, "https://music.youtube.com/"))
	t.Logf("this computer's proxy for YouTube Music: %s", redacted(p))
	switch got, want := address(p), os.Getenv("MIXMUSIC_SYSTEM_PROXY"); want {
	case "":
	case "direct":
		if got != "" {
			t.Errorf("the settings give %s, want none", redacted(p))
		}
	default:
		if got != want {
			t.Errorf("the settings give %q, want %q", got, want)
		}
	}
}
