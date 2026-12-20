package smb

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf16"

	smb2 "github.com/oiweiwei/go-smb2.fork"
)

// The music here is made up.

// challenge is a server's first answer to the SESSION_SETUP: SPNEGO's
// negTokenResp of an NTLM CHALLENGE, as go-smb2's sources record one.
var challenge, _ = hex.DecodeString(strings.Join(strings.Fields(`
a1 81 ca 30 81 c7 a0 03 0a 01 01 a1 0c 06 0a 2b 06 01 04 01 82 37 02 02 0a a2 81 b1 04 81 ae
4e 54 4c 4d 53 53 50 00 02 00 00 00 10 00 10 00 38 00 00 00 35 82 89 62 a9 d9 c9 2c f4 15 2e 98
00 00 00 00 00 00 00 00 66 00 66 00 48 00 00 00 06 01 b0 1d 0f 00 00 00 46 00 41 00 4b 00 45 00
52 00 55 00 4e 00 45 00 01 00 10 00 46 00 41 00 4b 00 45 00 52 00 55 00 4e 00 45 00 02 00 10 00
46 00 41 00 4b 00 45 00 52 00 55 00 4e 00 45 00 03 00 1c 00 66 00 61 00 6b 00 65 00 72 00 75 00
6e 00 65 00 2e 00 6c 00 6f 00 63 00 61 00 6c 00 04 00 0a 00 6c 00 6f 00 63 00 61 00 6c 00 07 00
08 00 00 76 b9 15 16 c2 d1 01 00 00 00 00`), ""))

// remote is a connection whose far end is at addr, as a TCP socket's.
type remote struct {
	net.Conn
	addr net.Addr
}

func (r remote) RemoteAddr() net.Addr { return r.addr }

// at is the address of a server of the local network, and away one off
// it.
var (
	at   = &net.TCPAddr{IP: net.IPv4(192, 168, 1, 10), Port: 445}
	away = &net.TCPAddr{IP: net.IPv4(93, 184, 215, 14), Port: 445}
)

// server is an SMB server of the test's, on the far end of each connection
// a client dials: answer is told each request, and answers it, or nothing
// of a nil answer. got keeps what the server was sent.
type server struct {
	addr   net.Addr
	answer func(req []byte) []byte

	mu  sync.Mutex
	got [][]byte
}

// dial is the client's Dial of s.
func (s *server) dial(t *testing.T) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		a, b := net.Pipe()
		deadline := time.Now().Add(20 * time.Second)
		a.SetDeadline(deadline)
		b.SetDeadline(deadline)
		t.Cleanup(func() { a.Close(); b.Close() })
		go s.serve(b)
		return remote{a, s.addr}, nil
	}
}

func (s *server) serve(c net.Conn) {
	defer c.Close()
	for {
		var head [4]byte
		if _, err := io.ReadFull(c, head[:]); err != nil {
			return
		}
		req := make([]byte, binary.BigEndian.Uint32(head[:])&0xFFFFFF)
		if _, err := io.ReadFull(c, req); err != nil {
			return
		}
		s.mu.Lock()
		s.got = append(s.got, req)
		s.mu.Unlock()
		if res := s.answer(req); res != nil {
			if _, err := c.Write(res); err != nil {
				return
			}
		}
	}
}

// sent is what the server was sent, of the commands cmds.
func (s *server) sent(cmds ...uint16) [][]byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out [][]byte
	for _, req := range s.got {
		if plain(req) && slices.Contains(cmds, le.Uint16(req[12:14])) {
			out = append(out, req)
		}
	}
	return out
}

// serving answers a NEGOTIATE with negotiate, and the SESSION_SETUP with
// the NTLM challenge, then final, of the sign-in's end: of the requests
// of other commands, it tells more.
func serving(negotiate []byte, final func(mid uint64) []byte, more func(req []byte) []byte) func([]byte) []byte {
	return func(req []byte) []byte {
		mid := le.Uint64(req[24:32])
		switch le.Uint16(req[12:14]) {
		case cmdNegotiate:
			return negotiate
		case cmdSessionSetup:
			if le.Uint64(req[40:48]) == 0 {
				return setupResponse(mid, 7, statusMoreProcessing, 0, challenge)
			}
			return final(mid)
		}
		if more != nil {
			return more(req)
		}
		return nil
	}
}

