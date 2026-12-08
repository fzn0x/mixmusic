package netdial

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// A SOCKS4 is a SOCKS4 or SOCKS4a proxy, whose tunnels the dials to its
// address open. Go's transport speaks SOCKS5 alone: it is given the proxy
// as a SOCKS5 proxy's address, and the connection the dial returns
// answers it as a SOCKS5 proxy would.
type SOCKS4 struct {
	// Addr is the proxy's host and port, as the transport dials them.
	Addr string
	// Names has the proxy resolve the names it connects to, as SOCKS4a
	// does. Without it, they resolve here, to an IPv4 address, the only
	// kind SOCKS4 takes.
	Names bool
	// User is the user ID the proxy is given, "" for none.
	User string
}

// socks4 is the SOCKS4 proxy set; nil for none.
var socks4 atomic.Pointer[SOCKS4]

// SetSOCKS4 has the dials to p's address open p's tunnels, in place of
// the proxy set before; nil sets none.
func SetSOCKS4(p *SOCKS4) {
	if p != nil {
		p = &SOCKS4{Addr: strings.ToLower(p.Addr), Names: p.Names, User: p.User}
	}
	socks4.Store(p)
}

// socks4Of returns the SOCKS4 proxy at addr, nil when it isn't the one
// set.
func socks4Of(addr string) *SOCKS4 {
	p := socks4.Load()
	if p == nil || !strings.EqualFold(p.Addr, addr) {
		return nil
	}
	return p
}

// The SOCKS4 proxy's refusals of a tunnel, as its reply's code tells.
var (
	// ErrRefused is code 91: it couldn't, or wouldn't, connect.
	ErrRefused = errors.New("the SOCKS4 proxy refused the connection")
	// ErrUserID is codes 92 and 93: identd, which it asks who the user
	// is, didn't answer, or didn't name the user ID it was given.
	ErrUserID = errors.New("the SOCKS4 proxy refused the user ID")
)

// The steps of a bridge: the transport's greeting, its request, and the
// tunnel.
const (
	stepGreeting = iota
	stepRequest
	stepOpen
)

// bridge is a connection to a SOCKS4 proxy that answers Go's transport as
// a SOCKS5 proxy would until the tunnel opens. It takes the transport's
// greeting, and asks for no sign-in; it takes the address of its request,
// asks the SOCKS4 proxy for a tunnel there, and answers that it opened,
// or why not, as the error of the write. From then on it is the tunnel.
type bridge struct {
	net.Conn
	// ctx is the dial's, which the transport's handshake keeps: the
	// lookup of a name for SOCKS4 ends with it.
	ctx   context.Context
	proxy SOCKS4

	mu      sync.Mutex
	step    int
	written []byte // what the transport wrote of the handshake, not yet taken
	reply   []byte // what it reads next of the handshake
}

func newBridge(ctx context.Context, conn net.Conn, p SOCKS4) *bridge {
	return &bridge{Conn: conn, ctx: ctx, proxy: p}
}

// errHandshake is a SOCKS5 handshake the bridge doesn't take: the
// transport's is always one it does.
var errHandshake = errors.New("netdial: not the SOCKS5 handshake of Go's transport")

