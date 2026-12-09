package netdial

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

// fakeDoH is a DNS-over-HTTPS resolver of the names it is given, which
// counts and keeps the queries it gets.
type fakeDoH struct {
	srv   *httptest.Server
	names map[string][]string
	ttl   uint32
	// status, when not 0, is what it answers with in place of a message.
	status  atomic.Int32
	queries atomic.Int32

	mu   sync.Mutex
	got  []dnsmessage.Message
	reqs []*http.Request
}

func newFakeDoH(t *testing.T, names map[string][]string) *fakeDoH {
	f := &fakeDoH{names: names, ttl: 300}
	f.srv = httptest.NewTLSServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeDoH) serve(w http.ResponseWriter, r *http.Request) {
	f.queries.Add(1)
	if s := f.status.Load(); s != 0 {
		http.Error(w, "no", int(s))
		return
	}
	wire, err := base64.RawURLEncoding.DecodeString(r.URL.Query().Get("dns"))
	var q dnsmessage.Message
	if err != nil || q.Unpack(wire) != nil || len(q.Questions) != 1 {
		http.Error(w, "bad", http.StatusBadRequest)
		return
	}
	f.mu.Lock()
	f.got, f.reqs = append(f.got, q), append(f.reqs, r)
	f.mu.Unlock()
	qu := q.Questions[0]
	host := qu.Name.String()
	host = host[:len(host)-1]
	res := dnsmessage.Message{
		Header:    dnsmessage.Header{ID: q.ID, Response: true, RecursionDesired: true, RecursionAvailable: true},
		Questions: q.Questions,
	}
	addrs, ok := f.names[host]
	if !ok {
		res.Header.RCode = dnsmessage.RCodeNameError
	}
	for _, a := range addrs {
		ip := netip.MustParseAddr(a)
		h := dnsmessage.ResourceHeader{Name: qu.Name, Class: dnsmessage.ClassINET, TTL: f.ttl}
		switch {
		case ip.Is4() && qu.Type == dnsmessage.TypeA:
			h.Type = dnsmessage.TypeA
			res.Answers = append(res.Answers, dnsmessage.Resource{Header: h, Body: &dnsmessage.AResource{A: ip.As4()}})
		case ip.Is6() && qu.Type == dnsmessage.TypeAAAA:
			h.Type = dnsmessage.TypeAAAA
			res.Answers = append(res.Answers, dnsmessage.Resource{Header: h, Body: &dnsmessage.AAAAResource{AAAA: ip.As16()}})
		}
	}
	out, _ := res.Pack()
	w.Header().Set("Content-Type", "application/dns-message")
	w.Write(out)
}

// resolver is a resolver of f's, reached at the loopback address and
// trusted for its test certificate, named name.
func (f *fakeDoH) resolver(t *testing.T) *resolver {
	t.Helper()
	u, _ := url.Parse(f.srv.URL)
	r := newResolver(DoH{
		Name:      "Test",
		URL:       "https://example.com:" + u.Port() + "/dns-query",
		Bootstrap: []netip.Addr{netip.MustParseAddr("127.0.0.1")},
	})
	pool := x509.NewCertPool()
	pool.AddCert(f.srv.Certificate())
	r.client.Transport.(*http.Transport).TLSClientConfig = &tls.Config{RootCAs: pool}
	return r
}

// use sets r as the resolver of the dials, until the test ends.
func use(t *testing.T, r *resolver) {
	t.Helper()
	old := doh.Load()
	doh.Store(r)
	t.Cleanup(func() { doh.Store(old); SetFamily(Any) })
}

