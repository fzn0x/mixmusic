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

// permit has the user say, the first time, whether the plugin may connect
// to port of this computer: it waits for the answer while the question is
// open, until the call's own minute is up, and keeps it for the plugin and
// the port, until the user takes it back in Settings. A plugin that was
// refused fails at once, with an error that starts "not allowed". With no
// window to ask in, nothing is allowed, and nothing kept.
func (pl *plugin) permit(ctx context.Context, port int) error {
	addons := pl.h.a.Services().Addons
	refused := fmt.Errorf("not allowed: the user doesn't let %s connect to port %d of this computer", pl.name, port)
	if allowed, answered := addons.PluginPort(pl.id, port); answered {
		if allowed {
			return nil
		}
		return refused
	}
	// One question at a time: a plugin that asks again for the port waits
	// for this answer, and finds it kept.
	pl.h.asking.Lock()
	defer pl.h.asking.Unlock()
	if allowed, answered := addons.PluginPort(pl.id, port); answered {
		if allowed {
			return nil
		}
		return refused
	}
	pl.h.mu.Lock()
	asker, _ := pl.h.ui.(PortAsker)
	pl.h.mu.Unlock()
	if asker == nil {
		return errors.New("not allowed: there is no window to ask the user in")
	}
	allowed, answered := asker.AskPort(ctx, pl.id, pl.name, port)
	if !answered {
		return errors.New("the user didn't answer the question about the port in time")
	}
	if err := addons.SetPluginPort(pl.id, port, allowed); err != nil {
		return err
	}
	if !allowed {
		return refused
	}
	return nil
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
	if err := pl.permit(ctx, port); err != nil {
		return nil, err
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
