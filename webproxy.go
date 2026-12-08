package main

import (
	"os"
	"runtime"
	"strings"

	"github.com/fzn0x/mixmusic/internal/app"
)

// webViewArgs is the variable WebView2 takes the arguments of its browser
// from, which must be set before its first page.
const webViewArgs = "WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS"

// proxyWebPages has WebView2's pages, as Google's sign-in, take the proxy
// of MixMusic's settings on Windows (#660), from its browser's arguments:
// a change applies from the next start. Proxy arguments the user set stay
// theirs. macOS's and Linux's web views follow the system's proxy until
// MyGo can set theirs.
func proxyWebPages(a *app.App) {
	if runtime.GOOS != "windows" {
		return
	}
	args, extra := os.Getenv(webViewArgs), a.WebProxyArgs()
	if extra == "" || strings.Contains(args, "proxy-server") {
		return
	}
	os.Setenv(webViewArgs, strings.TrimSpace(args+" "+extra))
}