func TestDoHQuery(t *testing.T) {
	f := newFakeDoH(t, map[string][]string{"music.example.org": {"192.0.2.7", "2001:db8::7"}})
	r := f.resolver(t)
	addrs, err := r.lookup(context.Background(), "Music.Example.org.", Any)
	if err != nil || len(addrs) != 2 {
		t.Fatalf("%v, %v", addrs, err)
	}
	if addrs[0] != netip.MustParseAddr("2001:db8::7") || addrs[1] != netip.MustParseAddr("192.0.2.7") {
		t.Errorf("addresses %v", addrs)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	types := map[dnsmessage.Type]bool{}
	for i, q := range f.got {
		qu := q.Questions[0]
		types[qu.Type] = true
		if q.ID != 0 || !q.RecursionDesired || qu.Name.String() != "music.example.org." || qu.Class != dnsmessage.ClassINET {
			t.Errorf("query %+v", q)
		}
		req := f.reqs[i]
		if req.Method != http.MethodGet || req.Header.Get("Accept") != "application/dns-message" ||
			req.Header.Get("Cookie") != "" || req.Header.Get("Referer") != "" || req.URL.Path != "/dns-query" {
			t.Errorf("request %s %s %v", req.Method, req.URL, req.Header)
		}
	}
	if !types[dnsmessage.TypeA] || !types[dnsmessage.TypeAAAA] || len(f.got) != 2 {
		t.Errorf("asked %v in %d queries", types, len(f.got))
	}
}

func TestDoHFamilies(t *testing.T) {
	f := newFakeDoH(t, map[string][]string{"music.example.org": {"192.0.2.7", "2001:db8::7"}})
	r := f.resolver(t)
	addrs, err := r.lookup(context.Background(), "music.example.org", V4)
	if err != nil || len(addrs) != 1 || !addrs[0].Is4() || f.queries.Load() != 1 {
		t.Errorf("IPv4 only: %v, %v, %d queries", addrs, err, f.queries.Load())
	}
	addrs, err = r.lookup(context.Background(), "music.example.org", V6)
	if err != nil || len(addrs) != 1 || !addrs[0].Is6() || f.queries.Load() != 2 {
		t.Errorf("IPv6 only: %v, %v, %d queries", addrs, err, f.queries.Load())
	}
}

func TestDoHCachesByTTL(t *testing.T) {
	f := newFakeDoH(t, map[string][]string{"music.example.org": {"192.0.2.7"}})
	f.ttl = 60
	r := f.resolver(t)
	now := time.Now()
	r.now = func() time.Time { return now }
	for range 3 {
		if _, err := r.lookup(context.Background(), "music.example.org", V4); err != nil {
			t.Fatal(err)
		}
	}
	if n := f.queries.Load(); n != 1 {
		t.Errorf("%d queries in the time to live", n)
	}
	now = now.Add(59 * time.Second)
	r.lookup(context.Background(), "music.example.org", V4)
	if n := f.queries.Load(); n != 1 {
		t.Errorf("%d queries a second before it ended", n)
	}
	now = now.Add(2 * time.Second)
	r.lookup(context.Background(), "music.example.org", V4)
	if n := f.queries.Load(); n != 2 {
		t.Errorf("%d queries after it ended", n)
	}
	// A time to live of 0 is kept no longer than the answer.
	f.ttl = 0
	f.names["zero.example.org"] = []string{"192.0.2.8"}
	r.lookup(context.Background(), "zero.example.org", V4)
	r.lookup(context.Background(), "zero.example.org", V4)
	if n := f.queries.Load(); n != 4 {
		t.Errorf("%d queries for a time to live of 0", n)
	}
}

func TestDoHNoSuchName(t *testing.T) {
	f := newFakeDoH(t, nil)
	_, err := f.resolver(t).lookup(context.Background(), "gone.example.org", Any)
	var de *net.DNSError
	if !errors.As(err, &de) || !de.IsNotFound {
		t.Errorf("%v", err)
	}
	if _, failed := Failed(err); failed {
		t.Error("a name that doesn't exist is no failure of the resolver")
	}
}

// A resolver that fails fails the dial, naming it, with no fallback to the
// system's DNS (#661): the name here is one the system could not resolve
// either, but the listener answers at the address the dial would reach.
func TestDoHFailureIsStrict(t *testing.T) {
	f := newFakeDoH(t, map[string][]string{"music.example.org": {"127.0.0.1"}})
	r := f.resolver(t)
	use(t, r)
	f.status.Store(http.StatusInternalServerError)
	_, err := Default.DialContext(context.Background(), "tcp", "music.example.org:80")
	re, ok := Failed(err)
	if !ok || re.Resolver != "Test" || re.Host != "music.example.org" {
		t.Fatalf("%v", err)
	}
	// Through a client, as the requests go.
	c := &http.Client{Transport: &http.Transport{DialContext: Default.DialContext}}
	_, err = c.Get("http://music.example.org/")
	if _, ok := Failed(err); !ok {
		t.Errorf("through a client: %v", err)
	}
}

func TestDoHDial(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			io.WriteString(c, "hi")
			c.Close()
		}
	}()
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	// The first address answers nothing: the dial goes on to the next.
	f := newFakeDoH(t, map[string][]string{"music.example.org": {"192.0.2.1", "127.0.0.1"}})
	use(t, f.resolver(t))
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	c, err := Default.DialContext(ctx, "tcp", "music.example.org:"+port)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	buf := make([]byte, 2)
	if _, err := io.ReadFull(c, buf); err != nil || string(buf) != "hi" {
		t.Errorf("%q, %v", buf, err)
	}
}

