package netdial

import "net/netip"

// The four resolvers MixMusic carries (#661), with the addresses each
// provider documents for it: a preset reaches its resolver by those, so
// that the lookup of the resolver's own name needs no resolver. Each
// provider's own pages say them (read 2026-12-09):
//
//   - Cloudflare: https://cloudflare-dns.com/dns-query
//     (developers.cloudflare.com/1.1.1.1/encryption/dns-over-https/make-api-requests/),
//     at 1.1.1.1, 1.0.0.1, 2606:4700:4700::1111 and 2606:4700:4700::1001
//     (developers.cloudflare.com/1.1.1.1/ip-addresses/).
//   - Google: https://dns.google/dns-query
//     (developers.google.com/speed/public-dns/docs/doh), at 8.8.8.8,
//     8.8.4.4, 2001:4860:4860::8888 and 2001:4860:4860::8844
//     (developers.google.com/speed/public-dns/docs/using).
//   - Quad9, the secured service: https://dns.quad9.net/dns-query, at
//     9.9.9.9, 149.112.112.112, 2620:fe::fe and 2620:fe::9
//     (quad9.net/support/faq/).
//   - AdGuard, the non-filtering resolver:
//     https://unfiltered.adguard-dns.com/dns-query, at 94.140.14.140,
//     94.140.14.141, 2a10:50c0::1:ff and 2a10:50c0::2:ff
//     (adguard-dns.io/kb/general/dns-providers/).
var presets = map[string]DoH{
	"cloudflare": {
		Name: "Cloudflare",
		URL:  "https://cloudflare-dns.com/dns-query",
		Bootstrap: addrs("1.1.1.1", "1.0.0.1",
			"2606:4700:4700::1111", "2606:4700:4700::1001"),
	},
	"google": {
		Name: "Google",
		URL:  "https://dns.google/dns-query",
		Bootstrap: addrs("8.8.8.8", "8.8.4.4",
			"2001:4860:4860::8888", "2001:4860:4860::8844"),
	},
	"quad9": {
		Name: "Quad9",
		URL:  "https://dns.quad9.net/dns-query",
		Bootstrap: addrs("9.9.9.9", "149.112.112.112",
			"2620:fe::fe", "2620:fe::9"),
	},
	"adguard": {
		Name: "AdGuard",
		URL:  "https://unfiltered.adguard-dns.com/dns-query",
		Bootstrap: addrs("94.140.14.140", "94.140.14.141",
			"2a10:50c0::1:ff", "2a10:50c0::2:ff"),
	},
}

// Preset returns the resolver the setting key names: cloudflare, google,
// quad9 or adguard.
func Preset(key string) (DoH, bool) {
	p, ok := presets[key]
	return p, ok
}

func addrs(s ...string) []netip.Addr {
	out := make([]netip.Addr, len(s))
	for i, a := range s {
		out[i] = netip.MustParseAddr(a)
	}
	return out
}
