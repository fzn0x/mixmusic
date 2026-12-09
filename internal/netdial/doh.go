package netdial

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

// A DoH is a DNS-over-HTTPS resolver (#661, RFC 8484) that the names of
// the connections resolve with, in place of the system's DNS.
type DoH struct {
	// Name is how the errors and the log name the resolver: "Cloudflare",
	// or a custom one's host.
	Name string
	// URL is the resolver's address, https://host/dns-query.
	URL string
	// Bootstrap are the addresses the resolver is reached at, which spares
	// the lookup of its own name: a preset's. With none, the host is
	// looked up through the system's DNS, unless it is an IP address.
	Bootstrap []netip.Addr
}

// doh is the resolver the connections that follow use; nil for the
// system's DNS.
var doh atomic.Pointer[resolver]

// SetDoH has the names of the connections that follow resolve with c; nil
// has the system's DNS resolve them. The answers kept stay while c is the
// resolver set already.
func SetDoH(c *DoH) {
	if c == nil {
		doh.Store(nil)
		return
	}
	if cur := doh.Load(); cur != nil && cur.cfg.Name == c.Name && cur.cfg.URL == c.URL && slices.Equal(cur.cfg.Bootstrap, c.Bootstrap) {
		return
	}
	doh.Store(newResolver(*c))
}

// CurrentDoH returns the resolver set, with ok false for the system's.
func CurrentDoH() (c DoH, ok bool) {
	if r := doh.Load(); r != nil {
		return r.cfg, true
	}
	return DoH{}, false
}

// A ResolverError is the failure of the DNS-over-HTTPS resolver chosen:
// the request fails, naming it, and doesn't fall back to the system's DNS
// (#661).
type ResolverError struct {
	// Resolver is the resolver's name, and Host the name it was asked.
	Resolver, Host string
	Err            error
}

func (e *ResolverError) Error() string {
	return fmt.Sprintf("the DNS-over-HTTPS resolver %s failed to look up %s: %v", e.Resolver, e.Host, e.Err)
}

func (e *ResolverError) Unwrap() error { return e.Err }

// Failed tells whether err is the failure of the DNS-over-HTTPS resolver.
func Failed(err error) (*ResolverError, bool) {
	var re *ResolverError
	if errors.As(err, &re) {
		return re, true
	}
	return nil, false
}

// proxies are the hosts of the proxies requests were sent through: the
// proxy's own name is the system's to look up, and the names it connects
// to are its own.
var proxies sync.Map

// NoteProxy records host as a proxy's, which the system's DNS resolves.
func NoteProxy(host string) {
	proxies.Store(strings.ToLower(strings.TrimSuffix(host, ".")), struct{}{})
}

// SystemDNS reports whether host keeps to the system's DNS even when a
// resolver is set: an IP address, a name only the local network knows (one
// label, or ending in .local, .lan, .home.arpa, .internal or .localhost),
// and a proxy's.
func SystemDNS(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if host == "" || net.ParseIP(host) != nil || !strings.Contains(host, ".") {
		return true
	}
	for _, suffix := range []string{".local", ".lan", ".home.arpa", ".internal", ".localhost"} {
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}
	_, proxy := proxies.Load(host)
	return proxy
}

const (
	// queryTimeout bounds one query, and maxAnswer the bytes read of one
	// answer.
	queryTimeout = 10 * time.Second
	maxAnswer    = 64 << 10
	// maxTTL is the longest an answer is kept, whatever its time to live,
	// and maxCached how many answers are kept.
	maxTTL    = time.Hour
	maxCached = 512
)

type cacheKey struct {
	host string
	typ  dnsmessage.Type
}

type cacheEntry struct {
	addrs   []netip.Addr
	expires time.Time
}

// A resolver is a DoH with the connections it makes and the answers it
// keeps for their time to live.
type resolver struct {
	cfg    DoH
	target *url.URL
	client *http.Client
	now    func() time.Time

	mu    sync.Mutex
	cache map[cacheKey]cacheEntry
}

func newResolver(c DoH) *resolver {
	r := &resolver{cfg: c, now: time.Now, cache: map[cacheKey]cacheEntry{}}
	r.target, _ = url.Parse(c.URL)
	r.client = &http.Client{
		Timeout: queryTimeout,
		Transport: &http.Transport{
			DialContext:         r.dial,
			ForceAttemptHTTP2:   true,
			MaxIdleConns:        2,
			IdleConnTimeout:     90 * time.Second,
			TLSHandshakeTimeout: 10 * time.Second,
		},
	}
	return r
}

