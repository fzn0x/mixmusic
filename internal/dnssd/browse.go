package dnssd

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"
)

// mdnsGroup is the address of mDNS's IPv4 group and port.
var mdnsGroup = &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353}

// An Instance is an instance of a service, found on the network: its name,
// as "Desktop", the address of its host and its port, and the keys and
// values of its TXT record, whose keys are lowercased. Others are the other
// addresses its host's answers told, as a host answers a question with its
// address on the network it came on, one of a VPN's too: Host is the one
// of this computer's networks, when one is.
type Instance struct {
	Name   string
	Host   string
	Port   int
	Text   map[string]string
	Others []string
}

// Addr is the instance's host and port, for net.Dial.
func (i Instance) Addr() string { return net.JoinHostPort(i.Host, strconv.Itoa(i.Port)) }

// BrowseOptions configure Browse. Their zero value asks the network.
type BrowseOptions struct {
	// Wait is how long Browse waits for answers: a second when 0.
	Wait time.Duration
	// To, when set, is where the questions go, host:port, in place of
	// mDNS's group on each of the computer's networks: a test's responder.
	To string
	// From, when set, is the address Browse asks from, as
	// "127.0.0.1:0": a test's, which mustn't reach the network. Any
	// address, and a port of the system's choice, when empty.
	From string
}

// Browse finds the instances of service, as "_mixmusic._tcp.local.": it
// asks for them by mDNS, and gathers what they answer for opts.Wait, sorted
// by name.
//
// It asks as a one-shot querier does (RFC 6762, 6.7), from a port of its
// own rather than mDNS's, so that the responders answer it alone, and
// directly: it listens on no port anyone else sends to.
func Browse(ctx context.Context, service string, opts BrowseOptions) ([]Instance, error) {
	service = strings.ToLower(service)
	wait := opts.Wait
	if wait <= 0 {
		wait = time.Second
	}
	from := &net.UDPAddr{}
	if opts.From != "" {
		a, err := net.ResolveUDPAddr("udp4", opts.From)
		if err != nil {
			return nil, err
		}
		from = a
	}
	conn, err := net.ListenUDP("udp4", from)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()

	id := queryID()
	send := func(qs []question) error {
		q, err := appendQuery(nil, id, qs)
		if err != nil {
			return err
		}
		if opts.To != "" {
			to, err := net.ResolveUDPAddr("udp4", opts.To)
			if err != nil {
				return err
			}
			_, err = conn.WriteToUDP(q, to)
			return err
		}
		return sendToGroup(conn, q)
	}
	if err := send([]question{{name: service, qtype: typePTR}}); err != nil {
		return nil, err
	}
	found := newFindings(service)
	conn.SetReadDeadline(time.Now().Add(wait))
	buf := make([]byte, 9000)
	for {
		n, addr, err := conn.ReadFromUDP(buf)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				break
			}
			return nil, err
		}
		found.read(buf[:n], addr.IP)
		// A responder may answer the first question alone: what its
		// answer left out is asked for at once, while the wait lasts,
		// however late it answered (#1208).
		if qs := found.missing(); len(qs) > 0 {
			_ = send(qs)
		}
	}
	return found.instances(ownNets()), nil
}

// queryID returns an ID for a query, which a one-shot querier's answers
// repeat.
func queryID() uint16 {
	var b [2]byte
	_, _ = rand.Read(b[:])
	return binary.BigEndian.Uint16(b[:])
}

// sendToGroup sends q to mDNS's group on each network of the computer that
// takes multicast, or, where it finds none, as the system routes it.
func sendToGroup(conn *net.UDPConn, q []byte) error { return SendToGroup(conn, q, mdnsGroup) }

// SendToGroup sends b to the multicast group on each network of the
// computer that takes multicast, or, where it finds none, as the system
// routes it: SSDP's searches go so too.
func SendToGroup(conn *net.UDPConn, b []byte, group *net.UDPAddr) error {
	sent := false
	var last error
	for _, n := range multicastNetworks() {
		if err := setMulticastInterface(conn, n.ip); err != nil {
			last = err
			continue
		}
		if _, err := conn.WriteToUDP(b, group); err != nil {
			last = err
			continue
		}
		sent = true
	}
	if sent {
		return nil
	}
	if _, err := conn.WriteToUDP(b, group); err != nil {
		if last != nil {
			return last
		}
		return err
	}
	return nil
}

// network is a network of the computer that takes multicast: its
// interface, and the computer's IPv4 address on it, with its mask.
type network struct {
	ifi net.Interface
	ip  net.IP
	net *net.IPNet
}

// multicastNetworks returns the computer's networks that are up and take
// multicast, but loopback, each with its first IPv4 address.
func multicastNetworks() []network {
	ifaces, _ := net.Interfaces()
	var out []network
	for _, ifi := range ifaces {
		if ifi.Flags&net.FlagUp == 0 || ifi.Flags&net.FlagMulticast == 0 || ifi.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := ifi.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok {
				if ip := n.IP.To4(); ip != nil && !ip.IsLinkLocalUnicast() {
					out = append(out, network{ifi: ifi, ip: ip, net: n})
					break
				}
			}
		}
	}
	return out
}

