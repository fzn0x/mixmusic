// Package phonenet is the network of phones and tablets, a native module of
// MixMusic's own. On Android, in kotlin/: Wi-Fi's multicast lock, which
// lets the phone hear the multicast that mDNS finds computers, speakers and
// TVs by (#900). On iPhone and iPad, in swift/: Bonjour's browsing by the
// system's own mDNS (#982), as raw multicast there needs Apple's multicast
// entitlement.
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