// dial connects to the resolver: at its bootstrap addresses, for the host
// they belong to, else through the system's DNS. It never goes through a
// proxy, nor through the resolver itself.
func (r *resolver) dial(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	nd := &net.Dialer{Timeout: 10 * time.Second}
	if err != nil || len(r.cfg.Bootstrap) == 0 || r.target == nil || !strings.EqualFold(host, r.target.Hostname()) {
		return nd.DialContext(ctx, CurrentFamily().network(network, host), addr)
	}
	var usable []netip.Addr
	for _, a := range r.cfg.Bootstrap {
		if f := CurrentFamily(); f == Any || f == V4 && a.Is4() || f == V6 && a.Is6() {
			usable = append(usable, a)
		}
	}
	if len(usable) == 0 {
		usable = r.cfg.Bootstrap
	}
	return dialAddrs(ctx, nd, port, usable)
}

// lookup returns the addresses of host, of the families the network
// keeps to: A and AAAA queries, in turn from the cache or from the
// resolver. A name with no address is a *net.DNSError; a resolver that
// fails is a *ResolverError.
func (r *resolver) lookup(ctx context.Context, host string, fam Family) ([]netip.Addr, error) {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	var types []dnsmessage.Type
	switch fam {
	case V4:
		types = []dnsmessage.Type{dnsmessage.TypeA}
	case V6:
		types = []dnsmessage.Type{dnsmessage.TypeAAAA}
	default:
		types = []dnsmessage.Type{dnsmessage.TypeAAAA, dnsmessage.TypeA}
	}
	type result struct {
		addrs []netip.Addr
		err   error
	}
	results := make([]result, len(types))
	var wg sync.WaitGroup
	for i, t := range types {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i].addrs, results[i].err = r.resolve(ctx, host, t)
		}()
	}
	wg.Wait()
	var all []netip.Addr
	var failed error
	for _, res := range results {
		all = append(all, res.addrs...)
		if res.err != nil && failed == nil {
			failed = res.err
		}
	}
	if len(all) == 0 && failed != nil {
		return nil, &ResolverError{Resolver: r.cfg.Name, Host: host, Err: failed}
	}
	if len(all) == 0 {
		return nil, &net.DNSError{Err: "no such host", Name: host, Server: r.cfg.Name, IsNotFound: true}
	}
	return all, nil
}

// resolve returns the addresses of one type, kept for their time to live.
func (r *resolver) resolve(ctx context.Context, host string, typ dnsmessage.Type) ([]netip.Addr, error) {
	key := cacheKey{host, typ}
	r.mu.Lock()
	if e, ok := r.cache[key]; ok {
		if r.now().Before(e.expires) {
			r.mu.Unlock()
			return e.addrs, nil
		}
		delete(r.cache, key)
	}
	r.mu.Unlock()
	addrs, ttl, err := r.query(ctx, host, typ)
	if err != nil {
		return nil, err
	}
	if ttl > 0 {
		ttl = min(ttl, maxTTL)
		r.mu.Lock()
		if len(r.cache) >= maxCached {
			now := r.now()
			for k, e := range r.cache {
				if !now.Before(e.expires) {
					delete(r.cache, k)
				}
			}
			if len(r.cache) >= maxCached {
				clear(r.cache)
			}
		}
		r.cache[key] = cacheEntry{addrs, r.now().Add(ttl)}
		r.mu.Unlock()
	}
	return addrs, nil
}

// query asks the resolver for host's records of one type, as RFC 8484's GET:
// the message, with ID 0 and its recursion desired, in the dns parameter,
// base64url without padding. It returns the addresses, and how long to keep
// them: the least time to live of the answer's records, or for no address
// the negative caching time of the authority's SOA, else none.
func (r *resolver) query(ctx context.Context, host string, typ dnsmessage.Type) ([]netip.Addr, time.Duration, error) {
	if r.target == nil {
		return nil, 0, errors.New("not a resolver's address")
	}
	name, err := dnsmessage.NewName(host + ".")
	if err != nil {
		return nil, 0, err
	}
	q := dnsmessage.Message{
		Header:    dnsmessage.Header{RecursionDesired: true},
		Questions: []dnsmessage.Question{{Name: name, Type: typ, Class: dnsmessage.ClassINET}},
	}
	wire, err := q.Pack()
	if err != nil {
		return nil, 0, err
	}
	u := *r.target
	u.RawQuery = "dns=" + base64.RawURLEncoding.EncodeToString(wire)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Accept", "application/dns-message")
	res, err := r.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, 0, fmt.Errorf("answered HTTP %d", res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer))
	if err != nil {
		return nil, 0, err
	}
	return parseAnswer(body, name, typ)
}

