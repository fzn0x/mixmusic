package smb

import (
	"bytes"
	"errors"
	"math/rand/v2"
	"testing"
	"time"
)

// nothing fails the test if the server got a frame after those taken, as
// the guard closed the connection.
func nothing(t *testing.T, p *peer) {
	t.Helper()
	select {
	case f, ok := <-p.got:
		if ok {
			t.Errorf("the server got % x", f[4:min(len(f), 20)])
		}
	case <-time.After(5 * time.Second):
		t.Error("the connection wasn't closed")
	}
}

var allDialects = []uint16{dialect311, dialect302, dialect300, dialect210, dialect202}

// TestGuardOffNetwork keeps a connection off the local network to SMB
// 3.1.1 with encryption (#925): a NEGOTIATE that asks for an older dialect
// isn't sent, and an answer of one, or without a cipher, closes the
// connection before a SESSION_SETUP, and so an NTLM response, is written.
func TestGuardOffNetwork(t *testing.T) {
	t.Run("asks for older dialects", func(t *testing.T) {
		g, p := pipe(t, false, false)
		refused(t, g, write(g, negotiateRequest(allDialects...)), ErrUnencrypted)
		nothing(t, p)
	})
	for name, answer := range map[string][]byte{
		"SMB 2.1":                negotiateResponse(dialect210, 0),
		"SMB 3.0.2, not offered": negotiateResponse(dialect302, capEncryption),
		"3.1.1 of no cipher":     negotiateResponse(dialect311, 0, preauthSHA512()),
		"3.1.1 of no common one": negotiateResponse(dialect311, 0, preauthSHA512(), cipherOf(0)),
		"the wildcard 0x02FF":    negotiateResponse(dialectWildcard, 0),
		"a refusal":              frame(append(header(cmdNegotiate, 0xC00000BB, true, false, 0, 0), 9, 0, 0, 0, 0, 0, 0, 0, 0)),
	} {
		t.Run(name, func(t *testing.T) {
			g, p := pipe(t, false, false)
			if err := write(g, negotiateRequest(dialect311)); err != nil {
				t.Fatal(err)
			}
			p.received(t)
			_, err := p.send(t, g, answer)
			refused(t, g, err, ErrUnencrypted)
			refused(t, g, write(g, setupRequest(1, 0)), ErrUnencrypted)
			nothing(t, p)
		})
	}
	t.Run("encrypted", func(t *testing.T) {
		g, p := pipe(t, false, false)
		signIn(t, g, p, []uint16{dialect311}, encrypted311(), 0)
		if !g.Encrypts() || g.Dialect() != dialect311 {
			t.Errorf("Encrypts %v, Dialect %#x", g.Encrypts(), g.Dialect())
		}
		// Encrypted frames go both ways; a plain one written isn't sent.
		if err := write(g, transform(7, 80)); err != nil {
			t.Fatal(err)
		}
		p.received(t)
		if _, err := p.send(t, g, transform(7, 96)); err != nil {
			t.Fatalf("an encrypted answer: %v", err)
		}
		refused(t, g, write(g, request(cmdTreeConnect, 3, 7, true)), ErrUnencrypted)
		nothing(t, p)
	})
	t.Run("a plain answer after the sign-in", func(t *testing.T) {
		g, p := pipe(t, false, false)
		signIn(t, g, p, []uint16{dialect311}, encrypted311(), 0)
		if err := write(g, transform(7, 80)); err != nil {
			t.Fatal(err)
		}
		p.received(t)
		_, err := p.send(t, g, treeConnectResponse(3, 7, 0))
		refused(t, g, err, ErrUnencrypted)
	})
}

