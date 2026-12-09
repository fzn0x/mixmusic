// Package netdial makes the connections of MixMusic's requests (#660):
// http.DefaultTransport dials with Default, as internal/sysproxy sets it
// up, and so does every client that clones it. A connection keeps to the
// version of IP the settings choose, and a dial to the SOCKS4 or SOCKS4a
// proxy set opens its tunnel (socks4.go), which Go's transport doesn't
// speak. The names to connect to resolve here, by the system's DNS or, set,
// a DNS-over-HTTPS resolver (doh.go, #661), in DialContext and in lookupIP,
// the names a SOCKS4 proxy takes as addresses.
package netdial

import (
	"context"
	"net"
	"sync/atomic"
	"time"
)

// Family is a version of IP the connections keep to.
type Family int32

const (
	// Any takes the addresses of both versions, as the system does.
	Any Family = iota
	// V4 and V6 take only the addresses of the one, where the other is
	// broken.
	V4
	V6
)

// family is the version of IP the connections that follow keep to.
var family atomic.Int32

// SetFamily has the connections that follow keep to f, and yt-dlp's runs
// (YTDLPArgs). The connections open stay as they are.
func SetFamily(f Family) { family.Store(int32(f)) }

// CurrentFamily is the version of IP the connections keep to.
func CurrentFamily() Family { return Family(family.Load()) }

// network is the network a connection to host dials on: tcp4 or tcp6
// for a name when the family is one; an IP address dials as it is, as a
// cast device's or a router's.
func (f Family) network(network, host string) string {
	if network != "tcp" || net.ParseIP(host) != nil {
		return network
	}
	switch f {
	case V4:
		return "tcp4"
	case V6:
		return "tcp6"
	}
	return network
}

// YTDLPArgs returns the arguments that keep yt-dlp to the version of IP
// set.
func YTDLPArgs() []string {
	switch CurrentFamily() {
	case V4:
		return []string{"--force-ipv4"}
	case V6:
		return []string{"--force-ipv6"}
	}
	return nil
}

// A Dialer connects as the settings choose. Timeout and KeepAlive are a
// net.Dialer's.
type Dialer struct {
	Timeout, KeepAlive time.Duration
}

// Default is http.DefaultTransport's dialer, with the limits Go gives it.
var Default = &Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}

// DialContext connects to addr on network, keeping to the version of IP
// set. With a DNS-over-HTTPS resolver set (#661), the name in addr
// resolves there, and the addresses are tried in turn; a resolver that
// fails fails the dial, a *ResolverError, with no fallback to the
// system's DNS. A connection to the SOCKS4 proxy set is its tunnel's,
// which the transport takes for a SOCKS5 proxy's.
func (d *Dialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	nd := &net.Dialer{Timeout: d.Timeout, KeepAlive: d.KeepAlive}
	var conn net.Conn
	if r := doh.Load(); r != nil && err == nil && resolvesByDoH(network, host) {
		fam := CurrentFamily()
		switch network {
		case "tcp4":
			fam = V4
		case "tcp6":
			fam = V6
		}
		addrs, lerr := r.lookup(ctx, host, fam)
		if lerr != nil {
			return nil, lerr
		}
		conn, err = dialAddrs(ctx, nd, port, addrs)
	} else {
		conn, err = nd.DialContext(ctx, CurrentFamily().network(network, host), addr)
	}
	if err != nil {
		return nil, err
	}
	if p := socks4Of(addr); p != nil {
		return newBridge(ctx, conn, *p), nil
	}
	return conn, nil
}

// resolvesByDoH reports whether the dial of host on network takes the
// DNS-over-HTTPS resolver's answer: a TCP connection to a name that isn't
// the system's own to look up (SystemDNS).
func resolvesByDoH(network, host string) bool {
	switch network {
	case "tcp", "tcp4", "tcp6":
		return !SystemDNS(host)
	}
	return false
}

// lookupIP resolves the names a SOCKS4 proxy, which takes IPv4 addresses
// only, connects to: the DNS-over-HTTPS resolver's answer when one is set
// (#661), else the system's.
var lookupIP = func(ctx context.Context, network, host string) ([]net.IP, error) {
	if r := doh.Load(); r != nil && resolvesByDoH("tcp", host) {
		addrs, err := r.lookup(ctx, host, V4)
		if err != nil {
			return nil, err
		}
		ips := make([]net.IP, len(addrs))
		for i, a := range addrs {
			ips[i] = net.IP(a.AsSlice())
		}
		return ips, nil
	}
	return net.DefaultResolver.LookupIP(ctx, network, host)
}
