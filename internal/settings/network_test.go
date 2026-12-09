package settings

import (
	"errors"
	"strings"
	"testing"
)

func TestParseProxyAddress(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"socks5://192.168.1.2:1080", "socks5://192.168.1.2:1080"},
		{"  HTTP://Proxy.Example.com:3128/ ", "http://proxy.example.com:3128"},
		{"proxy.lan:8080", "http://proxy.lan:8080"},
		{"socks4a://[2001:db8::1]:1080", "socks4a://[2001:db8::1]:1080"},
		{"https://proxy_1.example.com:443", "https://proxy_1.example.com:443"},
		{"socks4://10.0.0.1:65535", "socks4://10.0.0.1:65535"},
		{"socks5h://localhost:9050", "socks5h://localhost:9050"},
		{"", ""},
	} {
		u, err := ParseProxyAddress(tc.in)
		got := ""
		if u != nil {
			got = u.String()
		}
		if err != nil || got != tc.want {
			t.Errorf("%q: %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
	for _, in := range []string{
		"ftp://proxy.example.com:21",
		"socks5://proxy.example.com",
		"socks5://proxy.example.com:0",
		"socks5://proxy.example.com:65536",
		"socks5://proxy.example.com:+80",
		"http://user:secret@proxy.example.com:3128",
		"http://proxy.example.com:3128/path",
		"http://proxy.example.com:3128?q=1",
		"http://proxy.example.com:3128#top",
		"http://proxy example.com:3128",
		"http://proxy..example.com:3128",
		"http://prøxy.example.com:3128",
		"http://:3128",
		"socks5://" + strings.Repeat("a", 190) + ".com:1080",
	} {
		if u, err := ParseProxyAddress(in); !errors.Is(err, ErrProxyAddress) {
			t.Errorf("%q: %v, %v; want ErrProxyAddress", in, u, err)
		}
	}
}

func TestCleanNetwork(t *testing.T) {
	d := Desktop{Proxy: "elsewhere", ProxyAddress: "proxy.lan:3128", ProxyUser: " who ", ProxyBypass: "<local>;\t*.lan", IPVersion: "5"}.clean()
	want := Desktop{Proxy: ProxySystem, ProxyAddress: "http://proxy.lan:3128", ProxyUser: "who", ProxyBypass: "<local>; *.lan", IPVersion: IPAutomatic}
	if d.Proxy != want.Proxy || d.ProxyAddress != want.ProxyAddress || d.ProxyUser != want.ProxyUser ||
		d.ProxyBypass != want.ProxyBypass || d.IPVersion != want.IPVersion {
		t.Errorf("cleaned to %+v", d)
	}
	d = Desktop{Proxy: ProxyManual, ProxyAddress: "http://who:secret@proxy.lan:3128", ProxyUser: strings.Repeat("u", 256),
		ProxyBypass: strings.Repeat("a;", 1001), IPVersion: IPv6Only}.clean()
	if d.Proxy != ProxyManual || d.ProxyAddress != "" || d.ProxyUser != "" || d.ProxyBypass != DefaultProxyBypass || d.IPVersion != IPv6Only {
		t.Errorf("cleaned to %+v", d)
	}
	if def := Default(); def.Proxy != ProxySystem || def.ProxyBypass != DefaultProxyBypass || def.IPVersion != IPAutomatic || def.ProxyDirectStreams {
		t.Errorf("a new install's: %+v", def.Desktop)
	}
}

func TestParseDoHAddress(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"https://dns.example.com/dns-query", "https://dns.example.com/dns-query"},
		{"  HTTPS://DNS.Example.com/ ", "https://dns.example.com/dns-query"},
		{"https://dns.example.com", "https://dns.example.com/dns-query"},
		{"https://dns.example.com:8443/resolve", "https://dns.example.com:8443/resolve"},
		{"https://1.1.1.1/dns-query", "https://1.1.1.1/dns-query"},
		{"https://[2606:4700:4700::1111]/dns-query", "https://[2606:4700:4700::1111]/dns-query"},
		{"", ""},
	} {
		u, err := ParseDoHAddress(tc.in)
		got := ""
		if u != nil {
			got = u.String()
		}
		if err != nil || got != tc.want {
			t.Errorf("%q: %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
	for _, in := range []string{
		"http://dns.example.com/dns-query",
		"dns.example.com/dns-query",
		"tls://dns.example.com",
		"https://user:secret@dns.example.com/dns-query",
		"https://dns.example.com/dns-query?dns=x",
		"https://dns.example.com/dns-query#top",
		"https://dns.example.com:0/dns-query",
		"https://dns.example.com:/dns-query",
		"https://dns.example.com:70000/dns-query",
		"https://dns example.com/dns-query",
		"https://dns..example.com/dns-query",
		"https:///dns-query",
		"https://" + strings.Repeat("a", 300) + ".com/dns-query",
	} {
		if u, err := ParseDoHAddress(in); !errors.Is(err, ErrDoHAddress) {
			t.Errorf("%q: %v, %v; want ErrDoHAddress", in, u, err)
		}
	}
}

func TestCleanDoH(t *testing.T) {
	d := Desktop{DoH: "elsewhere", DoHAddress: "http://dns.example.com"}.clean()
	if d.DoH != DoHOff || d.DoHAddress != "" {
		t.Errorf("cleaned to %+v", d)
	}
	d = Desktop{DoH: DoHCustom, DoHAddress: "https://DNS.example.com"}.clean()
	if d.DoH != DoHCustom || d.DoHAddress != "https://dns.example.com/dns-query" {
		t.Errorf("cleaned to %+v", d)
	}
	if def := Default(); def.DoH != DoHOff || def.DoHAddress != "" {
		t.Errorf("a new install's: %+v", def.Desktop)
	}
}