// findings gather what the answers of a browse tell, by the names of the
// records: the instances of the service, where each is and what it says of
// itself, and the addresses of the hosts.
type findings struct {
	service string
	// names are the instances' names, lowercased, in the order found, and
	// shown the same with the case they were given.
	names []string
	shown map[string]string
	srv   map[string]record
	txt   map[string][]string
	hosts map[string][]net.IP
	// from is the address each instance's answer came from, which is the
	// host's own when no record tells its address.
	from map[string]net.IP
	// asked are the questions asked of the instances found in part.
	asked map[question]bool
}

func newFindings(service string) *findings {
	return &findings{service: service, shown: map[string]string{}, srv: map[string]record{},
		txt: map[string][]string{}, hosts: map[string][]net.IP{}, from: map[string]net.IP{}, asked: map[question]bool{}}
}

// read takes in an answer from the address from: a responder may put its
// records among the answers or beside them. What it can't read it leaves
// out.
func (f *findings) read(msg []byte, from net.IP) {
	m, err := parse(msg)
	if err != nil || !m.response {
		return
	}
	for _, r := range m.records {
		name := r.name
		switch r.rtype {
		case typePTR:
			if name != f.service {
				continue
			}
			name = strings.ToLower(r.target)
			if !slices.Contains(f.names, name) {
				f.names = append(f.names, name)
				f.shown[name] = firstLabel(r.target)
			}
		case typeSRV:
			f.srv[name] = r
		case typeTXT:
			f.txt[name] = r.txt
		case typeA:
			// Each answer may tell another address of the host, as on
			// each network it was asked on: none goes in place of another,
			// and maxHostAddrs are kept at most, as anyone on the network
			// may answer for the host's name.
			if len(f.hosts[name]) < maxHostAddrs && !slices.ContainsFunc(f.hosts[name], r.ip.Equal) {
				f.hosts[name] = append(f.hosts[name], r.ip)
			}
			continue
		}
		if f.from[name] == nil {
			f.from[name] = from
		}
	}
}

// missing returns the questions that would tell the rest of the instances
// found in part, each asked once: where they are, and what they say of
// themselves. The address of an instance's host is asked once its SRV
// record has named the host.
func (f *findings) missing() []question {
	var qs []question
	ask := func(q question) {
		if !f.asked[q] {
			f.asked[q] = true
			qs = append(qs, q)
		}
	}
	for _, name := range f.names {
		srv, ok := f.srv[name]
		if !ok {
			ask(question{name: name, qtype: typeSRV})
		}
		if _, ok := f.txt[name]; !ok {
			ask(question{name: name, qtype: typeTXT})
		}
		if ok && len(f.hosts[srv.target]) == 0 {
			ask(question{name: srv.target, qtype: typeA})
		}
	}
	return qs
}

// instances returns the instances found whole, each where its service is,
// of this computer's networks nets first (nearestFirst), sorted by name.
func (f *findings) instances(nets []*net.IPNet) []Instance {
	var out []Instance
	for _, name := range f.names {
		srv, ok := f.srv[name]
		if !ok {
			continue
		}
		hosts := nearestFirst(f.hosts[srv.target], nets)
		if len(hosts) == 0 && f.from[name] != nil {
			hosts = []net.IP{f.from[name]}
		}
		if len(hosts) == 0 {
			continue
		}
		in := Instance{Name: f.shown[name], Host: hosts[0].String(), Port: int(srv.port), Text: txtValues(f.txt[name])}
		for _, h := range hosts[1:] {
			in.Others = append(in.Others, h.String())
		}
		out = append(out, in)
	}
	slices.SortFunc(out, func(a, b Instance) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out
}

// maxHostAddrs bounds the addresses of a host a browse keeps: one of each
// network it was asked on, of a few.
const maxHostAddrs = 8

// sharedNet is the range providers share among their customers (RFC 6598),
// which VPNs such as Tailscale give their computers too.
var sharedNet = &net.IPNet{IP: net.IPv4(100, 64, 0, 0).To4(), Mask: net.CIDRMask(10, 32)}

// nearestFirst is ips with those of nets first, networks of this computer
// that others are on, as against a VPN's interface of its one address,
// and of those, the providers' shared range, a VPN's too, last: the
// network this computer reaches the host on directly comes first. The
// others stay in the order they came.
func nearestFirst(ips []net.IP, nets []*net.IPNet) []net.IP {
	rank := func(ip net.IP) int {
		for _, n := range nets {
			if ones, bits := n.Mask.Size(); ones < bits && n.Contains(ip) {
				if sharedNet.Contains(ip) {
					return 1
				}
				return 0
			}
		}
		return 2
	}
	out := slices.Clone(ips)
	slices.SortStableFunc(out, func(a, b net.IP) int { return rank(a) - rank(b) })
	return out
}

// ownNets are the networks of this computer that take multicast, which
// Browse asks on.
func ownNets() []*net.IPNet {
	var out []*net.IPNet
	for _, n := range multicastNetworks() {
		out = append(out, n.net)
	}
	return out
}

// txtValues reads the key=value strings of a TXT record; keys are told
// apart without their case, and the first of a key counts (RFC 6763, 6.4).
func txtValues(txt []string) map[string]string {
	out := map[string]string{}
	for _, s := range txt {
		k, v, _ := strings.Cut(s, "=")
		k = strings.ToLower(k)
		if _, ok := out[k]; !ok && k != "" {
			out[k] = v
		}
	}
	return out
}
