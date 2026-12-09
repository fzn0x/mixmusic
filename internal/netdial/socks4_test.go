package netdial

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync"
	"testing"
)

// socks4Server is a SOCKS4 and SOCKS4a proxy, which connects every tunnel
// to the one address it reaches, answers code, 90 to grant, and remembers
// what each request asked for.
type socks4Server struct {
	ln   net.Listener
	to   string
	code byte

	mu    sync.Mutex
	asked []socks4Ask
}

// socks4Ask is what a request of a SOCKS4 proxy asked for.
type socks4Ask struct {
	ip, user, name string
	port           int
}

func newSOCKS4Server(t *testing.T, to string, code byte) *socks4Server {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &socks4Server{ln: ln, to: to, code: code}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go s.serve(c)
		}
	}()
	return s
}

func (s *socks4Server) serve(c net.Conn) {
	defer c.Close()
	r := bufio.NewReader(c)
	head := make([]byte, 8)
	if _, err := io.ReadFull(r, head); err != nil || head[0] != 4 || head[1] != 1 {
		return
	}
	user, err := r.ReadString(0)
	if err != nil {
		return
	}
	ask := socks4Ask{ip: net.IP(head[4:8]).String(), user: user[:len(user)-1], port: int(head[2])<<8 | int(head[3])}
	if head[4] == 0 && head[5] == 0 && head[6] == 0 && head[7] != 0 {
		name, err := r.ReadString(0)
		if err != nil {
			return
		}
		ask.name = name[:len(name)-1]
	}
	s.mu.Lock()
	s.asked = append(s.asked, ask)
	s.mu.Unlock()
	if _, err := c.Write([]byte{0, s.code, 0, 0, 0, 0, 0, 0}); err != nil || s.code != 90 {
		return
	}
	up, err := net.Dial("tcp", s.to)
	if err != nil {
		return
	}
	defer up.Close()
	go io.Copy(up, r)
	io.Copy(c, up)
}

func (s *socks4Server) requests() []socks4Ask {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]socks4Ask(nil), s.asked...)
}

// throughSOCKS4 returns a client that reaches its addresses through the
// SOCKS4 proxy p, as MixMusic's transport does: given as a SOCKS5 proxy,
// and dialed with Default.
func throughSOCKS4(t *testing.T, p SOCKS4) *http.Client {
	SetSOCKS4(&p)
	t.Cleanup(func() { SetSOCKS4(nil) })
	proxy := &url.URL{Scheme: "socks5", Host: p.Addr}
	tr := &http.Transport{Proxy: http.ProxyURL(proxy), DialContext: Default.DialContext, DisableKeepAlives: true}
	return &http.Client{Transport: tr}
}

func TestSOCKS4Tunnels(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "through") }))
	defer site.Close()
	_, port, _ := net.SplitHostPort(site.Listener.Addr().String())
	lookups := 0
	lookupIP = func(_ context.Context, network, host string) ([]net.IP, error) {
		lookups++
		if network != "ip4" || host != "music.test" {
			t.Errorf("looked up %s %s", network, host)
		}
		return []net.IP{net.IPv4(127, 0, 0, 1)}, nil
	}
	defer func() { lookupIP = net.DefaultResolver.LookupIP }()

	for _, tc := range []struct {
		name string
		p    SOCKS4
		url  string
		want socks4Ask
	}{
		// SOCKS4 takes an IPv4 address, which a name resolves to here.
		{"socks4", SOCKS4{}, "http://music.test:" + port + "/", socks4Ask{ip: "127.0.0.1"}},
		{"socks4 address", SOCKS4{User: "listener"}, "http://127.0.0.1:" + port + "/", socks4Ask{ip: "127.0.0.1", user: "listener"}},
		// SOCKS4a sends the name, behind the address 0.0.0.1.
		{"socks4a", SOCKS4{Names: true, User: "listener"}, "http://music.test:" + port + "/", socks4Ask{ip: "0.0.0.1", user: "listener", name: "music.test"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := newSOCKS4Server(t, site.Listener.Addr().String(), 90)
			tc.p.Addr = srv.ln.Addr().String()
			res, err := throughSOCKS4(t, tc.p).Get(tc.url)
			if err != nil {
				t.Fatal(err)
			}
			body, _ := io.ReadAll(res.Body)
			res.Body.Close()
			if string(body) != "through" {
				t.Errorf("answered %q", body)
			}
			tc.want.port, _ = strconv.Atoi(port)
			if got := srv.requests(); len(got) != 1 || got[0] != tc.want {
				t.Errorf("asked %+v, want %+v", got, tc.want)
			}
		})
	}
	if lookups != 1 {
		t.Errorf("looked %d names up, want the one of SOCKS4", lookups)
	}
}

func TestSOCKS4Refuses(t *testing.T) {
	for code, want := range map[byte]error{91: ErrRefused, 92: ErrUserID, 93: ErrUserID} {
		srv := newSOCKS4Server(t, "127.0.0.1:1", code)
		_, err := throughSOCKS4(t, SOCKS4{Addr: srv.ln.Addr().String(), Names: true}).Get("http://music.test/")
		if !errors.Is(err, want) {
			t.Errorf("code %d: %v, want %v", code, err, want)
		}
	}
}

func TestDialsOtherAddressesAsTheyAre(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	SetSOCKS4(&SOCKS4{Addr: "127.0.0.1:1"})
	defer SetSOCKS4(nil)
	c, err := Default.DialContext(context.Background(), "tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, ok := c.(*bridge); ok {
		t.Error("a connection to another address is a SOCKS4 tunnel's")
	}
}

func TestFamily(t *testing.T) {
	defer SetFamily(Any)
	for _, tc := range []struct {
		f             Family
		host, network string
		args          []string
	}{
		{Any, "music.youtube.com", "tcp", nil},
		{V4, "music.youtube.com", "tcp4", []string{"--force-ipv4"}},
		{V6, "music.youtube.com", "tcp6", []string{"--force-ipv6"}},
		// An address dials as it is.
		{V6, "192.168.1.20", "tcp", []string{"--force-ipv6"}},
		{V4, "::1", "tcp", []string{"--force-ipv4"}},
	} {
		SetFamily(tc.f)
		if got := CurrentFamily().network("tcp", tc.host); got != tc.network {
			t.Errorf("%d, %s: %s, want %s", tc.f, tc.host, got, tc.network)
		}
		if got := YTDLPArgs(); len(got) != len(tc.args) || len(got) > 0 && got[0] != tc.args[0] {
			t.Errorf("%d: yt-dlp gets %q, want %q", tc.f, got, tc.args)
		}
	}
	if got := Any.network("udp", "music.youtube.com"); got != "udp" {
		t.Errorf("udp: %s", got)
	}
}
