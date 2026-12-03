// Package phonenet is the network of phones and tablets, a native module of
// MixMusic's own: on Android, in kotlin/, Wi-Fi's multicast lock, which
// lets the phone hear the multicast that mDNS finds computers, speakers and
// TVs by (#900). iOS takes none: its own mDNS needs Apple's multicast
// entitlement, and Bonjour browsing in Swift is #982.
//
// MyGo's native modules are experimental: a release of MyGo may change what
// it generates here, phonenet_native.go and the files named .mygo., which
// mygo build and mygo dev make again. AGENTS.md says how to change the module.
package phonenet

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
