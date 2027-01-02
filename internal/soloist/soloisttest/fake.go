// Package soloisttest is a Spotify Soloist of tests (#1629): a WebSocket
// server that speaks Soloist's local API as its reference shows it, greets
// each connection, answers commands as a test says, and sends events when
// the test does.
package soloisttest

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// Events as Soloist sends them.
const (
	SignedOut = `{"type":"auth_state","logged_in":false,"is_active":false,"device_name":"MixMusic"}`
	SignedIn  = `{"type":"auth_state","logged_in":true,"is_active":true,"device_name":"MixMusic"}`
)

// Fake is a Soloist of a test.
type Fake struct {
	// Addr is where it listens, as Session.Addr is.
	Addr string

	mu       sync.Mutex
	hello    []string
	answer   func(cmd map[string]any) []string
	peers    []net.Conn
	commands []map[string]any
	wmu      sync.Mutex
}

// New starts a Fake that greets each connection with hello, and answers each
// command with what answer returns: nil answer takes each with its
// command_result.
func New(t testing.TB, hello []string, answer func(cmd map[string]any) []string) *Fake {
	t.Helper()
	f := &Fake{hello: hello, answer: answer}
	srv := httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(srv.Close)
	t.Cleanup(f.closeAll)
	f.Addr = strings.TrimPrefix(srv.URL, "http://")
	return f
}

// Commands are the commands it got, in their order.
func (f *Fake) Commands() []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]map[string]any(nil), f.commands...)
}

// Names are the names of the commands it got.
func (f *Fake) Names() []string {
	var out []string
	for _, c := range f.Commands() {
		out = append(out, c["command"].(string))
	}
	return out
}

// Send sends msg, an event, to every connection.
func (f *Fake) Send(msg string) {
	f.mu.Lock()
	peers := append([]net.Conn(nil), f.peers...)
	f.mu.Unlock()
	for _, c := range peers {
		f.write(c, msg)
	}
}

// Drop ends every connection, as Soloist ending does.
func (f *Fake) Drop() { f.closeAll() }

func (f *Fake) closeAll() {
	f.mu.Lock()
	peers := f.peers
	f.peers = nil
	f.mu.Unlock()
	for _, c := range peers {
		c.Close()
	}
}

func (f *Fake) serve(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Upgrade") != "websocket" {
		http.Error(w, "not a websocket", http.StatusBadRequest)
		return
	}
	c, rw, err := w.(http.Hijacker).Hijack()
	if err != nil {
		return
	}
	defer c.Close()
	sum := sha1.Sum([]byte(r.Header.Get("Sec-WebSocket-Key") + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	io.WriteString(c, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: "+base64.StdEncoding.EncodeToString(sum[:])+"\r\n\r\n")
	f.mu.Lock()
	f.peers = append(f.peers, c)
	hello := f.hello
	f.mu.Unlock()
	for _, m := range hello {
		f.write(c, m)
	}
	for {
		op, payload, err := read(rw.Reader)
		if err != nil || op == 0x8 {
			return
		}
		var cmd map[string]any
		if json.Unmarshal(payload, &cmd) != nil {
			f.write(c, `{"type":"error","message":"malformed JSON"}`)
			continue
		}
		f.mu.Lock()
		f.commands = append(f.commands, cmd)
		answer := f.answer
		f.mu.Unlock()
		var out []string
		if answer != nil {
			out = answer(cmd)
		} else {
			out = []string{Result(cmd["command"].(string))}
		}
		for _, m := range out {
			f.write(c, m)
		}
	}
}

// Result is the command_result of the command name.
func Result(name string) string { return `{"type":"command_result","command":"` + name + `"}` }

// write sends a text frame, unmasked as a server's are.
func (f *Fake) write(c net.Conn, msg string) {
	f.wmu.Lock()
	defer f.wmu.Unlock()
	head := []byte{0x81}
	switch n := len(msg); {
	case n < 126:
		head = append(head, byte(n))
	case n <= 0xFFFF:
		head = append(head, 126)
		head = binary.BigEndian.AppendUint16(head, uint16(n))
	default:
		head = append(head, 127)
		head = binary.BigEndian.AppendUint64(head, uint64(n))
	}
	c.Write(append(head, msg...))
}

// read reads a client's masked frame.
func read(r *bufio.Reader) (op byte, payload []byte, err error) {
	var head [2]byte
	if _, err = io.ReadFull(r, head[:]); err != nil {
		return
	}
	op = head[0] & 0x0F
	n := uint64(head[1] & 0x7F)
	switch n {
	case 126:
		var b [2]byte
		io.ReadFull(r, b[:])
		n = uint64(binary.BigEndian.Uint16(b[:]))
	case 127:
		var b [8]byte
		io.ReadFull(r, b[:])
		n = binary.BigEndian.Uint64(b[:])
	}
	var mask [4]byte
	if head[1]&0x80 != 0 {
		io.ReadFull(r, mask[:])
	}
	payload = make([]byte, n)
	if _, err = io.ReadFull(r, payload); err != nil {
		return
	}
	for i := range payload {
		payload[i] ^= mask[i%4]
	}
	return op, payload, nil
}
