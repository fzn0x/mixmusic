package smb

// The guard of an SMB connection: it stands between the socket MixMusic
// dialled and the SMB library, reads each frame of the server whole before
// the library sees a byte of it, and writes each frame of the library whole
// once it's checked. It hands the library only frames it can read without
// failing, as the library's receiver, which runs on a goroutine of its own,
// would crash the app on a frame cut short or of offsets past its end; and
// it keeps the connection to the rules of the network folders (#925),
// which it checks of this connection, at the address its socket reached,
// never of a name looked up before:
//
//   - Off the local network, the server must answer the NEGOTIATE in SMB
//     3.1.1, of one SHA-512 preauthentication and one AES-128 cipher, so
//     that the sign-in's NTLM goes to no server that can't encrypt; and once
//     the session is set up, every frame written or read must be encrypted:
//     a plain one written is never sent, and one read closes the connection.
//   - An answer in a dialect the client didn't ask for is refused, and the
//     wildcard 0x02FF, which makes the library ask again for SMB 2.1, is
//     taken once, on the local network alone.
//   - A guest reads a share on the local network alone, and its session,
//     whose keys are of no password, is never encrypted: no frame of it is
//     decrypted, and a session or a share of it that asks for encryption
//     is refused. A sign-in of a user the server lets in as a guest, or
//     anonymously, is refused.
//   - What would make the library encrypt without a key, or decrypt a frame
//     before its session is set up, is refused.
//
// Once it refuses, it closes the connection, and Err tells why.

import (
	"encoding/binary"
	"errors"
	"io"
	"net"
	"slices"
	"sync"
)

var le = binary.LittleEndian

// The parts of SMB 2 and 3 (MS-SMB2) the guard reads.
const (
	headerSize    = 64
	transformSize = 52
	// maxFrame bounds a frame: the library asks for at most 1 MiB of a
	// file or a listing at once.
	maxFrame = 2 << 20

	cmdNegotiate    = 0x0000
	cmdSessionSetup = 0x0001
	cmdTreeConnect  = 0x0003

	statusSuccess        = 0x00000000
	statusPending        = 0x00000103
	statusMoreProcessing = 0xC0000016

	flagSigned = 0x00000008

	signingRequired = 0x0002

	sessionGuest   = 0x0001
	sessionNull    = 0x0002
	sessionEncrypt = 0x0004

	shareEncrypt  = 0x00008000
	capEncryption = 0x00000040

	dialect202      = 0x0202
	dialect210      = 0x0210
	dialect300      = 0x0300
	dialect302      = 0x0302
	dialect311      = 0x0311
	dialectWildcard = 0x02FF

	contextPreauth = 0x0001
	contextCipher  = 0x0002
	hashSHA512     = 0x0001
	cipherCCM      = 0x0001
	cipherGCM      = 0x0002
	transformFlag  = 0x0001
)

// errMalformed is why the guard refuses a frame that isn't SMB 2 or 3 as
// the library reads it: Client says ErrNotSMB of it.
var errMalformed = errors.New("smb: a frame of the server isn't SMB 2 or 3 as MixMusic reads it")

// errNoCipher is why an answer in SMB 3.1.1 agrees on no cipher of the
// client's.
var errNoCipher = errors.New("smb: the server agreed on no cipher of MixMusic's")

// phase is where the connection is.
type phase int

const (
	// phaseNew waits for the client's NEGOTIATE, phaseNegotiating for the
	// server's answer, phaseSetup for the sign-in, and phaseSession is set
	// up.
	phaseNew phase = iota
	phaseNegotiating
	phaseSetup
	phaseSession
)

