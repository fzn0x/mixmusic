package soloist

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// wsServer is a WebSocket server of a test, standing in for Soloist's: each
// connection runs serve, with the frames the client sent and a way to send
// its own.
type wsServer struct {
	*httptest.Server
}

// wsPeer is a connection's server side.
type wsPeer struct {
	c net.Conn
	r *bufio.Reader
}

// newWSServer serves a WebSocket whose connections serve runs on; accept, if
// set, answers the handshake in place of the right answer.
func newWSServer(t *testing.T, accepted func(key string) string, serve func(p *wsPeer)) *wsServer {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Upgrade") != "websocket" || r.Header.Get("Sec-WebSocket-Version") != "13" {
			http.Error(w, "not a websocket", http.StatusBadRequest)
			return
		}
		c, rw, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer c.Close()
		answer := accept(r.Header.Get("Sec-WebSocket-Key"))
		if accepted != nil {
			answer = accepted(r.Header.Get("Sec-WebSocket-Key"))
		}
		io.WriteString(c, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: "+answer+"\r\n\r\n")
		serve(&wsPeer{c: c, r: rw.Reader})
	}))
	t.Cleanup(srv.Close)
	return &wsServer{srv}
}

func (s *wsServer) addr() string { return strings.TrimPrefix(s.URL, "http://") }

// send sends a frame, unmasked as a server's are.
func (p *wsPeer) send(fin bool, op byte, payload []byte) error {
	b0 := op
	if fin {
		b0 |= 0x80
	}
	head := []byte{b0}
	switch n := len(payload); {
	case n < 126:
		head = append(head, byte(n))
	case n <= 0xFFFF:
		head = append(head, 126)
		head = binary.BigEndian.AppendUint16(head, uint16(n))
	default:
		head = append(head, 127)
		head = binary.BigEndian.AppendUint64(head, uint64(n))
	}
	_, err := p.c.Write(append(head, payload...))
	return err
}

// read reads a client's frame, which must be masked.
func (p *wsPeer) read() (op byte, payload []byte, err error) {
	var head [2]byte
	if _, err = io.ReadFull(p.r, head[:]); err != nil {
		return
	}
	if head[1]&0x80 == 0 {
		return 0, nil, errors.New("the client's frame isn't masked")
	}
	op = head[0] & 0x0F
	n := uint64(head[1] & 0x7F)
	switch n {
	case 126:
		var b [2]byte
		io.ReadFull(p.r, b[:])
		n = uint64(binary.BigEndian.Uint16(b[:]))
	case 127:
		var b [8]byte
		io.ReadFull(p.r, b[:])
		n = binary.BigEndian.Uint64(b[:])
	}
	var mask [4]byte
	io.ReadFull(p.r, mask[:])
	payload = make([]byte, n)
	if _, err = io.ReadFull(p.r, payload); err != nil {
		return
	}
	for i := range payload {
		payload[i] ^= mask[i%4]
	}
	return op, payload, nil
}

func dialed(t *testing.T, s *wsServer) *Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := Dial(ctx, s.addr())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

// TestWSMessages sends and reads text messages of each length a frame's
// header tells in its own way, a message in fragments, and answers a ping
// between them.
func TestWSMessages(t *testing.T) {
	long := bytes.Repeat([]byte("x"), 70000)
	mid := bytes.Repeat([]byte("y"), 300)
	got := make(chan string, 4)
	s := newWSServer(t, nil, func(p *wsPeer) {
		for range 3 {
			op, payload, err := p.read()
			if err != nil || op != opText {
				got <- "bad frame"
				return
			}
			got <- string(payload)
		}
		p.send(true, opText, []byte(`{"type":"auth_state"}`))
		p.send(true, opText, mid)
		p.send(true, opText, long)
		p.send(true, opPing, []byte("hi"))
		p.send(false, opText, []byte("frag"))
		p.send(false, opContinue, []byte("men"))
		p.send(true, opContinue, []byte("ted"))
		if op, payload, err := p.read(); err != nil || op != opPong || string(payload) != "hi" {
			got <- "no pong"
			return
		}
		got <- "pong"
		p.read() // the close
	})
	c := dialed(t, s)
	for _, m := range [][]byte{[]byte(`{"type":"command","command":"get_state"}`), mid, long} {
		if err := c.Write(m); err != nil {
			t.Fatal(err)
		}
		if g := <-got; g != string(m) {
			t.Fatalf("the server got %d bytes, not the %d sent", len(g), len(m))
		}
	}
	for _, want := range [][]byte{[]byte(`{"type":"auth_state"}`), mid, long, []byte("fragmented")} {
		m, err := c.Read()
		if err != nil || !bytes.Equal(m, want) {
			t.Fatalf("read %d bytes, %v; want %d", len(m), err, len(want))
		}
	}
	if g := <-got; g != "pong" {
		t.Errorf("the ping: %s", g)
	}
}

// TestWSClose ends a Read as the server closes, and as Close does.
func TestWSClose(t *testing.T) {
	s := newWSServer(t, nil, func(p *wsPeer) {
		p.send(true, opClose, []byte{0x03, 0xE8})
		if op, _, err := p.read(); err != nil || op != opClose {
			t.Errorf("the client didn't answer the close: %d, %v", op, err)
		}
	})
	c := dialed(t, s)
	if _, err := c.Read(); !errors.Is(err, ErrClosed) {
		t.Errorf("closed by the server: %v", err)
	}

	held := newWSServer(t, nil, func(p *wsPeer) { p.read() })
	c = dialed(t, held)
	done := make(chan error, 1)
	go func() {
		_, err := c.Read()
		done <- err
	}()
	time.Sleep(50 * time.Millisecond)
	c.Close()
	select {
	case err := <-done:
		if !errors.Is(err, ErrClosed) {
			t.Errorf("closed here: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Close didn't end the Read")
	}
}

// TestWSRefused fails to connect to a server that isn't Soloist's
// WebSocket: one whose handshake answers another key, one that isn't a
// WebSocket, and none at all.
func TestWSRefused(t *testing.T) {
	wrong := newWSServer(t, func(string) string { return "wrong" }, func(p *wsPeer) {})
	plain := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(plain.Close)
	gone := httptest.NewServer(http.NotFoundHandler())
	goneAddr := strings.TrimPrefix(gone.URL, "http://")
	gone.Close()
	for name, addr := range map[string]string{"another key": wrong.addr(), "no websocket": strings.TrimPrefix(plain.URL, "http://"), "nobody": goneAddr} {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if c, err := Dial(ctx, addr); err == nil {
			c.Close()
			t.Errorf("%s: connected", name)
		}
		cancel()
	}
	// A server that never answers the handshake: the context ends the wait.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		if c, err := l.Accept(); err == nil {
			defer c.Close()
			time.Sleep(3 * time.Second)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := Dial(ctx, l.Addr().String()); err == nil || time.Since(start) > 2*time.Second {
		t.Errorf("a silent server: %v after %v", err, time.Since(start))
	}
}