// TestGuardLocal reads every dialect on the local network, signed, and
// the wildcard once; it refuses an answer of a dialect not asked for, and
// one that would have the library encrypt without a key.
func TestGuardLocal(t *testing.T) {
	t.Run("SMB 2.1, signed", func(t *testing.T) {
		g, p := pipe(t, true, false)
		signIn(t, g, p, allDialects, negotiateResponse(dialect210, 0), 0)
		if g.Encrypts() {
			t.Error("SMB 2.1 encrypts")
		}
		if err := write(g, request(cmdTreeConnect, 3, 7, true)); err != nil {
			t.Fatal(err)
		}
		p.received(t)
		if _, err := p.send(t, g, treeConnectResponse(3, 7, 0)); err != nil {
			t.Fatal(err)
		}
		// A user's frame unsigned isn't sent.
		refused(t, g, write(g, request(5, 4, 7, false)), errMalformed)
		nothing(t, p)
	})
	t.Run("SMB 3.0.2, encrypted", func(t *testing.T) {
		g, p := pipe(t, true, false)
		signIn(t, g, p, allDialects, negotiateResponse(dialect302, capEncryption), 0)
		if !g.Encrypts() {
			t.Error("SMB 3.0.2 of the capability doesn't encrypt")
		}
	})
	t.Run("the wildcard once", func(t *testing.T) {
		g, p := pipe(t, true, false)
		if err := write(g, negotiateRequest(allDialects...)); err != nil {
			t.Fatal(err)
		}
		p.received(t)
		if _, err := p.send(t, g, negotiateResponse(dialectWildcard, 0)); err != nil {
			t.Fatalf("the wildcard: %v", err)
		}
		if err := write(g, negotiateRequest(dialect210)); err != nil {
			t.Fatal(err)
		}
		p.received(t)
		_, err := p.send(t, g, negotiateResponse(dialectWildcard, 0))
		refused(t, g, err, errMalformed)
	})
	for name, answer := range map[string][]byte{
		"a dialect not asked for":       negotiateResponse(dialect302, capEncryption),
		"SMB 2.1 encrypting":            negotiateResponse(dialect210, capEncryption),
		"3.1.1 encrypting of no cipher": negotiateResponse(dialect311, capEncryption, preauthSHA512()),
		"an unknown dialect":            negotiateResponse(0x0399, 0),
	} {
		t.Run(name, func(t *testing.T) {
			g, p := pipe(t, true, false)
			if err := write(g, negotiateRequest(dialect311, dialect210)); err != nil {
				t.Fatal(err)
			}
			p.received(t)
			_, err := p.send(t, g, answer)
			refused(t, g, err, errMalformed)
		})
	}
	t.Run("a session to encrypt of no key", func(t *testing.T) {
		g, p := pipe(t, true, false)
		if err := write(g, negotiateRequest(allDialects...)); err != nil {
			t.Fatal(err)
		}
		p.received(t)
		p.send(t, g, negotiateResponse(dialect210, 0))
		write(g, setupRequest(1, 0))
		p.received(t)
		p.send(t, g, setupResponse(1, 7, statusMoreProcessing, 0, []byte("challenge")))
		write(g, setupRequest(2, 7))
		p.received(t)
		_, err := p.send(t, g, setupResponse(2, 7, statusSuccess, sessionEncrypt, nil))
		refused(t, g, err, errMalformed)
	})
	t.Run("a share to encrypt of no key", func(t *testing.T) {
		g, p := pipe(t, true, false)
		signIn(t, g, p, allDialects, negotiateResponse(dialect210, 0), 0)
		write(g, request(cmdTreeConnect, 3, 7, true))
		p.received(t)
		_, err := p.send(t, g, treeConnectResponse(3, 7, shareEncrypt))
		refused(t, g, err, errMalformed)
	})
	t.Run("an encrypted frame before the client asked", func(t *testing.T) {
		g, p := pipe(t, true, false)
		signIn(t, g, p, allDialects, negotiateResponse(dialect302, capEncryption), 0)
		_, err := p.send(t, g, transform(7, 80))
		refused(t, g, err, errMalformed)
	})
	t.Run("an encrypted frame of another session", func(t *testing.T) {
		g, p := pipe(t, true, false)
		signIn(t, g, p, allDialects, negotiateResponse(dialect302, capEncryption), 0)
		write(g, transform(7, 80))
		p.received(t)
		_, err := p.send(t, g, transform(8, 80))
		refused(t, g, err, errMalformed)
	})
}