func TestSystemNames(t *testing.T) {
	NoteProxy("Proxy.Corp.example.com")
	for host, want := range map[string]bool{
		"music.example.org": false, "youtube.com.": false,
		"localhost": true, "nas": true, "nas.local": true, "pi.lan": true, "x.home.arpa": true,
		"a.internal": true, "a.localhost": true, "192.168.1.5": true, "::1": true, "": true,
		"proxy.corp.example.com": true,
	} {
		if got := SystemDNS(host); got != want {
			t.Errorf("SystemDNS(%q) = %v", host, got)
		}
	}
	f := newFakeDoH(t, nil)
	use(t, f.resolver(t))
	if resolvesByDoH("udp", "music.example.org") || !resolvesByDoH("tcp6", "music.example.org") || resolvesByDoH("tcp", "nas.local") {
		t.Error("resolvesByDoH")
	}
}

func TestSOCKS4NamesByDoH(t *testing.T) {
	f := newFakeDoH(t, map[string][]string{"music.example.org": {"192.0.2.7", "2001:db8::7"}})
	use(t, f.resolver(t))
	ips, err := lookupIP(context.Background(), "ip4", "music.example.org")
	if err != nil || len(ips) != 1 || ips[0].To4() == nil || ips[0].String() != "192.0.2.7" {
		t.Errorf("%v, %v", ips, err)
	}
	f.status.Store(http.StatusBadGateway)
	if _, err := lookupIP(context.Background(), "ip4", "other.example.org"); err == nil {
		t.Error("a resolver that failed")
	} else if _, ok := Failed(err); !ok {
		t.Errorf("%v", err)
	}
}

func TestSetDoHKeepsAnswers(t *testing.T) {
	defer SetDoH(nil)
	p, ok := Preset("cloudflare")
	if !ok {
		t.Fatal("no Cloudflare")
	}
	SetDoH(&p)
	first := doh.Load()
	SetDoH(&p)
	if doh.Load() != first {
		t.Error("the same resolver again started afresh")
	}
	g, _ := Preset("google")
	SetDoH(&g)
	if doh.Load() == first {
		t.Error("another resolver kept the old one")
	}
	if c, ok := CurrentDoH(); !ok || c.Name != "Google" {
		t.Errorf("%+v, %v", c, ok)
	}
	SetDoH(nil)
	if _, ok := CurrentDoH(); ok {
		t.Error("still set")
	}
}

func TestPresets(t *testing.T) {
	for key, p := range presets {
		u, err := url.Parse(p.URL)
		if err != nil || u.Scheme != "https" || u.Path != "/dns-query" || p.Name == "" || len(p.Bootstrap) != 4 {
			t.Errorf("%s: %+v", key, p)
		}
		v4, v6 := 0, 0
		for _, a := range p.Bootstrap {
			if a.Is4() {
				v4++
			} else {
				v6++
			}
		}
		if v4 != 2 || v6 != 2 {
			t.Errorf("%s: %d IPv4 and %d IPv6 addresses", key, v4, v6)
		}
	}
	if len(presets) != 4 {
		t.Errorf("%d presets", len(presets))
	}
}

func TestInterleave(t *testing.T) {
	in := addrs("192.0.2.1", "192.0.2.2", "2001:db8::1", "2001:db8::2", "2001:db8::3")
	got := interleave(in)
	want := addrs("2001:db8::1", "192.0.2.1", "2001:db8::2", "192.0.2.2", "2001:db8::3")
	if len(got) != len(want) {
		t.Fatalf("%v", got)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Errorf("%v, want %v", got, want)
			break
		}
	}
}