// Guard is a connection to an SMB server, as the guard checks it. Its
// reads and its writes are the library's; it is safe for one reader and
// one writer at once, as the library's receiver and sender are.
type Guard struct {
	net.Conn
	// local is set of a connection to an address of the local network,
	// guest of a guest's.
	local, guest bool

	rmu sync.Mutex
	// rest is what the reader wasn't given yet of the last frame read.
	rest []byte

	wmu sync.Mutex
	// out is what the writer gave of a frame not yet whole.
	out []byte

	mu  sync.Mutex
	err error
	at  phase
	// offered are the dialects the client's NEGOTIATE asked for, and
	// wildcard is set once a 0x02FF answer was taken.
	offered  []uint16
	wildcard bool
	dialect  uint16
	// cipher is set once the session's keys can encrypt, as the library
	// makes them, of a user's session alone, and encrypts once the library
	// encrypts every frame after the sign-in.
	cipher, encrypts bool
	session          uint64
	// asked is set once the client wrote a frame after the sign-in: an
	// encrypted frame read before it is refused, as the library would
	// read it as a plain one.
	asked bool
	// signs is set of a server whose answer to the NEGOTIATE requires a
	// signed session, and refusal is the status of the last answer to
	// the SESSION_SETUP that was neither the sign-in's next step nor its
	// end: what a guest's dial failed of.
	signs   bool
	refusal uint32
}

// newGuard guards conn, a connection to an address of the local network
// when local is set, for a guest when guest is: a guest's off the local
// network is refused at once.
func newGuard(conn net.Conn, local, guest bool) *Guard {
	g := &Guard{Conn: conn, local: local, guest: guest}
	if guest && !local {
		g.refuse(ErrGuestOff)
	}
	return g
}

// Err is why the guard refused the connection, nil while it didn't.
func (g *Guard) Err() error {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.err
}

// Encrypts reports whether the session encrypts each frame after the
// sign-in, as the NEGOTIATE's answer agreed.
func (g *Guard) Encrypts() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.encrypts
}

// guestRefusal reports what a guest's dial failed of: a server that signs
// every session, as a guest's can't be, set; and the status of the
// SESSION_SETUP's answer that refused it, 0 of none.
func (g *Guard) guestRefusal() (signs bool, status uint32) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.signs, g.refusal
}

// Dialect is the dialect the server answered in, 0 before it did.
func (g *Guard) Dialect() uint16 {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.dialect
}

// refuse keeps err as why the connection is refused, unless one was kept
// before, and closes it: it returns the reason kept.
func (g *Guard) refuse(err error) error {
	g.mu.Lock()
	if g.err == nil {
		g.err = err
	}
	err = g.err
	g.mu.Unlock()
	g.Conn.Close()
	return err
}

// failed is err of the socket, or why the guard refused the connection,
// which closed it.
func (g *Guard) failed(err error) error {
	if v := g.Err(); v != nil {
		return v
	}
	return err
}

// Read reads the frames of the server, each read whole and checked first.
func (g *Guard) Read(b []byte) (int, error) {
	g.rmu.Lock()
	defer g.rmu.Unlock()
	if len(g.rest) == 0 {
		frame, err := g.readFrame()
		if err != nil {
			return 0, err
		}
		g.rest = frame
	}
	n := copy(b, g.rest)
	g.rest = g.rest[n:]
	return n, nil
}

// readFrame reads a frame of the server, with its 4 bytes of direct TCP
// before it, once it's checked.
func (g *Guard) readFrame() ([]byte, error) {
	if err := g.Err(); err != nil {
		return nil, err
	}
	var head [4]byte
	if _, err := io.ReadFull(g.Conn, head[:]); err != nil {
		return nil, g.failed(err)
	}
	n := int(head[1])<<16 | int(head[2])<<8 | int(head[3])
	if head[0] != 0 || n < headerSize || n > maxFrame {
		return nil, g.refuse(errMalformed)
	}
	frame := make([]byte, 4+n)
	copy(frame, head[:])
	if _, err := io.ReadFull(g.Conn, frame[4:]); err != nil {
		return nil, g.failed(err)
	}
	g.mu.Lock()
	err := g.checkRead(frame[4:])
	g.mu.Unlock()
	if err != nil {
		return nil, g.refuse(err)
	}
	return frame, nil
}