// TestGuardGuests reads a guest's share on the local network alone, as a
// guest's session can be neither signed nor encrypted, and refuses the
// sign-in of a user the server lets in as a guest, or anonymously: as a
// server that maps a wrong password to its guest does.
func TestGuardGuests(t *testing.T) {
	t.Run("a guest off the local network", func(t *testing.T) {
		g, p := pipe(t, false, true)
		refused(t, g, write(g, negotiateRequest(dialect311)), ErrGuestOff)
		nothing(t, p)
	})
	t.Run("a guest on it", func(t *testing.T) {
		g, p := pipe(t, true, true)
		signIn(t, g, p, allDialects, negotiateResponse(dialect302, capEncryption), sessionGuest)
		if g.Encrypts() {
			t.Error("a guest's session encrypts")
		}
		if err := write(g, request(cmdTreeConnect, 3, 7, false)); err != nil {
			t.Errorf("a guest's request: %v", err)
		}
	})
	// A guest's keys are of no password, which any device answering to
	// the server's name can make: the library decrypts nothing of a
	// guest's session, nor encrypts for a share that asks it.
	for name, answer := range map[string][]byte{
		"SMB 3.0.2": negotiateResponse(dialect302, capEncryption),
		"SMB 3.1.1": encrypted311(),
	} {
		t.Run("a guest's share to encrypt, of "+name, func(t *testing.T) {
			g, p := pipe(t, true, true)
			signIn(t, g, p, allDialects, answer, sessionGuest)
			write(g, request(cmdTreeConnect, 3, 7, false))
			p.received(t)
			_, err := p.send(t, g, treeConnectResponse(3, 7, shareEncrypt))
			refused(t, g, err, errMalformed)
		})
		t.Run("a guest's encrypted frame, of "+name, func(t *testing.T) {
			g, p := pipe(t, true, true)
			signIn(t, g, p, allDialects, answer, sessionGuest)
			write(g, request(cmdTreeConnect, 3, 7, false))
			p.received(t)
			_, err := p.send(t, g, transform(7, 80))
			refused(t, g, err, errMalformed)
		})
		t.Run("a guest's session to encrypt, of "+name, func(t *testing.T) {
			g, p := pipe(t, true, true)
			write(g, negotiateRequest(allDialects...))
			p.received(t)
			p.send(t, g, answer)
			write(g, setupRequest(1, 0))
			p.received(t)
			p.send(t, g, setupResponse(1, 7, statusMoreProcessing, 0, []byte("challenge")))
			write(g, setupRequest(2, 7))
			p.received(t)
			_, err := p.send(t, g, setupResponse(2, 7, statusSuccess, sessionGuest|sessionEncrypt, nil))
			refused(t, g, err, errMalformed)
		})
	}
	for name, flags := range map[string]uint16{"a guest": sessionGuest, "anonymous": sessionNull} {
		t.Run("a user let in as "+name, func(t *testing.T) {
			for _, local := range []bool{true, false} {
				g, p := pipe(t, local, false)
				answer, offered := negotiateResponse(dialect210, 0), allDialects
				if !local {
					answer, offered = encrypted311(), []uint16{dialect311}
				}
				write(g, negotiateRequest(offered...))
				p.received(t)
				p.send(t, g, answer)
				write(g, setupRequest(1, 0))
				p.received(t)
				p.send(t, g, setupResponse(1, 7, statusMoreProcessing, 0, []byte("challenge")))
				write(g, setupRequest(2, 7))
				p.received(t)
				_, err := p.send(t, g, setupResponse(2, 7, statusSuccess, flags, nil))
				refused(t, g, err, ErrGuestOnly)
			}
		})
	}
	t.Run("a guest before the sign-in ends", func(t *testing.T) {
		g, p := pipe(t, true, true)
		write(g, negotiateRequest(allDialects...))
		p.received(t)
		p.send(t, g, negotiateResponse(dialect210, 0))
		write(g, setupRequest(1, 0))
		p.received(t)
		_, err := p.send(t, g, setupResponse(1, 7, statusMoreProcessing, sessionGuest, []byte("challenge")))
		refused(t, g, err, errMalformed)
	})
}

// malformed are frames of a server the library's receiver would read past
// the end of, or the guard doesn't take, each of the 4 bytes of direct
// TCP; the first answer the NEGOTIATE.
func malformed() map[string][]byte {
	good := negotiateResponse(dialect311, 0, preauthSHA512(), cipherOf(cipherGCM))
	edit := func(at int, b ...byte) []byte {
		f := bytes.Clone(good)
		copy(f[4+at:], b)
		return f
	}
	short := func(n int) []byte { return frame(good[4 : 4+n]) }
	b := headerSize // where the NEGOTIATE's answer starts
	compound := bytes.Clone(good)
	le.PutUint32(compound[4+20:], headerSize)
	return map[string][]byte{
		"not direct TCP":               append([]byte{0x85}, good[1:]...),
		"empty":                        frame(nil),
		"10 bytes":                     short(10),
		"24 bytes":                     short(24),
		"63 bytes":                     short(63),
		"past the bound":               {0, 0x30, 0, 0},
		"SMB 1":                        edit(0, 0xFF, 'S', 'M', 'B'),
		"of another magic":             edit(0, 'H', 'T', 'T', 'P'),
		"a header of another size":     edit(4, 63, 0),
		"a compound past its end":      edit(20, 0xF8, 0xFF, 0, 0),
		"a compound unaligned":         edit(20, 65, 0, 0, 0),
		"a compound of no packet next": compound,
		"another command":              edit(12, 5, 0),
		"a short answer":               short(headerSize + 20),
		"an answer of another size":    edit(b, 64, 0),
		"a buffer past its end":        edit(b+56, 0x80, 0, 0xFF, 0x7F),
		"a buffer wrapping":            edit(b+56, 0xF0, 0xFF, 0x20, 0),
		"contexts unaligned":           edit(b+60, 0x81, 0, 0, 0),
		"contexts past its end":        edit(b+60, 0, 0, 1, 0),
		"no contexts":                  edit(b+6, 0, 0),
		"more contexts than it holds":  edit(b+6, 9, 0),
		"a context past its end":       edit(b+64+2, 0xFF, 0x7F),
		"two hashes":                   edit(b+64+8, 2, 0),
		"another hash":                 edit(b+64+12, 2, 0),
		"a salt past its end":          edit(b+64+10, 0xFF, 0),
		"two ciphers":                  edit(b+64+48+8, 2, 0),
		"two preauthentications":       negotiateResponse(dialect311, 0, preauthSHA512(), preauthSHA512()),
		"no preauthentication":         negotiateResponse(dialect311, 0, cipherOf(cipherGCM)),
		"an encrypted frame":           transform(0, 80),
	}
}

