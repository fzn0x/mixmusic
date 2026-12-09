package settings

import (
	"errors"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// How MixMusic picks the proxy of its requests (#660), as Proxy tells.
const (
	// ProxySystem takes the proxy the environment names, as
	// HTTPS_PROXY, or else the system's settings, as at first.
	ProxySystem = ""
	// ProxyNone connects directly, whatever the environment and the
	// system's settings name.
	ProxyNone = "none"
	// ProxyManual connects through ProxyAddress, whatever the environment
	// and the system's settings name.
	ProxyManual = "manual"
)

// The versions of IP MixMusic connects over (#660), as IPVersion tells.
const (
	// IPAutomatic takes both, as the system does, as at first.
	IPAutomatic = ""
	// IPv4Only and IPv6Only take the one: where the other is broken.
	IPv4Only = "4"
	IPv6Only = "6"
)

// ProxySchemes are the kinds of proxy MixMusic speaks, as the schemes of
// their addresses name them, in the order of Manual's Type list.
var ProxySchemes = []string{"http", "https", "socks4", "socks4a", "socks5", "socks5h"}

// MaxProxyAddress is how long a proxy's address may be, in bytes.
const MaxProxyAddress = 200

// DefaultProxyBypass is what connects directly under ProxyManual at first:
// the names without a dot, of the network, and the private and link-local
// ranges of IPv4 and IPv6, which no proxy on the internet reaches.
const DefaultProxyBypass = "<local>;10.0.0.0/8;172.16.0.0/12;192.168.0.0/16;169.254.0.0/16;fc00::/7;fe80::/10"

// maxProxyBypass bounds the bypass list, in bytes, and maxProxyUser the
// user name, as SOCKS5 takes one.
const (
	maxProxyBypass = 2000
	maxProxyUser   = 255
)

// ErrProxyAddress is why a proxy's address isn't one MixMusic takes.
var ErrProxyAddress = errors.New("not a proxy's address: write one as http://proxy.example.com:3128 or socks5://192.168.1.2:1080")

// ParseProxyAddress reads the address of a proxy, as Manual takes it: a
// scheme of ProxySchemes, http when it names none, a host, a name or an IP
// address, and a port from 1 to 65535, in at most MaxProxyAddress bytes,
// with no space, user name, path, query or fragment. A user name belongs
// in ProxyUser, and its password in the credential store. It returns
// ErrProxyAddress for anything else, and nil for "": no proxy.
func ParseProxyAddress(s string) (*url.URL, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	if len(s) > MaxProxyAddress || strings.ContainsFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r) || r == '#' || r == '?' || r == '\\'
	}) {
		return nil, ErrProxyAddress
	}
	if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.User != nil || u.Opaque != "" || u.Path != "" && u.Path != "/" {
		return nil, ErrProxyAddress
	}
	u.Scheme = strings.ToLower(u.Scheme)
	if !slices.Contains(ProxySchemes, u.Scheme) {
		return nil, ErrProxyAddress
	}
	host, port := u.Hostname(), u.Port()
	if !proxyHost(host) || !proxyPort(port) {
		return nil, ErrProxyAddress
	}
	return &url.URL{Scheme: u.Scheme, Host: net.JoinHostPort(strings.ToLower(host), port)}, nil
}

// proxyHost reports whether host names a proxy: an IP address, or a name
// of letters, digits, dashes and underscores between dots, in ASCII, as
// the DNS has them.
func proxyHost(host string) bool {
	if net.ParseIP(host) != nil {
		return true
	}
	if host == "" || len(host) > 253 || strings.HasPrefix(host, ".") || strings.Contains(host, "..") {
		return false
	}
	for _, r := range host {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.') {
			return false
		}
	}
	return true
}

// proxyPort reports whether port is one from 1 to 65535, in digits.
func proxyPort(port string) bool {
	if port == "" || len(port) > 5 || strings.ContainsFunc(port, func(r rune) bool { return r < '0' || r > '9' }) {
		return false
	}
	n, err := strconv.Atoi(port)
	return err == nil && n >= 1 && n <= 65535
}