// Write writes the library's frames, each once it's whole and checked: the
// library writes a frame's 4 bytes of direct TCP, then the frame.
func (g *Guard) Write(b []byte) (int, error) {
	g.wmu.Lock()
	defer g.wmu.Unlock()
	if err := g.Err(); err != nil {
		return 0, err
	}
	g.out = append(g.out, b...)
	for len(g.out) >= 4 {
		n := int(g.out[1])<<16 | int(g.out[2])<<8 | int(g.out[3])
		if g.out[0] != 0 || n < headerSize || n > maxFrame {
			return 0, g.refuse(errMalformed)
		}
		if len(g.out) < 4+n {
			break
		}
		frame := g.out[:4+n]
		g.mu.Lock()
		err := g.checkWrite(frame[4:])
		g.mu.Unlock()
		if err != nil {
			return 0, g.refuse(err)
		}
		if _, err := g.Conn.Write(frame); err != nil {
			return 0, g.failed(err)
		}
		g.out = g.out[4+n:]
	}
	if len(g.out) == 0 {
		g.out = nil
	}
	return len(b), nil
}

// Close closes the connection.
func (g *Guard) Close() error { return g.Conn.Close() }

// plain and transformed report whether b is a frame of SMB 2's header, or
// of SMB 3's transform header, which an encrypted frame has.
func plain(b []byte) bool {
	return len(b) >= 4 && b[0] == 0xFE && b[1] == 'S' && b[2] == 'M' && b[3] == 'B'
}

func transformed(b []byte) bool {
	return len(b) >= 4 && b[0] == 0xFD && b[1] == 'S' && b[2] == 'M' && b[3] == 'B'
}

// packets splits b, a plain frame, into its packets, as a compound's
// NextCommand chains them: each of a header whole, the next within the
// frame. It fails as the library would read past the frame's end.
func packets(b []byte) ([][]byte, error) {
	var out [][]byte
	for {
		if len(b) < headerSize || !plain(b) || le.Uint16(b[4:6]) != headerSize {
			return nil, errMalformed
		}
		next := le.Uint32(b[20:24])
		if next == 0 {
			return append(out, b), nil
		}
		if next%8 != 0 || next < headerSize || uint64(next)+headerSize > uint64(len(b)) {
			return nil, errMalformed
		}
		out = append(out, b[:next])
		b = b[next:]
	}
}

// checkRead checks b, a frame of the server. Its caller holds mu.
func (g *Guard) checkRead(b []byte) error {
	if transformed(b) {
		// Only once the session's keys are made, and the library reads
		// it as an encrypted frame: of the session, its size as the frame
		// tells it.
		if g.at != phaseSession || !g.cipher || !g.asked || len(b) < transformSize+headerSize ||
			int64(le.Uint32(b[36:40])) != int64(len(b)-transformSize) || le.Uint16(b[42:44]) != transformFlag ||
			le.Uint64(b[44:52]) != g.session {
			return errMalformed
		}
		return nil
	}
	if !plain(b) {
		return errMalformed
	}
	if g.at == phaseSession && !g.local {
		return ErrUnencrypted
	}
	ps, err := packets(b)
	if err != nil {
		return err
	}
	if g.at != phaseSession && len(ps) > 1 {
		return errMalformed
	}
	for _, p := range ps {
		if err := g.checkPacket(p); err != nil {
			return err
		}
	}
	return nil
}

// checkPacket checks p, a plain packet of the server. Its caller holds mu.
func (g *Guard) checkPacket(p []byte) error {
	cmd, status, body := le.Uint16(p[12:14]), le.Uint32(p[8:12]), p[headerSize:]
	switch g.at {
	case phaseNegotiating:
		if cmd != cmdNegotiate {
			return errMalformed
		}
		return g.negotiated(status, body)
	case phaseSetup:
		if cmd != cmdSessionSetup {
			return errMalformed
		}
		return g.setUp(le.Uint64(p[40:48]), status, body)
	case phaseSession:
		if cmd == cmdNegotiate || cmd == cmdSessionSetup {
			return errMalformed
		}
		if cmd == cmdTreeConnect && status == statusSuccess {
			// A share that asks for encryption a session without a key
			// can't give: the library would encrypt with none.
			if len(body) < 16 || le.Uint16(body[0:2]) != 16 {
				return errMalformed
			}
			if le.Uint32(body[4:8])&shareEncrypt != 0 && !g.cipher {
				return errMalformed
			}
		}
		return nil
	}
	return errMalformed // before the client asked anything
}