// TestGuardMalformed refuses each malformed frame before the library
// reads a byte of it.
func TestGuardMalformed(t *testing.T) {
	for name, f := range malformed() {
		t.Run(name, func(t *testing.T) {
			g, p := pipe(t, true, false)
			if err := write(g, negotiateRequest(dialect311)); err != nil {
				t.Fatal(err)
			}
			p.received(t)
			if got, err := p.send(t, g, f); err == nil || g.Err() == nil {
				t.Fatalf("the guard gave % x", got[:min(len(got), 24)])
			}
		})
	}
}

// TestGuardFuzz checks frames of the server changed at random, from those
// of a sign-in, in each phase: the guard takes or refuses each, and never
// fails reading one.
func TestGuardFuzz(t *testing.T) {
	r := rand.New(rand.NewPCG(925, 3))
	seeds := [][]byte{encrypted311(), negotiateResponse(dialect210, 0), negotiateResponse(dialect302, capEncryption),
		setupResponse(1, 7, statusMoreProcessing, 0, []byte("challenge")), setupResponse(2, 7, statusSuccess, 0, nil),
		treeConnectResponse(3, 7, 0), transform(7, 80)}
	for range 4000 {
		f := bytes.Clone(seeds[r.IntN(len(seeds))][4:])
		for range 1 + r.IntN(4) {
			if len(f) < 8 {
				break
			}
			switch r.IntN(3) {
			case 0:
				f[r.IntN(len(f))] = byte(r.Uint32())
			case 1:
				f = f[:r.IntN(len(f)+1)]
			case 2:
				at := r.IntN(len(f)/4) * 4
				le.PutUint32(f[at:], r.Uint32()>>r.IntN(32))
			}
		}
		checkRead(t, f)
	}
}

// checkRead has a guard in each phase check b, failing the test as it
// panics.
func checkRead(t *testing.T, b []byte) {
	t.Helper()
	for at := phaseNew; at <= phaseSession; at++ {
		for _, local := range []bool{true, false} {
			func() {
				defer func() {
					if v := recover(); v != nil {
						t.Fatalf("the guard panicked in phase %d of % x: %v", at, b[:min(len(b), 80)], v)
					}
				}()
				g := &Guard{local: local, at: at, offered: allDialects, cipher: true, session: 7, asked: true}
				g.checkRead(b)
			}()
		}
	}
}

// FuzzGuard checks frames of the server: the guard never fails reading
// one, and what it takes the library's receiver can read.
func FuzzGuard(f *testing.F) {
	for _, b := range malformed() {
		if len(b) > 4 {
			f.Add(b[4:])
		}
	}
	f.Add(encrypted311()[4:])
	f.Fuzz(func(t *testing.T, b []byte) {
		checkRead(t, b)
		g := &Guard{local: true, at: phaseSession, cipher: true, session: 7, asked: true}
		if g.checkRead(b) == nil && plain(b) {
			// What the receiver reads: each packet's header whole.
			ps, err := packets(b)
			if err != nil {
				t.Fatalf("the guard took a frame it can't split: %v", err)
			}
			for _, p := range ps {
				if len(p) < headerSize {
					t.Fatalf("a packet of %d bytes", len(p))
				}
			}
		}
	})
}

// TestGuardSocket closes a connection that refused nothing once the
// socket fails: the guard's error is the socket's.
func TestGuardSocket(t *testing.T) {
	g, p := pipe(t, true, false)
	p.conn.Close()
	head := make([]byte, 4)
	if _, err := g.Read(head); err == nil || g.Err() != nil {
		t.Errorf("Read = %v, the guard's %v", err, g.Err())
	}
	if errors.Is(g.Err(), errMalformed) {
		t.Error("a closed socket is malformed")
	}
}
