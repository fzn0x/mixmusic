// Package phonenet is the network of phones and tablets, a native module of
// MixMusic's own. On Android, in kotlin/: Wi-Fi's multicast lock, which
// lets the phone hear the multicast that mDNS finds computers, speakers and
// TVs by (#900). On iPhone and iPad, in swift/: Bonjour's browsing by the
// system's own mDNS (#982), as raw multicast there needs Apple's multicast
// entitlement. On both, the cookies of the app's web views (#1398).
//
// MyGo's native modules are experimental: a release of MyGo may change what
// it generates here, phonenet_native.go and the files named .mygo., which
// mygo build and mygo dev make again. AGENTS.md says how to change the module.
package phonenet

import (
	"context"
	"time"
)

// Multicast is Wi-Fi's multicast lock: while it is held, the phone keeps
// the multicast packets it would drop to save its battery, as many Android
// phones do, which mDNS's answers are.
//
//mygo:native
type Multicast interface {
	// Acquire holds the lock, which holding already keeps.
	Acquire() error
	// Release lets the lock go, which letting go already keeps.
	Release() error
}

// Bonjour browses the local network for a DNS-SD service by the system's
// own mDNS: on iOS, Network's NWBrowser, which an app may use for the
// services its NSBonjourServices names, once the user lets it use the local
// network.
//
//mygo:native
type Bonjour interface {
	// Browse finds the instances of service, as "_mixmusic._tcp", that
	// answer within wait, each with its address and its TXT record.
	Browse(ctx context.Context, service string, wait time.Duration) ([]Instance, error)
}

// Instance is an instance of a service: its name, its address, as a host
// (an IP address) and a port, and its TXT record's keys and values.
type Instance struct {
	Name string
	Host string
	Port int
	Text map[string]string
}

// WebCookies is the cookie store of the app's web views, which mygo.Cookies
// reads on computers alone (egoist/mygo#2108): on Android, the process's
// CookieManager, where MyGo's web view, an android.webkit.WebView, keeps
// its cookies; on iPhone and iPad, WebKit's default website data store,
// which MyGo's WKWebView uses. A phone's sign-in to YouTube Music at
// Google's own page takes its session from there (#1398).
//
//mygo:native
type WebCookies interface {
	// Header returns the cookies a request to url sends, as the value of a
	// Cookie header, "name=value; name=value": "" when there are none.
	Header(ctx context.Context, url string) (string, error)
	// Forget deletes the cookies that requests to each of origins send,
	// as "https://accounts.google.com": those of other sites stay.
	Forget(ctx context.Context, origins []string) error
}

// SignInPage is a site's sign-in page in a plain web view of the system's
// own, which keeps its cookies where WebCookies reads them: on Android, a
// dialog over the app's Activity, the whole screen. MyGo's web window
// there adds its bridge and a script that replaces fetch and
// XMLHttpRequest to every page it shows, and Google's sign-in refuses such
// a page ("Something went wrong", egoist/mygo#4091) (#1398).
//
//mygo:native
type SignInPage interface {
	// Open shows url, full screen, until a page whose URL begins with done
	// has loaded, then returns true; false once the user left it. ctx's
	// end closes it.
	Open(ctx context.Context, url, done string) (bool, error)
}