// negotiated takes in the server's answer to the NEGOTIATE.
func (g *Guard) negotiated(status uint32, body []byte) error {
	switch status {
	case statusSuccess:
	case statusPending:
		return nil
	default:
		// The library fails with it. Off the local network, it's how a
		// server that takes no SMB 3.1.1 answers.
		if !g.local {
			return ErrUnencrypted
		}
		return nil
	}
	if len(body) < 64 || le.Uint16(body[0:2]) != 65 {
		return errMalformed
	}
	d := le.Uint16(body[4:6])
	if d == dialectWildcard {
		// An answer to SMB 1's NEGOTIATE, which the library takes for one
		// to ask again for SMB 2.1: once, on the local network.
		if !g.local {
			return ErrUnencrypted
		}
		if g.wildcard || !slices.Contains(g.offered, dialect210) {
			return errMalformed
		}
		g.wildcard, g.at = true, phaseNew
		return nil
	}
	if !slices.Contains(g.offered, d) {
		// A dialect the client didn't ask for, as of a downgrade.
		if !g.local {
			return ErrUnencrypted
		}
		return errMalformed
	}
	if off, n := int(le.Uint16(body[56:58])), int(le.Uint16(body[58:60])); n > 0 &&
		(off < 2*headerSize || off+n > headerSize+len(body) || off+n > 0xFFFF) {
		return errMalformed
	}
	g.signs = le.Uint16(body[2:4])&signingRequired != 0
	caps := le.Uint32(body[24:28])
	switch d {
	case dialect202, dialect210:
		// No key encrypts: the library would encrypt with none.
		if caps&capEncryption != 0 {
			return errMalformed
		}
		g.cipher, g.encrypts = false, false
	case dialect300, dialect302:
		// A guest's keys are of no password, which any device answering
		// to the server's name can make: its session decrypts nothing.
		g.cipher, g.encrypts = !g.guest, !g.guest && caps&capEncryption != 0
	case dialect311:
		cipher, err := contexts(body)
		if errors.Is(err, errNoCipher) && !g.local {
			return ErrUnencrypted
		}
		if err != nil {
			return errMalformed
		}
		if !cipher && caps&capEncryption != 0 {
			return errMalformed
		}
		g.cipher, g.encrypts = cipher && !g.guest, cipher && !g.guest
	default:
		return errMalformed
	}
	if !g.local && (d != dialect311 || !g.encrypts) {
		return ErrUnencrypted
	}
	g.dialect, g.at = d, phaseSetup
	return nil
}