// cleanProxy is how MixMusic picks the proxy, the system's for anything
// it doesn't know.
func cleanProxy(p string) string {
	switch p {
	case ProxyNone, ProxyManual:
		return p
	}
	return ProxySystem
}

// cleanProxyAddress is s as ParseProxyAddress reads it, "" for an address
// it doesn't take.
func cleanProxyAddress(s string) string {
	u, err := ParseProxyAddress(s)
	if err != nil || u == nil {
		return ""
	}
	return u.String()
}

// cleanProxyUser is the user name without the spaces around it, "" for one
// with control characters or longer than SOCKS5 takes.
func cleanProxyUser(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > maxProxyUser || strings.ContainsFunc(s, unicode.IsControl) {
		return ""
	}
	return s
}

// cleanProxyBypass is the bypass list without control characters, or the
// one of a new install when it's longer than maxProxyBypass.
func cleanProxyBypass(s string) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s))
	if len(s) > maxProxyBypass {
		return DefaultProxyBypass
	}
	return s
}

// cleanIPVersion is the version of IP, both for anything else.
func cleanIPVersion(v string) string {
	switch v {
	case IPv4Only, IPv6Only:
		return v
	}
	return IPAutomatic
}

// The resolvers MixMusic looks names up with over DNS-over-HTTPS (#661),
// as DoH tells; internal/netdial has their addresses.
const (
	// DoHOff looks names up through the system's DNS, as at first.
	DoHOff = ""
	// DoHCloudflare, DoHGoogle, DoHQuad9 and DoHAdGuard are the four
	// resolvers whose addresses MixMusic carries; AdGuard's is the one
	// that filters nothing.
	DoHCloudflare = "cloudflare"
	DoHGoogle     = "google"
	DoHQuad9      = "quad9"
	DoHAdGuard    = "adguard"
	// DoHCustom looks them up with the resolver of DoHAddress.
	DoHCustom = "custom"
)

// DoHChoices are the choices of DNS over HTTPS, in the order of its list.
var DoHChoices = []string{DoHOff, DoHCloudflare, DoHGoogle, DoHQuad9, DoHAdGuard, DoHCustom}

// MaxDoHAddress is how long a resolver's address may be, in bytes.
const MaxDoHAddress = 300

// ErrDoHAddress is why a resolver's address isn't one MixMusic takes.
var ErrDoHAddress = errors.New("not a resolver's address: write one as https://dns.example.com/dns-query")

// ParseDoHAddress reads the address of a DNS-over-HTTPS resolver, as
// Custom takes it: https, a host, a name or an IP address, an optional
// port from 1 to 65535 and a path, in at most MaxDoHAddress bytes, with no
// space, user name, query or fragment. A path of none is /dns-query, the
// one RFC 8484 suggests. It returns ErrDoHAddress for anything else, a
// plain http address included, and nil for "": none.
func ParseDoHAddress(s string) (*url.URL, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	if len(s) > MaxDoHAddress || strings.ContainsFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r) || r == '#' || r == '?' || r == '\\'
	}) {
		return nil, ErrDoHAddress
	}
	u, err := url.Parse(s)
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.User != nil || u.Opaque != "" {
		return nil, ErrDoHAddress
	}
	host, port := u.Hostname(), u.Port()
	if !proxyHost(host) || port != "" && !proxyPort(port) || strings.HasSuffix(u.Host, ":") {
		return nil, ErrDoHAddress
	}
	path := u.Path
	if path == "" || path == "/" {
		path = "/dns-query"
	}
	return &url.URL{Scheme: "https", Host: strings.ToLower(u.Host), Path: path}, nil
}

// cleanDoH is how MixMusic looks names up, the system's DNS for anything
// it doesn't know.
func cleanDoH(v string) string {
	if slices.Contains(DoHChoices, v) {
		return v
	}
	return DoHOff
}

// cleanDoHAddress is s as ParseDoHAddress reads it, "" for an address it
// doesn't take.
func cleanDoHAddress(s string) string {
	u, err := ParseDoHAddress(s)
	if err != nil || u == nil {
		return ""
	}
	return u.String()
}
