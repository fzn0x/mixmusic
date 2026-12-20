package smb

import (
	"encoding/binary"
	"errors"
	"io"
	"net"
	"testing"
	"time"
)

// The frames of SMB 2 and 3 the tests write, as a client and a server
// would, each with its 4 bytes of direct TCP.

// frame puts the 4 bytes of direct TCP before b.
func frame(b []byte) []byte {
	out := make([]byte, 4+len(b))
	binary.BigEndian.PutUint32(out, uint32(len(b)))
	copy(out[4:], b)
	return out
}

// header is a packet's header of SMB 2, of cmd and status, of a response
// when response is set, signed when signed is, of the message mid and the
// session sid.
func header(cmd uint16, status uint32, response, signed bool, mid, sid uint64) []byte {
	h := make([]byte, headerSize)
	copy(h, "\xfeSMB")
	le.PutUint16(h[4:6], headerSize)
	le.PutUint32(h[8:12], status)
	le.PutUint16(h[12:14], cmd)
	le.PutUint16(h[14:16], 1)
	var flags uint32
	if response {
		flags |= 1
	}
	if signed {
		flags |= flagSigned
	}
	le.PutUint32(h[16:20], flags)
	le.PutUint64(h[24:32], mid)
	le.PutUint64(h[40:48], sid)
	return h
}

// negotiateRequest is a client's NEGOTIATE of dialects.
func negotiateRequest(dialects ...uint16) []byte {
	body := make([]byte, 36+2*len(dialects))
	le.PutUint16(body[0:2], 36)
	le.PutUint16(body[2:4], uint16(len(dialects)))
	for i, d := range dialects {
		le.PutUint16(body[36+2*i:], d)
	}
	return frame(append(header(cmdNegotiate, 0, false, false, 0, 0), body...))
}

// negContext is a negotiate context of an answer in SMB 3.1.1.
type negContext struct {
	typ  uint16
	data []byte
}

// preauthSHA512 and cipherOf are the contexts of SHA-512's
// preauthentication, and of the cipher id.
func preauthSHA512() negContext {
	data := make([]byte, 6+32)
	le.PutUint16(data[0:2], 1)
	le.PutUint16(data[2:4], 32)
	le.PutUint16(data[4:6], hashSHA512)
	return negContext{contextPreauth, data}
}

func cipherOf(ids ...uint16) negContext {
	data := make([]byte, 2+2*len(ids))
	le.PutUint16(data[0:2], uint16(len(ids)))
	for i, id := range ids {
		le.PutUint16(data[2+2*i:], id)
	}
	return negContext{contextCipher, data}
}

// negotiateBody is the body of a server's answer to the NEGOTIATE, in
// dialect, of caps, signing required, and of the contexts ctxs.
func negotiateBody(dialect uint16, caps uint32, ctxs ...negContext) []byte {
	body := make([]byte, 64)
	le.PutUint16(body[0:2], 65)
	le.PutUint16(body[2:4], 2) // signing required
	le.PutUint16(body[4:6], dialect)
	le.PutUint32(body[24:28], caps|4) // large MTU
	le.PutUint32(body[28:32], 1<<20)
	le.PutUint32(body[32:36], 1<<20)
	le.PutUint32(body[36:40], 1<<20)
	if len(ctxs) > 0 {
		le.PutUint16(body[6:8], uint16(len(ctxs)))
		le.PutUint32(body[60:64], 2*headerSize)
		for i, c := range ctxs {
			if i > 0 {
				for len(body)%8 != 0 {
					body = append(body, 0)
				}
			}
			h := make([]byte, 8)
			le.PutUint16(h[0:2], c.typ)
			le.PutUint16(h[2:4], uint16(len(c.data)))
			body = append(append(body, h...), c.data...)
		}
	}
	return body
}

// negotiateResponse is the server's answer to the NEGOTIATE of message 0.
func negotiateResponse(dialect uint16, caps uint32, ctxs ...negContext) []byte {
	return frame(append(header(cmdNegotiate, 0, true, false, 0, 0), negotiateBody(dialect, caps, ctxs...)...))
}

// encrypted311 is an answer in SMB 3.1.1 of SHA-512 and AES-128-GCM.
func encrypted311() []byte {
	return negotiateResponse(dialect311, 0, preauthSHA512(), cipherOf(cipherGCM))
}

// setupRequest is a client's SESSION_SETUP, message mid of session sid.
func setupRequest(mid, sid uint64) []byte {
	body := make([]byte, 24+8)
	le.PutUint16(body[0:2], 25)
	le.PutUint16(body[12:14], headerSize+24)
	le.PutUint16(body[14:16], 8)
	return frame(append(header(cmdSessionSetup, 0, false, false, mid, sid), body...))
}