// parseAnswer reads a resolver's answer to the question of name and typ.
func parseAnswer(body []byte, name dnsmessage.Name, typ dnsmessage.Type) ([]netip.Addr, time.Duration, error) {
	var p dnsmessage.Parser
	h, err := p.Start(body)
	if err != nil {
		return nil, 0, err
	}
	if !h.Response {
		return nil, 0, errors.New("answered with a query")
	}
	qs, err := p.AllQuestions()
	if err != nil {
		return nil, 0, err
	}
	if len(qs) != 1 || qs[0].Type != typ || !strings.EqualFold(qs[0].Name.String(), name.String()) {
		return nil, 0, errors.New("answered another question")
	}
	switch h.RCode {
	case dnsmessage.RCodeSuccess, dnsmessage.RCodeNameError:
	default:
		return nil, 0, fmt.Errorf("answered %s", h.RCode)
	}
	var addrs []netip.Addr
	ttl := time.Duration(-1)
	least := func(sec uint32) {
		if d := time.Duration(sec) * time.Second; ttl < 0 || d < ttl {
			ttl = d
		}
	}
	for {
		ah, err := p.AnswerHeader()
		if errors.Is(err, dnsmessage.ErrSectionDone) {
			break
		}
		if err != nil {
			return nil, 0, err
		}
		least(ah.TTL)
		switch {
		case ah.Type == dnsmessage.TypeA && typ == dnsmessage.TypeA:
			a, err := p.AResource()
			if err != nil {
				return nil, 0, err
			}
			addrs = append(addrs, netip.AddrFrom4(a.A))
		case ah.Type == dnsmessage.TypeAAAA && typ == dnsmessage.TypeAAAA:
			a, err := p.AAAAResource()
			if err != nil {
				return nil, 0, err
			}
			addrs = append(addrs, netip.AddrFrom16(a.AAAA))
		default:
			if err := p.SkipAnswer(); err != nil {
				return nil, 0, err
			}
		}
	}
	if len(addrs) > 0 {
		return addrs, ttl, nil
	}
	// No address: kept as long as the zone says, when it does.
	ttl = 0
	for {
		ah, err := p.AuthorityHeader()
		if err != nil {
			break
		}
		if ah.Type != dnsmessage.TypeSOA {
			if p.SkipAuthority() != nil {
				break
			}
			continue
		}
		soa, err := p.SOAResource()
		if err != nil {
			break
		}
		ttl = time.Duration(min(ah.TTL, soa.MinTTL)) * time.Second
		break
	}
	return nil, ttl, nil
}

// dialAddrs connects to port at addrs, the first to answer winning: it
// starts with an IPv6 address when there is one, takes the next at once
// when an attempt fails, and else after 250 ms, as RFC 8305 has it, so a
// broken version of IP costs a quarter of a second.
func dialAddrs(ctx context.Context, nd *net.Dialer, port string, addrs []netip.Addr) (net.Conn, error) {
	ordered := interleave(addrs)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	type result struct {
		conn net.Conn
		err  error
	}
	results := make(chan result, len(ordered))
	next, running := 0, 0
	start := func() {
		a := ordered[next]
		next++
		running++
		network := "tcp4"
		if a.Is6() {
			network = "tcp6"
		}
		go func() {
			c, err := nd.DialContext(ctx, network, net.JoinHostPort(a.String(), port))
			results <- result{c, err}
		}()
	}
	// drain closes the connections of the attempts still running.
	drain := func() {
		go func(n int) {
			for ; n > 0; n-- {
				if r := <-results; r.conn != nil {
					r.conn.Close()
				}
			}
		}(running)
	}
	start()
	timer := time.NewTimer(250 * time.Millisecond)
	defer timer.Stop()
	var first error
	for {
		select {
		case r := <-results:
			running--
			if r.err == nil {
				cancel()
				drain()
				return r.conn, nil
			}
			if first == nil {
				first = r.err
			}
			switch {
			case next < len(ordered):
				start()
				timer.Reset(250 * time.Millisecond)
			case running == 0:
				return nil, first
			}
		case <-timer.C:
			if next < len(ordered) {
				start()
				timer.Reset(250 * time.Millisecond)
			}
		case <-ctx.Done():
			drain()
			return nil, ctx.Err()
		}
	}
}

// interleave orders addrs as the attempts go: IPv6 first, then IPv4,
// alternating, each version in the order of the answer.
func interleave(addrs []netip.Addr) []netip.Addr {
	var v4, v6 []netip.Addr
	for _, a := range addrs {
		a = a.Unmap()
		if a.Is6() {
			v6 = append(v6, a)
		} else {
			v4 = append(v4, a)
		}
	}
	out := make([]netip.Addr, 0, len(addrs))
	for len(v4)+len(v6) > 0 {
		if len(v6) > 0 {
			out, v6 = append(out, v6[0]), v6[1:]
		}
		if len(v4) > 0 {
			out, v4 = append(out, v4[0]), v4[1:]
		}
	}
	return out
}