// guest211 is an answer of a server of SMB 2.1 that signs a session when
// asked, without large reads.
func guest211() []byte {
	f := negotiateResponse(dialect210, 0)
	le.PutUint16(f[4+headerSize+2:], 1) // signing enabled, not required
	le.PutUint32(f[4+headerSize+24:], 0)
	return f
}

func testCtx(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// client is a client of cfg's share through s.
func client(t *testing.T, s *server, cfg Config) *Client {
	t.Helper()
	if cfg.Address.Host == "" {
		cfg.Address = Address{Host: "nas", Port: DefaultPort, Share: "music"}
	}
	cfg.Dial = s.dial(t)
	c, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

// TestClientOffNetwork signs in to no server off the local network that
// doesn't offer SMB 3.1.1 with encryption (#925): the NEGOTIATE asks for
// 3.1.1 alone, signed, and an answer without a cipher ends the connection
// before a SESSION_SETUP, and so the NTLM response, is sent.
func TestClientOffNetwork(t *testing.T) {
	for name, answer := range map[string][]byte{
		"no cipher": negotiateResponse(dialect311, 0, preauthSHA512()),
		"SMB 2.1":   negotiateResponse(dialect210, 0),
		"a refusal": frame(append(header(cmdNegotiate, 0xC00000BB, true, false, 0, 0), 9, 0, 0, 0, 0, 0, 0, 0, 0)),
	} {
		t.Run(name, func(t *testing.T) {
			s := &server{addr: away, answer: serving(answer, nil, nil)}
			c := client(t, s, Config{User: "alice", Password: "sesame"})
			if _, err := c.Stat(testCtx(t), ""); !errors.Is(err, ErrUnencrypted) {
				t.Fatalf("Stat = %v", err)
			}
			neg := s.sent(cmdNegotiate)
			if len(neg) != 1 {
				t.Fatalf("%d NEGOTIATEs", len(neg))
			}
			body := neg[0][headerSize:]
			if n := le.Uint16(body[2:4]); n != 1 || le.Uint16(body[36:38]) != dialect311 {
				t.Errorf("the NEGOTIATE asks for %d dialects, the first %#x", n, le.Uint16(body[36:38]))
			}
			if le.Uint16(body[4:6])&2 == 0 {
				t.Error("the NEGOTIATE doesn't require signing")
			}
			if setup := s.sent(cmdSessionSetup); len(setup) > 0 {
				t.Errorf("%d SESSION_SETUPs went", len(setup))
			}
		})
	}
}

// TestClientGuestTurned refuses the sign-in of a user the server lets in
// as a guest, as one that maps a wrong password to its guest does; the
// sign-in names the user, never the computer.
func TestClientGuestTurned(t *testing.T) {
	final := func(mid uint64) []byte { return setupResponse(mid, 7, statusSuccess, sessionGuest, nil) }
	s := &server{addr: at, answer: serving(negotiateResponse(dialect210, 0), final, nil)}
	c := client(t, s, Config{User: `WORKGROUP\alice`, Password: "sesame"})
	if _, err := c.Stat(testCtx(t), ""); !errors.Is(err, ErrGuestOnly) {
		t.Fatalf("Stat = %v", err)
	}
	setup := s.sent(cmdSessionSetup)
	if len(setup) != 2 || !bytes.Contains(setup[1], utf16le("alice")) || !bytes.Contains(setup[1], utf16le("WORKGROUP")) {
		t.Fatalf("the sign-in doesn't name alice of WORKGROUP")
	}
	if !bytes.Contains(setup[1], utf16le("cifs/nas")) {
		t.Error("the sign-in doesn't name the server's SPN")
	}
	if host, err := os.Hostname(); err == nil && host != "" {
		for _, req := range s.sent(cmdNegotiate, cmdSessionSetup) {
			low := bytes.ToLower(req)
			if bytes.Contains(low, []byte(strings.ToLower(host))) || bytes.Contains(low, utf16le(strings.ToLower(host))) {
				t.Errorf("the sign-in names the computer, %s", host)
			}
		}
	}
}

func utf16le(s string) []byte {
	var b []byte
	for _, r := range utf16.Encode([]rune(s)) {
		b = le.AppendUint16(b, r)
	}
	return b
}

// TestClientRefusals tells a password refused, a guest off the local
// network, which dials nothing past the socket, and a server that isn't
// SMB 2 or 3.
func TestClientRefusals(t *testing.T) {
	t.Run("a password refused", func(t *testing.T) {
		final := func(mid uint64) []byte {
			return frame(append(header(cmdSessionSetup, statusLogonFailure, true, false, mid, 7), 9, 0, 0, 0, 0, 0, 0, 0, 0))
		}
		s := &server{addr: at, answer: serving(negotiateResponse(dialect210, 0), final, nil)}
		if _, err := client(t, s, Config{User: "alice", Password: "wrong"}).Stat(testCtx(t), ""); !errors.Is(err, ErrRefused) {
			t.Errorf("Stat = %v", err)
		}
	})
	t.Run("a guest refused", func(t *testing.T) {
		// As a server that lets no guest in answers, or one that signs
		// every session, which a guest's can't be.
		for name, final := range map[string]func(uint64) []byte{
			"by its status": func(mid uint64) []byte {
				return frame(append(header(cmdSessionSetup, statusLogonFailure, true, false, mid, 7), 9, 0, 0, 0, 0, 0, 0, 0, 0))
			},
			"by its signing": func(mid uint64) []byte { return setupResponse(mid, 7, statusSuccess, 0, nil) },
		} {
			answer := guest211()
			if name == "by its signing" {
				answer = negotiateResponse(dialect210, 0) // signing required
			}
			s := &server{addr: at, answer: serving(answer, final, nil)}
			_, err := client(t, s, Config{Guest: true}).Stat(testCtx(t), "")
			if !errors.Is(err, ErrGuestRefused) || errors.Is(err, ErrRefused) {
				t.Errorf("%s: Stat = %v", name, err)
			}
		}
	})
	t.Run("a guest's first sign-in answer", func(t *testing.T) {
		// A server that signs no session answers the first SESSION_SETUP
		// with a status of its own, which the library fails with: a
		// refusal is a guest refused, a busy server isn't.
		for status, refused := range map[uint32]bool{statusAccessDenied: true, 0xC000009A: false} {
			s := &server{addr: at, answer: func(req []byte) []byte {
				switch le.Uint16(req[12:14]) {
				case cmdNegotiate:
					return guest211()
				case cmdSessionSetup:
					return frame(append(header(cmdSessionSetup, status, true, false, le.Uint64(req[24:32]), 0), errorBody()...))
				}
				return nil
			}}
			_, err := client(t, s, Config{Guest: true}).Stat(testCtx(t), "")
			if errors.Is(err, ErrGuestRefused) != refused || errors.Is(err, ErrRefused) {
				t.Errorf("%#x: Stat = %v", status, err)
			}
			if !refused && !errors.Is(err, ErrNotSMB) {
				t.Errorf("%#x: Stat = %v, not ErrNotSMB", status, err)
			}
		}
	})
	t.Run("a guest off the local network", func(t *testing.T) {
		s := &server{addr: away, answer: serving(guest211(), nil, nil)}
		if _, err := client(t, s, Config{Guest: true}).Stat(testCtx(t), ""); !errors.Is(err, ErrGuestOff) {
			t.Errorf("Stat = %v", err)
		}
		if got := s.sent(cmdNegotiate); len(got) > 0 {
			t.Error("a guest's NEGOTIATE went off the local network")
		}
	})
	t.Run("not SMB", func(t *testing.T) {
		s := &server{addr: at, answer: func([]byte) []byte { return []byte("HTTP/1.1 400 Bad Request\r\n\r\n") }}
		if _, err := client(t, s, Config{User: "alice", Password: "sesame"}).Stat(testCtx(t), ""); !errors.Is(err, ErrNotSMB) {
			t.Errorf("Stat = %v", err)
		}
	})
}

// TestClientMalformed has the library read each malformed answer to its
// NEGOTIATE through the guard: each fails the dial, as a server that isn't
// SMB 2 or 3, and none crashes the receiver, which a frame cut short would
// without the guard.
func TestClientMalformed(t *testing.T) {
	for name, f := range malformed() {
		t.Run(name, func(t *testing.T) {
			s := &server{addr: at, answer: serving(f, nil, nil)}
			c := client(t, s, Config{User: "alice", Password: "sesame"})
			if _, err := c.Stat(testCtx(t), ""); !errors.Is(err, ErrNotSMB) {
				t.Errorf("Stat = %v", err)
			}
		})
	}
}

// TestDialer signs in as the user typed, NTLMv2 of the user, the domain
// and the password alone: signed and encrypted when the server can, but a
// guest's, and of SMB 3.1.1 alone off the local network.
func TestDialer(t *testing.T) {
	c, _ := New(Config{Address: Address{Host: "nas", Share: "music"}, User: `HOME\alice`, Password: "sesame"})
	d := c.dialer(true)
	n := d.Negotiator
	if !n.RequireMessageSigning || !n.UseMessageEncryption || n.SpecifiedDialect != 0 {
		t.Errorf("on the local network: %+v", n)
	}
	if c.dialer(false).Negotiator.SpecifiedDialect != dialect311 {
		t.Error("off it, not SMB 3.1.1 alone")
	}
	if i := d.Initiator.(*smb2.NTLMInitiator); i.User != "alice" || i.Domain != "HOME" || i.Password != "sesame" ||
		i.Workstation != "" || i.TargetSPN != "cifs/nas" || i.Hash != nil {
		t.Errorf("the sign-in: %+v", i)
	}
	g, _ := New(Config{Address: Address{Host: "nas", Share: "music"}, Guest: true, Password: "kept"})
	gd := g.dialer(true)
	if gd.Negotiator.RequireMessageSigning || gd.Negotiator.UseMessageEncryption {
		t.Errorf("a guest's: %+v", gd.Negotiator)
	}
	if i := gd.Initiator.(*smb2.NTLMInitiator); i.User != "Guest" || i.Password != "" {
		t.Errorf("a guest's sign-in: %+v", i)
	}
}

// fakeShare is a guest's share of the test's server, music, of files,
// their names with backslashes: of SMB 2.1, unsigned, its reads of 64 KiB
// at most.
type fakeShare struct {
	files map[string][]byte
	mu    sync.Mutex
	open  map[uint64]string
	// listed are the handles listed already, which list no more.
	listed map[uint64]bool
	next   uint64
	reads  int
}

func newFakeShare(files map[string][]byte) *fakeShare {
	return &fakeShare{files: files, open: map[uint64]string{}, listed: map[uint64]bool{}, next: 1}
}

// dir reports whether name is a folder of the share: "" or one a file is
// in.
func (f *fakeShare) dir(name string) bool {
	if name == "" {
		return true
	}
	for p := range f.files {
		if strings.HasPrefix(p, name+`\`) {
			return true
		}
	}
	return false
}

func errorBody() []byte { return []byte{9, 0, 0, 0, 0, 0, 0, 0, 0} }

func (f *fakeShare) answer(req []byte) []byte {
	cmd, mid, body := le.Uint16(req[12:14]), le.Uint64(req[24:32]), req[headerSize:]
	reply := func(status uint32, b []byte) []byte {
		h := header(cmd, status, true, false, mid, 7)
		le.PutUint32(h[36:40], 1)
		return frame(append(h, b...))
	}
	text := func(off, n uint16) string {
		b := req[off : off+n]
		u := make([]uint16, len(b)/2)
		for i := range u {
			u[i] = le.Uint16(b[2*i:])
		}
		return string(utf16.Decode(u))
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	switch cmd {
	case cmdTreeConnect:
		if !strings.EqualFold(text(le.Uint16(body[4:6]), le.Uint16(body[6:8])), `\\nas\music`) {
			return reply(statusBadNetworkName, errorBody())
		}
		b := make([]byte, 16)
		le.PutUint16(b[0:2], 16)
		b[2] = 1
		return reply(0, b)
	case 5: // CREATE
		name := text(le.Uint16(body[44:46]), le.Uint16(body[46:48]))
		data, file := f.files[name]
		if !file && !f.dir(name) {
			return reply(0xC0000034, errorBody()) // STATUS_OBJECT_NAME_NOT_FOUND
		}
		id := f.next
		f.next++
		f.open[id] = name
		b := make([]byte, 89)
		le.PutUint16(b[0:2], 89)
		le.PutUint64(b[24:32], filetime(2026))
		le.PutUint64(b[32:40], filetime(2026))
		le.PutUint64(b[48:56], uint64(len(data)))
		le.PutUint32(b[56:60], attrs(file))
		le.PutUint64(b[64:72], id)
		return reply(0, b)
	case 6: // CLOSE
		delete(f.open, le.Uint64(body[8:16]))
		b := make([]byte, 60)
		le.PutUint16(b[0:2], 60)
		return reply(0, b)
	case 0x0E: // QUERY_DIRECTORY
		id := le.Uint64(body[8:16])
		dir, ok := f.open[id]
		if !ok || f.listed[id] {
			return reply(0x80000006, errorBody()) // STATUS_NO_MORE_FILES
		}
		f.listed[id] = true
		var out []byte
		seen := map[string]bool{}
		names := []string{".", ".."}
		for p := range f.files {
			rest, ok := strings.CutPrefix(p, dir+`\`)
			if dir == "" {
				rest, ok = p, true
			}
			if !ok {
				continue
			}
			name, _, _ := strings.Cut(rest, `\`)
			if !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
		slices.Sort(names[2:])
		for i, name := range names {
			full := strings.TrimPrefix(dir+`\`+name, `\`)
			data, file := f.files[full]
			n := utf16le(name)
			e := make([]byte, 64+len(n))
			le.PutUint64(e[24:32], filetime(2025))
			le.PutUint64(e[32:40], filetime(2026))
			le.PutUint64(e[40:48], uint64(len(data)))
			le.PutUint32(e[56:60], attrs(file))
			le.PutUint32(e[60:64], uint32(len(n)))
			copy(e[64:], n)
			if i < len(names)-1 {
				for len(e)%8 != 0 {
					e = append(e, 0)
				}
				le.PutUint32(e[0:4], uint32(len(e)))
			}
			out = append(out, e...)
		}
		b := make([]byte, 8)
		le.PutUint16(b[0:2], 9)
		le.PutUint16(b[2:4], headerSize+8)
		le.PutUint32(b[4:8], uint32(len(out)))
		return reply(0, append(b, out...))
	case 0x10: // QUERY_INFO of FileAllInformation
		name := f.open[le.Uint64(body[24:32])]
		data, file := f.files[name]
		info := make([]byte, 100)
		le.PutUint64(info[16:24], filetime(2026))
		le.PutUint64(info[24:32], filetime(2026))
		le.PutUint32(info[32:36], attrs(file))
		le.PutUint64(info[48:56], uint64(len(data)))
		b := make([]byte, 8)
		le.PutUint16(b[0:2], 9)
		le.PutUint16(b[2:4], headerSize+8)
		le.PutUint32(b[4:8], uint32(len(info)))
		return reply(0, append(b, info...))
	case 8: // READ
		data := f.files[f.open[le.Uint64(body[16:24])]]
		n, off := int64(le.Uint32(body[4:8])), int64(le.Uint64(body[8:16]))
		if off >= int64(len(data)) {
			return reply(0xC0000011, errorBody()) // STATUS_END_OF_FILE
		}
		f.reads++
		part := data[off:min(off+n, int64(len(data)))]
		b := make([]byte, 16)
		le.PutUint16(b[0:2], 17)
		b[2] = headerSize + 16
		le.PutUint32(b[4:8], uint32(len(part)))
		return reply(0, append(b, part...))
	}
	return reply(0xC00000BB, errorBody()) // STATUS_NOT_SUPPORTED
}

// filetime is a time of change in year, as SMB tells times.
func filetime(year int) uint64 {
	return uint64(time.Date(year, 3, 1, 0, 0, 0, 0, time.UTC).UnixNano()/100) + 116444736000000000
}

func attrs(file bool) uint32 {
	if file {
		return 0x80
	}
	return 0x10
}

// TestClientShare reads a guest's share through the library, as a scan
// and the player do: a look at its folder, its listings, of names a share
// may hold alone, and a file's head and tail in blocks; a file not there
// is fs.ErrNotExist, and a share not there ErrNoShare.
func TestClientShare(t *testing.T) {
	song := bytes.Repeat([]byte("fLaC tide "), 70000) // 700 kB
	share := newFakeShare(map[string][]byte{
		`Albums\Tide\01 Slow Tide.flac`:      song,
		`Albums\Tide\02 Low Water.flac`:      []byte("fLaC water"),
		`Albums\Tide\cover.jpg`:              []byte("jpeg"),
		`Albums\Tide\notes.txt:secret`:       []byte("a stream of another"),
		`Albums\Gulls\03 Gulls at Noon.flac`: []byte("fLaC gulls"),
	})
	s := &server{addr: at, answer: serving(guest211(), func(mid uint64) []byte {
		return setupResponse(mid, 7, statusSuccess, sessionGuest, nil)
	}, share.answer)}
	c := client(t, s, Config{Address: Address{Host: "nas", Share: "music", Path: "Albums"}, Guest: true})
	ctx := testCtx(t)
	if it, err := c.Stat(ctx, ""); err != nil || !it.Dir {
		t.Fatalf("Stat = %+v, %v", it, err)
	}
	dirs, err := c.List(ctx, "")
	if err != nil || len(dirs) != 2 || dirs[0].Path != "Gulls" || !dirs[0].Dir || dirs[1].Path != "Tide" {
		t.Fatalf("List = %+v, %v", dirs, err)
	}
	items, err := c.List(ctx, "Tide")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, it := range items {
		names = append(names, it.Path)
	}
	if !slices.Equal(names, []string{"Tide/01 Slow Tide.flac", "Tide/02 Low Water.flac", "Tide/cover.jpg"}) {
		t.Fatalf("List = %q", names)
	}
	if it := items[0]; it.Dir || it.Size != int64(len(song)) || it.Modified.Year() != 2025 || it.ETag == "" {
		t.Errorf("the song's item = %+v", it)
	}

	f, err := c.Open(ctx, "Tide/01 Slow Tide.flac", -1)
	if err != nil {
		t.Fatal(err)
	}
	if f.Size() != int64(len(song)) {
		t.Errorf("Size = %d", f.Size())
	}
	head := make([]byte, 4)
	if _, err := f.ReadAt(head, 0); err != nil || string(head) != "fLaC" {
		t.Errorf("the head = %q, %v", head, err)
	}
	tail := make([]byte, 10)
	if n, err := f.ReadAt(tail, int64(len(song))-10); n != 10 || string(tail) != "fLaC tide " || err != nil && err != io.EOF {
		t.Errorf("the tail = %q, %d, %v", tail, n, err)
	}
	got, err := io.ReadAll(f)
	f.Close()
	if err != nil || !bytes.Equal(got, song) {
		t.Fatalf("read %d bytes of %d, %v", len(got), len(song), err)
	}
	share.mu.Lock()
	open := len(share.open)
	share.mu.Unlock()
	if open != 0 {
		t.Errorf("%d handles left open", open)
	}

	if _, err := c.Open(ctx, "Tide/04 Spring Rain.flac", 10); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Open of a file not there = %v", err)
	}
	if _, err := c.Stat(ctx, "Tide/../../etc"); !errors.Is(err, fs.ErrInvalid) {
		t.Errorf("Stat of a path out of the folder = %v", err)
	}
	other := client(t, s, Config{Address: Address{Host: "nas", Share: "films"}, Guest: true})
	if _, err := other.Stat(ctx, ""); !errors.Is(err, ErrNoShare) || !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Stat of another share = %v", err)
	}
}

// TestClientListBound reads a listing in batches, up to maxItems.
func TestClientListBound(t *testing.T) {
	batch, most := listBatch, maxItems
	listBatch, maxItems = 2, 3
	t.Cleanup(func() { listBatch, maxItems = batch, most })
	files := map[string][]byte{}
	for _, n := range []string{"a", "b", "c", "d"} {
		files[`Albums\`+n+".flac"] = []byte("fLaC")
	}
	share := newFakeShare(files)
	s := &server{addr: at, answer: serving(guest211(), func(mid uint64) []byte {
		return setupResponse(mid, 7, statusSuccess, sessionGuest, nil)
	}, share.answer)}
	c := client(t, s, Config{Address: Address{Host: "nas", Share: "music"}, Guest: true})
	if _, err := c.List(testCtx(t), "Albums"); !errors.Is(err, ErrTooBig) {
		t.Errorf("List = %v", err)
	}
	maxItems = 4
	if items, err := c.List(testCtx(t), "Albums"); err != nil || len(items) != 4 {
		t.Errorf("List = %d items, %v", len(items), err)
	}
}

// TestLive reads a share of a real server, when MIXMUSIC_SMB_TEST_URL
// names its folder, as smb://user@host/share/path, its password in
// MIXMUSIC_SMB_TEST_PASSWORD: it lists the folder, and reads the head and
// the tail of its first file.
func TestLive(t *testing.T) {
	raw := os.Getenv("MIXMUSIC_SMB_TEST_URL")
	if raw == "" {
		t.Skip("MIXMUSIC_SMB_TEST_URL names no share")
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	user := u.User.Username()
	u.User = nil
	a, err := Parse(u.String())
	if err != nil {
		t.Fatal(err)
	}
	c, err := New(Config{Address: a, User: user, Password: os.Getenv("MIXMUSIC_SMB_TEST_PASSWORD"), Guest: user == ""})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	items, err := c.List(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d items", len(items))
	for _, it := range items {
		if it.Dir {
			continue
		}
		f, err := c.Open(ctx, it.Path, it.Size)
		if err != nil {
			t.Fatal(err)
		}
		head, tail := make([]byte, 16), make([]byte, 16)
		_, herr := f.ReadAt(head, 0)
		_, terr := f.ReadAt(tail, max(f.Size()-16, 0))
		f.Close()
		if herr != nil && herr != io.EOF || terr != nil && terr != io.EOF {
			t.Fatalf("%s: %v, %v", it.Path, herr, terr)
		}
		t.Logf("%s: %d bytes, %q…%q", it.Path, f.Size(), head, tail)
		break
	}
}

// TestClientOpenBounded gives up a file whose server opens it but never
// tells its size, within the calls' deadline: a scan reading it isn't held
// for good.
func TestClientOpenBounded(t *testing.T) {
	old := callTimeout
	callTimeout = time.Second
	t.Cleanup(func() { callTimeout = old })
	share := newFakeShare(map[string][]byte{`a.flac`: []byte("fLaC song")})
	s := &server{addr: at, answer: serving(guest211(), func(mid uint64) []byte {
		return setupResponse(mid, 7, statusSuccess, sessionGuest, nil)
	}, func(req []byte) []byte {
		if le.Uint16(req[12:14]) == 0x10 { // QUERY_INFO
			return nil
		}
		return share.answer(req)
	})}
	c := client(t, s, Config{Address: Address{Host: "nas", Share: "music"}, Guest: true})
	done := make(chan error, 1)
	go func() {
		_, err := c.Open(context.Background(), "a.flac", 9)
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Error("Open of a file of no size told succeeded")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Open still waits, past its deadline")
	}
}