func (b *bridge) Write(p []byte) (int, error) {
	b.mu.Lock()
	if b.step == stepOpen {
		b.mu.Unlock()
		return b.Conn.Write(p)
	}
	defer b.mu.Unlock()
	b.written = append(b.written, p...)
	if err := b.advance(); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (b *bridge) Read(p []byte) (int, error) {
	b.mu.Lock()
	if len(b.reply) > 0 {
		n := copy(p, b.reply)
		b.reply = b.reply[n:]
		b.mu.Unlock()
		return n, nil
	}
	open := b.step == stepOpen
	b.mu.Unlock()
	if !open {
		return 0, errHandshake
	}
	return b.Conn.Read(p)
}

// advance takes what the transport wrote, a step at a time, once a step
// is whole: RFC 1928's greeting, VER NMETHODS METHODS, then its request,
// VER CMD RSV ATYP DST.ADDR DST.PORT.
func (b *bridge) advance() error {
	for {
		w := b.written
		switch b.step {
		case stepGreeting:
			if len(w) < 2 || len(w) < 2+int(w[1]) {
				return nil
			}
			if w[0] != 5 || !slices.Contains(w[2:2+int(w[1])], 0) {
				return errHandshake
			}
			b.written = w[2+int(w[1]):]
			b.reply = append(b.reply, 5, 0) // no sign-in
			b.step = stepRequest
		case stepRequest:
			host, port, n, err := socks5Request(w)
			if err != nil || n == 0 {
				return err
			}
			b.written = w[n:]
			if err := b.open(host, port); err != nil {
				return err
			}
			// Succeeded, bound to 0.0.0.0:0, which the transport doesn't
			// read.
			b.reply = append(b.reply, 5, 0, 0, 1, 0, 0, 0, 0, 0, 0)
			b.step = stepOpen
			if len(b.written) > 0 {
				_, err := b.Conn.Write(b.written)
				b.written = nil
				return err
			}
			return nil
		default:
			return nil
		}
	}
}

// socks5Request reads a SOCKS5 CONNECT request: the host and port it asks
// for, and its length; 0 while it isn't whole.
func socks5Request(w []byte) (host string, port, n int, err error) {
	if len(w) < 5 {
		return "", 0, 0, nil
	}
	if w[0] != 5 || w[1] != 1 {
		return "", 0, 0, errHandshake
	}
	switch w[3] {
	case 1:
		n = 4 + net.IPv4len
	case 4:
		n = 4 + net.IPv6len
	case 3:
		n = 5 + int(w[4])
	default:
		return "", 0, 0, errHandshake
	}
	if len(w) < n+2 {
		return "", 0, 0, nil
	}
	switch w[3] {
	case 3:
		host = string(w[5:n])
	default:
		host = net.IP(w[4:n]).String()
	}
	return host, int(w[n])<<8 | int(w[n+1]), n + 2, nil
}

// open asks the SOCKS4 proxy for a tunnel to host and port (SOCKS4 and its
// 4A extension, by Ying-Da Lee): VN CD DSTPORT DSTIP USERID NUL, with the
// name after for SOCKS4a. It answers VN CD DSTPORT DSTIP, 90 for granted.
func (b *bridge) open(host string, port int) error {
	ip := net.ParseIP(host)
	var name string
	switch {
	case ip != nil && ip.To4() == nil:
		return fmt.Errorf("netdial: a SOCKS4 proxy can't connect to the IPv6 address %s", host)
	case ip != nil:
		ip = ip.To4()
	case b.proxy.Names:
		ip, name = net.IPv4(0, 0, 0, 1).To4(), host
	default:
		ips, err := lookupIP(b.ctx, "ip4", host)
		if err != nil {
			return err
		}
		if len(ips) == 0 {
			return &net.DNSError{Err: "no IPv4 address", Name: host, IsNotFound: true}
		}
		ip = ips[0].To4()
	}
	req := []byte{4, 1, byte(port >> 8), byte(port)}
	req = append(req, ip...)
	req = append(append(req, b.proxy.User...), 0)
	if name != "" {
		req = append(append(req, name...), 0)
	}
	if _, err := b.Conn.Write(req); err != nil {
		return err
	}
	var res [8]byte
	if _, err := io.ReadFull(b.Conn, res[:]); err != nil {
		return err
	}
	if res[0] != 0 && res[0] != 4 {
		return fmt.Errorf("netdial: %s answered as no SOCKS4 proxy does (version %d)", b.proxy.Addr, res[0])
	}
	switch res[1] {
	case 90:
		return nil
	case 92, 93:
		return ErrUserID
	case 91:
		return ErrRefused
	}
	return fmt.Errorf("%w: code %s", ErrRefused, strconv.Itoa(int(res[1])))
}
