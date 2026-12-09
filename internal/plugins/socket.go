package plugins

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strconv"
	"sync"
	"time"

	"github.com/grafana/sobek"
)

const (
	// maxSockets bounds the sockets a plugin keeps open at once.
	maxSockets = 8
	// socketWait bounds how long a read, a write or a connection waits on
	// the other end.
	socketWait = 10 * time.Second
	// socketRead bounds the bytes a read asks for.
	socketRead = 1 << 20
)

// loopbackHost returns the address a plugin's socket dials for host, and
// whether host is this computer's own: "localhost", 127.0.0.1 or ::1. A
// plugin reaches the apps on this computer that way, not the network.
func loopbackHost(host string) (string, bool) {
	if host == "localhost" {
		return "127.0.0.1", true
	}
	ip, err := netip.ParseAddr(host)
	return host, err == nil && ip.IsLoopback()
}

// socket is a TCP connection a plugin opened to an app on this computer.
type socket struct {
	pl   *plugin
	conn net.Conn
	once sync.Once
	stop func() bool
}

// close ends the connection, and gives its place back.
func (s *socket) close() {
	s.once.Do(func() {
		s.stop()
		s.conn.Close()
		s.pl.sockets.Add(-1)
	})
}

// connect opens a TCP connection to port of host, which must be this
// computer. It closes as the plugin stops.
func (pl *plugin) connect(ctx context.Context, host string, port int) (*socket, error) {
	addr, ok := loopbackHost(host)
	if !ok {
		return nil, fmt.Errorf("sockets reach this computer only: %q is not localhost, 127.0.0.1 or ::1", host)
	}
	if port < 1 || port > 65535 {
		return nil, fmt.Errorf("port %d is not between 1 and 65535", port)
	}
	if pl.sockets.Add(1) > maxSockets {
		pl.sockets.Add(-1)
		return nil, fmt.Errorf("a plugin keeps %d sockets open at most", maxSockets)
	}
	d := net.Dialer{Timeout: socketWait}
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(addr, strconv.Itoa(port)))
	if err != nil {
		pl.sockets.Add(-1)
		return nil, err
	}
	s := &socket{pl: pl, conn: conn}
	s.stop = context.AfterFunc(pl.ctx, s.close)
	return s, nil
}

// object is the socket as JavaScript sees it: write, read and close.
func (s *socket) object() sobek.Value {
	pl := s.pl
	vm := pl.vm
	o := vm.NewObject()
	o.Set("write", func(v sobek.Value) sobek.Value {
		var data []byte
		switch x := v.Export().(type) {
		case string:
			data = []byte(x)
		case []byte:
			data = append([]byte(nil), x...)
		default:
			panic(vm.NewTypeError("a socket writes a string or a Uint8Array"))
		}
		return pl.async(func(context.Context) (any, error) {
			s.conn.SetWriteDeadline(time.Now().Add(socketWait))
			_, err := s.conn.Write(data)
			return none{}, err
		})
	})
	o.Set("read", func(n int) sobek.Value {
		if n < 1 || n > socketRead {
			panic(vm.NewTypeError(fmt.Sprintf("a read takes 1 to %d bytes", socketRead)))
		}
		return pl.async(func(context.Context) (any, error) {
			s.conn.SetReadDeadline(time.Now().Add(socketWait))
			buf := make([]byte, n)
			if _, err := io.ReadFull(s.conn, buf); err != nil {
				if errors.Is(err, io.ErrUnexpectedEOF) {
					err = io.EOF
				}
				return nil, err
			}
			return buf, nil
		}, func(v any) sobek.Value { return vm.ToValue(vm.NewArrayBuffer(v.([]byte))) })
	})
	o.Set("close", func() { s.close() })
	return o
}