// setupResponse is the server's answer to the SESSION_SETUP of message
// mid, of status and the session's flags, of session sid, with token as
// its security buffer.
func setupResponse(mid, sid uint64, status uint32, flags uint16, token []byte) []byte {
	body := make([]byte, 8, 8+len(token))
	le.PutUint16(body[0:2], 9)
	le.PutUint16(body[2:4], flags)
	if len(token) > 0 {
		le.PutUint16(body[4:6], headerSize+8)
		le.PutUint16(body[6:8], uint16(len(token)))
	}
	body = append(body, token...)
	return frame(append(header(cmdSessionSetup, status, true, status == statusSuccess, mid, sid), body...))
}

// treeConnectResponse is the server's answer to a TREE_CONNECT, of the
// share's flags.
func treeConnectResponse(mid, sid uint64, flags uint32) []byte {
	body := make([]byte, 16)
	le.PutUint16(body[0:2], 16)
	body[2] = 1
	le.PutUint32(body[4:8], flags)
	return frame(append(header(cmdTreeConnect, 0, true, true, mid, sid), body...))
}

// request is a client's request of cmd after the sign-in, signed when
// signed is set.
func request(cmd uint16, mid, sid uint64, signed bool) []byte {
	return frame(append(header(cmd, 0, false, signed, mid, sid), make([]byte, 8)...))
}

// transform is an encrypted frame of session sid, of n bytes encrypted.
func transform(sid uint64, n int) []byte {
	b := make([]byte, transformSize+n)
	copy(b, "\xfdSMB")
	le.PutUint32(b[36:40], uint32(n))
	le.PutUint16(b[42:44], transformFlag)
	le.PutUint64(b[44:52], sid)
	return frame(b)
}

// peer is the server's end of a connection to a guard: got has the frames
// it was sent, closed as the connection ends.
type peer struct {
	conn net.Conn
	got  chan []byte
}

// pipe is a guard of a connection to the local network when local is set,
// a guest's when guest is, and its server's end.
func pipe(t *testing.T, local, guest bool) (*Guard, *peer) {
	t.Helper()
	a, b := net.Pipe()
	deadline := time.Now().Add(10 * time.Second)
	a.SetDeadline(deadline)
	b.SetDeadline(deadline)
	t.Cleanup(func() { a.Close(); b.Close() })
	p := &peer{conn: b, got: make(chan []byte, 16)}
	go func() {
		defer close(p.got)
		for {
			var head [4]byte
			if _, err := io.ReadFull(b, head[:]); err != nil {
				return
			}
			body := make([]byte, binary.BigEndian.Uint32(head[:])&0xFFFFFF)
			if _, err := io.ReadFull(b, body); err != nil {
				return
			}
			p.got <- frame(body)
		}
	}()
	return newGuard(a, local, guest), p
}

// write writes f through g as the library does, its 4 bytes first.
func write(g *Guard, f []byte) error {
	if _, err := g.Write(f[:4]); err != nil {
		return err
	}
	_, err := g.Write(f[4:])
	return err
}

// send has the server send f, and reads it through g: f as it came, or
// the guard's error.
func (p *peer) send(t *testing.T, g *Guard, f []byte) ([]byte, error) {
	t.Helper()
	go p.conn.Write(f)
	head := make([]byte, 4)
	if _, err := io.ReadFull(g, head); err != nil {
		return nil, err
	}
	body := make([]byte, binary.BigEndian.Uint32(head)&0xFFFFFF)
	if _, err := io.ReadFull(g, body); err != nil {
		return nil, err
	}
	return append(head, body...), nil
}

// received is the next frame the server got, nil once none comes.
func (p *peer) received(t *testing.T) []byte {
	t.Helper()
	select {
	case f := <-p.got:
		return f
	case <-time.After(5 * time.Second):
		t.Fatal("the server got nothing")
		return nil
	}
}

// signIn has g's connection negotiate as answer says, and sign in, its
// session of the server's flags: it fails the test where the guard
// refuses.
func signIn(t *testing.T, g *Guard, p *peer, offered []uint16, answer []byte, flags uint16) {
	t.Helper()
	if err := write(g, negotiateRequest(offered...)); err != nil {
		t.Fatalf("NEGOTIATE: %v", err)
	}
	p.received(t)
	if _, err := p.send(t, g, answer); err != nil {
		t.Fatalf("its answer: %v", err)
	}
	if err := write(g, setupRequest(1, 0)); err != nil {
		t.Fatalf("SESSION_SETUP: %v", err)
	}
	p.received(t)
	if _, err := p.send(t, g, setupResponse(1, 7, statusMoreProcessing, 0, []byte("challenge"))); err != nil {
		t.Fatalf("its first answer: %v", err)
	}
	if err := write(g, setupRequest(2, 7)); err != nil {
		t.Fatalf("the second SESSION_SETUP: %v", err)
	}
	p.received(t)
	if _, err := p.send(t, g, setupResponse(2, 7, statusSuccess, flags, nil)); err != nil {
		t.Fatalf("its last answer: %v", err)
	}
}

// refused fails the test unless err is the guard's want, and g's.
func refused(t *testing.T, g *Guard, err, want error) {
	t.Helper()
	if !errors.Is(err, want) || !errors.Is(g.Err(), want) {
		t.Errorf("err = %v, the guard's %v, want %v", err, g.Err(), want)
	}
}
