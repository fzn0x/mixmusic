package soloist

// A WebSocket client of Soloist's local API (#1629), which Soloist serves on
// the loopback address it was started with: the least of RFC 6455 that its
// JSON text messages need. It opens with the handshake, masks what it sends
// as a client must, puts a message's fragments together, answers pings and
// answers a close. A module for it would change the vendored modules the
// Nix and Flatpak builds pin, for a server on this computer that speaks only
// this.

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// wsGUID is what RFC 6455 joins to a handshake's key to answer it.
const wsGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

// maxMessage bounds a message from Soloist, which sends a few kilobytes.
const maxMessage = 8 << 20

// The opcodes of RFC 6455's frames.
const (
	opContinue = 0x0
	opText     = 0x1
	opBinary   = 0x2
	opClose    = 0x8
	opPing     = 0x9
	opPong     = 0xA
)

// ErrClosed is what Read returns once the connection closed.
var ErrClosed = errors.New("soloist: the connection closed")

// Conn is a WebSocket connection to Soloist. Read is for one goroutine;
// Write and Close may be called from any.
type Conn struct {
	c     net.Conn
	r     *bufio.Reader
	wmu   sync.Mutex
	close sync.Once
}

// Dial opens a WebSocket connection to Soloist at addr, its host and port.
// ctx bounds the dial and the handshake.
func Dial(ctx context.Context, addr string) (*Conn, error) {
	var d net.Dialer
	c, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	if dl, ok := ctx.Deadline(); ok {
		c.SetDeadline(dl)
	}
	stop := context.AfterFunc(ctx, func() { c.SetDeadline(time.Unix(1, 0)) })
	conn, err := handshake(c, addr)
	if !stop() && err == nil {
		err = context.Cause(ctx)
	}
	if err != nil {
		c.Close()
		return nil, fmt.Errorf("soloist: connecting to %s: %w", addr, err)
	}
	c.SetDeadline(time.Time{})
	return conn, nil
}

// handshake asks c to become a WebSocket, as RFC 6455 says.
func handshake(c net.Conn, addr string) (*Conn, error) {
	nonce := make([]byte, 16)
	rand.Read(nonce)
	key := base64.StdEncoding.EncodeToString(nonce)
	req := "GET / HTTP/1.1\r\nHost: " + addr + "\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n" +
		"Sec-WebSocket-Key: " + key + "\r\nSec-WebSocket-Version: 13\r\n\r\n"
	if _, err := io.WriteString(c, req); err != nil {
		return nil, err
	}
	r := bufio.NewReader(c)
	res, err := http.ReadResponse(r, nil)
	if err != nil {
		return nil, err
	}
	res.Body.Close()
	if res.StatusCode != http.StatusSwitchingProtocols || !strings.EqualFold(res.Header.Get("Upgrade"), "websocket") {
		return nil, fmt.Errorf("the server answered %s, not a WebSocket", res.Status)
	}
	if got := res.Header.Get("Sec-WebSocket-Accept"); got != accept(key) {
		return nil, fmt.Errorf("the server's handshake answers another key")
	}
	return &Conn{c: c, r: r}, nil
}

// accept is the answer to a handshake's key.
func accept(key string) string {
	sum := sha1.Sum([]byte(key + wsGUID))
	return base64.StdEncoding.EncodeToString(sum[:])
}

// Read returns the next message. It answers the pings that come before it,
// and returns ErrClosed once the server closed the connection, or Close did.
func (c *Conn) Read() ([]byte, error) {
	var msg []byte
	started := false
	for {
		fin, op, payload, err := c.frame()
		if err != nil {
			if errors.Is(err, net.ErrClosed) || errors.Is(err, io.EOF) {
				return nil, ErrClosed
			}
			return nil, err
		}
		switch op {
		case opPing:
			if err := c.write(opPong, payload); err != nil {
				return nil, err
			}
			continue
		case opPong:
			continue
		case opClose:
			// Answered, as the close handshake asks.
			c.Close()
			return nil, ErrClosed
		case opText, opBinary:
			if started {
				return nil, errors.New("soloist: a message began before the one before ended")
			}
			msg, started = payload, true
		case opContinue:
			if !started {
				return nil, errors.New("soloist: a fragment came with no message")
			}
			if len(msg)+len(payload) > maxMessage {
				return nil, errors.New("soloist: a message too long")
			}
			msg = append(msg, payload...)
		default:
			return nil, fmt.Errorf("soloist: a frame of opcode %d", op)
		}
		if fin {
			return msg, nil
		}
	}
}

// frame reads a frame.
func (c *Conn) frame() (fin bool, op byte, payload []byte, err error) {
	var head [2]byte
	if _, err = io.ReadFull(c.r, head[:]); err != nil {
		return
	}
	fin, op = head[0]&0x80 != 0, head[0]&0x0F
	masked := head[1]&0x80 != 0
	n := uint64(head[1] & 0x7F)
	switch n {
	case 126:
		var b [2]byte
		if _, err = io.ReadFull(c.r, b[:]); err != nil {
			return
		}
		n = uint64(binary.BigEndian.Uint16(b[:]))
	case 127:
		var b [8]byte
		if _, err = io.ReadFull(c.r, b[:]); err != nil {
			return
		}
		n = binary.BigEndian.Uint64(b[:])
	}
	if n > maxMessage {
		return false, 0, nil, errors.New("soloist: a frame too long")
	}
	var mask [4]byte
	if masked {
		if _, err = io.ReadFull(c.r, mask[:]); err != nil {
			return
		}
	}
	payload = make([]byte, n)
	if _, err = io.ReadFull(c.r, payload); err != nil {
		return
	}
	if masked {
		for i := range payload {
			payload[i] ^= mask[i%4]
		}
	}
	return fin, op, payload, nil
}

// Write sends msg, a text message.
func (c *Conn) Write(msg []byte) error { return c.write(opText, msg) }

// write sends a frame of op, masked as a client's are.
func (c *Conn) write(op byte, payload []byte) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	head := make([]byte, 0, 14)
	head = append(head, 0x80|op)
	switch n := len(payload); {
	case n < 126:
		head = append(head, 0x80|byte(n))
	case n <= 0xFFFF:
		head = append(head, 0x80|126)
		head = binary.BigEndian.AppendUint16(head, uint16(n))
	default:
		head = append(head, 0x80|127)
		head = binary.BigEndian.AppendUint64(head, uint64(n))
	}
	var mask [4]byte
	rand.Read(mask[:])
	head = append(head, mask[:]...)
	out := make([]byte, len(head)+len(payload))
	copy(out, head)
	for i, b := range payload {
		out[len(head)+i] = b ^ mask[i%4]
	}
	_, err := c.c.Write(out)
	return err
}

// Close closes the connection: a close frame, then the socket, which ends a
// Read under way with ErrClosed.
func (c *Conn) Close() error {
	var err error
	c.close.Do(func() {
		c.c.SetWriteDeadline(time.Now().Add(time.Second))
		c.write(opClose, []byte{0x03, 0xE8}) // 1000, a normal close
		err = c.c.Close()
	})
	return err
}