// contexts reads the negotiate contexts of an answer in SMB 3.1.1, body:
// one preauthentication of SHA-512, and at most one cipher, AES-128's CCM
// or GCM, as the library takes them. cipher is set when one was agreed.
func contexts(body []byte) (cipher bool, err error) {
	count, off := int(le.Uint16(body[6:8])), int64(le.Uint32(body[60:64]))
	if count == 0 || off%8 != 0 || off < 2*headerSize || off-headerSize > int64(len(body)) {
		return false, errMalformed
	}
	list := body[off-headerSize:]
	preauth, ciphers := false, false
	for i := range count {
		if len(list) < 8 {
			return false, errMalformed
		}
		typ, n := le.Uint16(list[0:2]), int(le.Uint16(list[2:4]))
		if len(list) < 8+n {
			return false, errMalformed
		}
		data := list[8 : 8+n]
		switch typ {
		case contextPreauth:
			if preauth || len(data) < 6 {
				return false, errMalformed
			}
			algs, salt := int(le.Uint16(data[0:2])), int(le.Uint16(data[2:4]))
			if algs != 1 || len(data) < 4+2*algs+salt || le.Uint16(data[4:6]) != hashSHA512 {
				return false, errMalformed
			}
			preauth = true
		case contextCipher:
			if ciphers || len(data) < 4 || le.Uint16(data[0:2]) != 1 {
				return false, errMalformed
			}
			switch le.Uint16(data[2:4]) {
			case cipherCCM, cipherGCM:
				cipher = true
			default:
				// None of the client's, which the library fails with.
				return false, errNoCipher
			}
			ciphers = true
		}
		if i < count-1 {
			next := (8 + n + 7) &^ 7
			if len(list) < next {
				return false, errMalformed
			}
			list = list[next:]
		}
	}
	if !preauth {
		return false, errMalformed
	}
	return cipher, nil
}

// setUp takes in an answer to the SESSION_SETUP, of the session of id.
func (g *Guard) setUp(id uint64, status uint32, body []byte) error {
	switch status {
	case statusMoreProcessing, statusSuccess:
	case statusPending:
		return nil
	default:
		// A refusal, which the library fails with.
		g.refusal = status
		return nil
	}
	if len(body) < 8 || le.Uint16(body[0:2]) != 9 {
		return errMalformed
	}
	if off, n := int(le.Uint16(body[4:6])), int(le.Uint16(body[6:8])); n > 0 &&
		(off < headerSize+8 || off+n > headerSize+len(body) || off+n > 0xFFFF) {
		return errMalformed
	}
	flags := le.Uint16(body[2:4])
	if status == statusMoreProcessing {
		// A guest's or an anonymous session before the sign-in ends
		// leaves the library without keys.
		if flags&(sessionGuest|sessionNull) != 0 {
			return errMalformed
		}
		g.session = id
		return nil
	}
	if !g.guest && flags&(sessionGuest|sessionNull) != 0 {
		// Let in as a guest, or anonymously, not as the user: as a server
		// that maps a wrong password to its guest does.
		return ErrGuestOnly
	}
	if flags&sessionEncrypt != 0 && !g.cipher {
		return errMalformed
	}
	g.session, g.at = id, phaseSession
	return nil
}

// checkWrite checks b, a frame of the client. Its caller holds mu.
func (g *Guard) checkWrite(b []byte) error {
	if transformed(b) {
		if g.at != phaseSession || !g.cipher {
			return errMalformed
		}
		g.asked = true
		return nil
	}
	if !plain(b) || len(b) < headerSize || le.Uint16(b[4:6]) != headerSize {
		return errMalformed
	}
	cmd := le.Uint16(b[12:14])
	switch g.at {
	case phaseNew:
		if cmd != cmdNegotiate {
			return errMalformed
		}
		body := b[headerSize:]
		if len(body) < 36 {
			return errMalformed
		}
		n := int(le.Uint16(body[2:4]))
		if n == 0 || len(body) < 36+2*n {
			return errMalformed
		}
		offered := make([]uint16, n)
		for i := range offered {
			offered[i] = le.Uint16(body[36+2*i:])
		}
		if !g.local && slices.ContainsFunc(offered, func(d uint16) bool { return d != dialect311 }) {
			return ErrUnencrypted
		}
		g.offered, g.at = offered, phaseNegotiating
		return nil
	case phaseSetup:
		if cmd != cmdSessionSetup {
			return errMalformed
		}
		return nil
	case phaseSession:
		// Never a plain frame off the local network, nor one of a user's
		// session unsigned.
		if !g.local {
			return ErrUnencrypted
		}
		if !g.guest && le.Uint32(b[16:20])&flagSigned == 0 {
			return errMalformed
		}
		g.asked = true
		return nil
	}
	return errMalformed // a second request before the NEGOTIATE's answer
}
