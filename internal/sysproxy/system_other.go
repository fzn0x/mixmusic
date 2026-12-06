//go:build !windows

package sysproxy

import (
	"runtime"

	"github.com/egoist/mygo/netproxy"
)

// install follows the system's settings as MyGo's netproxy reads them,
// through CFNetwork on macOS and GIO on Linux. yt-dlp reads the manual
// proxies of macOS's settings itself, and none of Linux's.
func install() {
	current.Store(&following{newFollower(netproxy.Proxy, runtime.GOOS == "darwin")})
}
