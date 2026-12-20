// Package smb reads a folder of music on an SMB 2 or 3 server, as a NAS's
// or a Windows computer's shared folder, for the network folders of music
// (#925): what a folder holds, and the bytes of a file, with the SMB client
// of github.com/oiweiwei/go-smb2.fork, in Go, on a connection MixMusic
// dials itself. Nothing goes through the system's own SMB client: no path
// of a share is opened, statted or mounted as a file of the computer, and
// the sign-in is NTLMv2's of the user, the domain and the password the user
// typed alone, never the computer's account, nor its name.
//
// It trusts no answer of the server: each frame passes the guard
// (guard.go) before the library reads it, the library's decoding that runs
// on the caller's goroutine is recovered from, a listing is read in
// batches up to a bound, and names a listing gives are kept to those of a
// share's files. A user's session is always signed, and encrypted when the
// server can; off the local network, it must be SMB 3.1.1 and encrypted.
package smb

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/netip"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	smb2 "github.com/oiweiwei/go-smb2.fork"

	"github.com/fzn0x/mixmusic/internal/blockfile"
	"github.com/fzn0x/mixmusic/internal/listenbrainz"
)

// What a server may make the client read or wait for: callTimeout bounds
// a call, a look, a listing or a block of a file, idleTimeout how long a
// session stays without a call, listBatch the items a listing reads at
// once and maxItems those of a folder.
var (
	callTimeout = 30 * time.Second
	idleTimeout = 2 * time.Minute
	listBatch   = 1024
	maxItems    = 50000
)

// Config is how a Client reaches its folder.
type Config struct {
	Address Address
	// User is the user name, as "alice", "WORKGROUP\alice" or
	// "alice@example.com"; Password its password. A guest's, Guest set,
	// sends neither.
	User, Password string
	Guest          bool
	// Dial connects to the server, as net.Dialer does: the system's when
	// nil.
	Dial func(ctx context.Context, network, address string) (net.Conn, error)
}

// Item is a file or a folder of a share.
type Item struct {
	// Path is its path in the folder, with slashes.
	Path string
	Dir  bool
	// Size is a file's size in bytes, -1 of a folder; Modified its last
	// write; ETag tells its versions apart, of its time of change and its
	// size.
	Size     int64
	Modified time.Time
	ETag     string
}

// Client reads the folder of a share. Its session is dialled at its first
// call, dialled again after it broke, and closed once idle. It is safe
// for concurrent use.
type Client struct {
	cfg  Config
	dial func(ctx context.Context, network, address string) (net.Conn, error)

	// dialing lets one call dial at a time.
	dialing chan struct{}

	mu     sync.Mutex
	s      *session
	idle   *time.Timer
	closed bool
}

// session is a connection signed in to the share.
type session struct {
	guard *Guard
	smb   *smb2.Session
	share *smb2.Share
	// busy counts the calls under way, and dead is set once the session
	// broke: both under the client's mu.
	busy int
	dead bool
}

// New returns a client of the folder cfg names.
func New(cfg Config) (*Client, error) {
	if cfg.Address.Host == "" || !validName(cfg.Address.Share) || cfg.Address.Path != "" && !validPath(cfg.Address.Path) {
		return nil, ErrAddress
	}
	c := &Client{cfg: cfg, dial: cfg.Dial, dialing: make(chan struct{}, 1)}
	if c.dial == nil {
		d := &net.Dialer{Timeout: callTimeout, KeepAlive: 30 * time.Second}
		c.dial = d.DialContext
	}
	return c, nil
}

// validPath reports whether p, a path with slashes, is of names alone.
func validPath(p string) bool {
	for part := range strings.SplitSeq(p, "/") {
		if !validName(part) {
			return false
		}
	}
	return true
}

// name is the name in the share of p, a path in the folder: "" for the
// folder of the share itself.
func (c *Client) name(p string) (string, error) {
	if p != "" && !validPath(p) {
		return "", fmt.Errorf("smb: not a path in the folder: %q: %w", p, fs.ErrInvalid)
	}
	return strings.ReplaceAll(strings.Trim(path.Join(c.cfg.Address.Path, p), "/"), "/", `\`), nil
}

// Close closes the session, and the client: a call after fails.
func (c *Client) Close() error {
	c.mu.Lock()
	s := c.s
	c.s, c.closed = nil, true
	if c.idle != nil {
		c.idle.Stop()
	}
	c.mu.Unlock()
	if s != nil {
		s.guard.Close()
	}
	return nil
}

// Stat looks at the file or the folder at p, a path in the folder: "" for
// the folder itself.
func (c *Client) Stat(ctx context.Context, p string) (Item, error) {
	name, err := c.name(p)
	if err != nil {
		return Item{}, err
	}
	var it Item
	err = c.do(ctx, func(ctx context.Context, s *session) error {
		fi, err := s.share.WithContext(ctx).Stat(name)
		if err != nil {
			return err
		}
		it = itemOf(p, fi)
		return nil
	})
	return it, err
}

// List lists the folder at p, a path in the folder: of the items whose
// names a share's files may have, at most maxItems of them.
func (c *Client) List(ctx context.Context, p string) ([]Item, error) {
	name, err := c.name(p)
	if err != nil {
		return nil, err
	}
	var items []Item
	err = c.do(ctx, func(ctx context.Context, s *session) error {
		items = items[:0]
		d, err := s.share.WithContext(ctx).Open(name)
		if err != nil {
			return err
		}
		defer d.Close()
		for read := 0; ; {
			fis, err := d.Readdir(listBatch)
			read += len(fis)
			if read > maxItems {
				return ErrTooBig
			}
			for _, fi := range fis {
				if validName(fi.Name()) {
					items = append(items, itemOf(path.Join(p, fi.Name()), fi))
				}
			}
			if errors.Is(err, io.EOF) || err == nil && len(fis) < listBatch {
				return nil
			}
			if err != nil {
				return err
			}
		}
	})
	if err != nil {
		return nil, err
	}
	return items, nil
}

// itemOf is fi, at p, as an Item.
func itemOf(p string, fi fs.FileInfo) Item {
	it := Item{Path: p, Dir: fi.IsDir(), Size: fi.Size(), Modified: fi.ModTime()}
	if it.Dir {
		it.Size = -1
	}
	changed := fi.ModTime()
	if st, ok := fi.Sys().(*smb2.FileStat); ok && !st.ChangeTime.IsZero() {
		changed = st.ChangeTime
	}
	if !it.Dir {
		it.ETag = strconv.FormatInt(changed.UnixNano(), 10) + "-" + strconv.FormatInt(it.Size, 10)
	}
	return it
}

// Open opens the file at p, a path in the folder, to read: its blocks are
// read as a scan or the player asks for them (blockfile). size is what a
// listing told; the file's own, as it's opened now, wins.
func (c *Client) Open(ctx context.Context, p string, size int64) (*blockfile.File, error) {
	name, err := c.name(p)
	if err != nil || name == "" || p == "" {
		return nil, fmt.Errorf("smb: not a path in the folder: %q: %w", p, fs.ErrInvalid)
	}
	f := &file{c: c, name: name, size: size}
	if _, _, err := f.fetch(ctx, 0, 0); err != nil {
		f.close()
		return nil, err
	}
	return blockfile.New(ctx, f.size, f.fetch, f.close), nil
}

// file is a file of the share, as its blocks are read: its handle is of a
// session, and opened again on the next once that one broke.
type file struct {
	c    *Client
	name string

	mu   sync.Mutex
	size int64
	of   *session
	h    *smb2.File
	// stop stops the handle's calls, as one that outlived its call's
	// deadline does: the handle is dropped then, for the server to free
	// with its session.
	stop context.CancelFunc
}

// fetch reads n bytes of the file from off, opening it first when it isn't
// open on the client's session: of n 0, it opens it alone.
func (f *file) fetch(ctx context.Context, off, n int64) ([]byte, int64, error) {
	var data []byte
	err := f.c.do(ctx, func(ctx context.Context, s *session) error {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.h == nil || f.of != s {
			f.dropLocked()
			hctx, stop := context.WithCancel(context.Background())
			h, err := bounded(ctx, stop, func() (*smb2.File, error) { return s.share.WithContext(hctx).Open(f.name) })
			if err != nil {
				stop()
				return err
			}
			fi, err := bounded(ctx, stop, func() (fs.FileInfo, error) { return h.Stat() })
			if err != nil {
				closeHandle(h, stop)
				return err
			}
			if fi.IsDir() {
				closeHandle(h, stop)
				return fmt.Errorf("smb: %q is a folder: %w", f.name, fs.ErrNotExist)
			}
			f.of, f.h, f.stop, f.size = s, h, stop, fi.Size()
		}
		if n <= 0 || off >= f.size {
			return nil
		}
		buf := make([]byte, min(n, f.size-off))
		h := f.h
		m, err := bounded(ctx, f.stop, func() (int, error) { return h.ReadAt(buf, off) })
		if ctx.Err() != nil {
			// Its read may answer later: the handle isn't read again.
			f.dropLocked()
		}
		data = buf[:max(m, 0)]
		if errors.Is(err, io.EOF) {
			return nil
		}
		return err
	})
	f.mu.Lock()
	size := f.size
	f.mu.Unlock()
	return data, size, err
}

// bounded runs fn, of a handle whose calls stop calls, until ctx ends,
// which stops them.
func bounded[T any](ctx context.Context, stop context.CancelFunc, fn func() (T, error)) (T, error) {
	end := context.AfterFunc(ctx, stop)
	defer end()
	return fn()
}

// dropLocked forgets the handle, closing it when its session is alive.
// Its caller holds mu.
func (f *file) dropLocked() {
	h, stop, s := f.h, f.stop, f.of
	f.h, f.stop, f.of = nil, nil, nil
	if h == nil {
		return
	}
	f.c.mu.Lock()
	alive := !s.dead && f.c.s == s
	f.c.mu.Unlock()
	if alive {
		closeHandle(h, stop)
	}
	stop()
}

// closeHandle closes h, whose calls stop stops, within a moment, or leaves
// it for the server to free with its session: then stops its calls.
func closeHandle(h *smb2.File, stop context.CancelFunc) {
	t := time.AfterFunc(5*time.Second, stop)
	recovered(func() error { return h.Close() })
	t.Stop()
	stop()
}

// close closes the file's handle.
func (f *file) close() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.dropLocked()
}

// do runs fn with a session, within callTimeout: the one kept, else one
// dialled now. A session the call broke is closed; one kept from before
// that broke, as a server closes an idle one, is dialled again once.
func (c *Client) do(ctx context.Context, fn func(ctx context.Context, s *session) error) error {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	for retried := false; ; retried = true {
		s, fresh, err := c.session(ctx)
		if err != nil {
			return err
		}
		err = recovered(func() error { return fn(ctx, s) })
		broke := c.release(ctx, s, err)
		if err == nil {
			return nil
		}
		if broke && !fresh && !retried && ctx.Err() == nil {
			continue
		}
		return c.callErr(ctx, s.guard, err, false)
	}
}

// recovered runs fn, which decodes the server's answers in the library: a
// panic of an answer it can't read is an error of the connection.
func recovered(fn func() error) (err error) {
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("%w: %v", errMalformed, v)
		}
	}()
	return fn()
}

// session returns the session kept, else one dialled now, fresh then.
func (c *Client) session(ctx context.Context) (*session, bool, error) {
	select {
	case c.dialing <- struct{}{}:
	case <-ctx.Done():
		return nil, false, ctx.Err()
	}
	defer func() { <-c.dialing }()
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil, false, net.ErrClosed
	}
	if s := c.s; s != nil && !s.dead {
		s.busy++
		c.mu.Unlock()
		return s, false, nil
	}
	c.mu.Unlock()
	s, err := c.dialSession(ctx)
	if err != nil {
		return nil, false, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		s.guard.Close()
		return nil, false, net.ErrClosed
	}
	c.s = s
	s.busy++
	return s, true, nil
}

// release ends a call of s, which err ended: a session it broke is closed,
// and one idle from then on closes after idleTimeout. It reports whether
// the call broke s.
func (c *Client) release(ctx context.Context, s *session, err error) bool {
	broke := err != nil && broken(ctx, s.guard, err)
	c.mu.Lock()
	defer c.mu.Unlock()
	s.busy--
	if broke && !s.dead {
		s.dead = true
		if c.s == s {
			c.s = nil
		}
		s.guard.Close()
	}
	if c.idle != nil {
		c.idle.Stop()
	}
	if !c.closed {
		c.idle = time.AfterFunc(idleTimeout, c.closeIdle)
	}
	return broke
}

// closeIdle closes the session no call uses.
func (c *Client) closeIdle() {
	c.mu.Lock()
	s := c.s
	if s == nil || s.busy > 0 {
		c.mu.Unlock()
		return
	}
	c.s, s.dead = nil, true
	c.mu.Unlock()
	s.guard.Close()
}

// broken reports whether err, of a call of a session guarded by g, broke
// the session: its connection failed, the guard refused it, an answer
// couldn't be read, the call outlived its deadline, or the server ended
// the session.
func broken(ctx context.Context, g *Guard, err error) bool {
	var te *smb2.TransportError
	var ie *smb2.InvalidResponseError
	var re *smb2.ResponseError
	switch {
	case g.Err() != nil, errors.As(err, &te), errors.As(err, &ie), errors.Is(err, errMalformed):
		return true
	case errors.As(err, &re):
		switch re.Code {
		case statusNetworkSessionExpired, statusUserSessionDeleted, statusNetworkNameDeleted:
			return true
		}
	}
	return errors.Is(ctx.Err(), context.DeadlineExceeded)
}

// The NTSTATUS codes (MS-ERREF) of the server's answers the client tells
// apart.
const (
	statusNoSuchFile            = 0xC000000F
	statusAccessDenied          = 0xC0000022
	statusObjectNameInvalid     = 0xC0000033
	statusNoSuchUser            = 0xC0000064
	statusWrongPassword         = 0xC000006A
	statusLogonFailure          = 0xC000006D
	statusAccountRestriction    = 0xC000006E
	statusInvalidLogonHours     = 0xC000006F
	statusInvalidWorkstation    = 0xC0000070
	statusPasswordExpired       = 0xC0000071
	statusAccountDisabled       = 0xC0000072
	statusBadNetworkPath        = 0xC00000BE
	statusNetworkNameDeleted    = 0xC00000C9
	statusBadNetworkName        = 0xC00000CC
	statusNotADirectory         = 0xC0000103
	statusLogonTypeNotGranted   = 0xC000015B
	statusAccountExpired        = 0xC0000193
	statusUserSessionDeleted    = 0xC0000203
	statusPasswordMustChange    = 0xC0000224
	statusAccountLockedOut      = 0xC0000234
	statusNetworkSessionExpired = 0xC000035C
)

// callErr is err, of a call, or of the dial when dialing is set, as the
// client tells it: the guard's reason first, then the server's refusals,
// what isn't there, and the connection's failures, as ConnError.
func (c *Client) callErr(ctx context.Context, g *Guard, err error, dialing bool) error {
	if g != nil {
		switch v := g.Err(); {
		case errors.Is(v, errMalformed):
			return fmt.Errorf("%w: %w", ErrNotSMB, err)
		case v != nil:
			return v
		}
	}
	// A guest's refused is a server that lets no guest in: of no password
	// to change.
	refused := ErrRefused
	if c.cfg.Guest {
		refused = ErrGuestRefused
	}
	var re *smb2.ResponseError
	if errors.As(err, &re) {
		switch code := re.Code; {
		case refusal(code):
			return fmt.Errorf("%w: %w", refused, err)
		case code == statusBadNetworkName, code == statusBadNetworkPath:
			return fmt.Errorf("%w: %w", ErrNoShare, err)
		case code == statusNoSuchFile, code == statusObjectNameInvalid, code == statusNotADirectory:
			return fmt.Errorf("%w: %w", fs.ErrNotExist, err)
		}
	}
	switch {
	case errors.Is(err, fs.ErrPermission):
		return fmt.Errorf("%w: %w", refused, err)
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, ErrTooBig), errors.Is(err, fs.ErrInvalid):
		return err
	case ctx.Err() != nil:
		return fmt.Errorf("smb: %w", ctx.Err())
	}
	var te *smb2.TransportError
	var ie *smb2.InvalidResponseError
	switch {
	case errors.As(err, &te):
		return &ConnError{te.Err}
	case dialing && c.cfg.Guest && g != nil && errors.As(err, &ie) && guestRefused(g):
		// A server that signs every session, as a guest's can't be, or
		// that refused the sign-in's first step.
		return fmt.Errorf("%w: %w", ErrGuestRefused, err)
	case dialing && (errors.As(err, &ie) || errors.Is(err, errMalformed)):
		return fmt.Errorf("%w: %w", ErrNotSMB, err)
	case errors.As(err, &ie), errors.Is(err, errMalformed):
		return &ConnError{err}
	}
	return err
}

// refusal reports whether code is a server's refusal of the sign-in or of
// what it was asked.
func refusal(code uint32) bool {
	switch code {
	case statusLogonFailure, statusWrongPassword, statusNoSuchUser, statusAccountRestriction, statusInvalidLogonHours,
		statusInvalidWorkstation, statusPasswordExpired, statusAccountDisabled, statusLogonTypeNotGranted,
		statusAccountExpired, statusPasswordMustChange, statusAccountLockedOut, statusAccessDenied:
		return true
	}
	return false
}

// guestRefused reports whether a guest's dial through g failed as the
// server lets no guest in: of a server that signs every session, or of a
// refusal of the sign-in's first step, both of which the library fails
// with as an answer it can't read.
func guestRefused(g *Guard) bool {
	signs, status := g.guestRefusal()
	return signs || refusal(status)
}

// dialSession dials the server, has the guard check the connection, signs
// in and connects to the share.
func (c *Client) dialSession(ctx context.Context) (*session, error) {
	conn, err := c.dial(ctx, "tcp", c.cfg.Address.dialAddress())
	if err != nil {
		return nil, err
	}
	g := newGuard(conn, peerLocal(conn), c.cfg.Guest)
	if err := g.Err(); err != nil {
		return nil, err
	}
	var s *smb2.Session
	err = recovered(func() (err error) {
		s, err = c.dialer(g.local).DialContext(ctx, g)
		return err
	})
	if err == nil && !g.local && (s.NegotiatedDialect() != dialect311 || !g.Encrypts()) {
		err = ErrUnencrypted
	}
	var share *smb2.Share
	if err == nil {
		err = recovered(func() (err error) {
			share, err = s.WithContext(ctx).Mount(c.cfg.Address.tree())
			return err
		})
	}
	if err != nil {
		g.Close()
		if errors.Is(err, ErrUnencrypted) {
			return nil, err
		}
		return nil, c.callErr(ctx, g, err, true)
	}
	return &session{guard: g, smb: s, share: share}, nil
}

// dialer is the library's dialer of the client's sign-in, of a connection
// to the local network when local is set: always signed, and encrypted
// when the server can, but a guest's, which can be neither; off the local
// network, of SMB 3.1.1 alone. The sign-in names neither the computer, as
// Workstation, nor anything but what the user typed.
func (c *Client) dialer(local bool) *smb2.Dialer {
	n := smb2.Negotiator{RequireMessageSigning: !c.cfg.Guest, UseMessageEncryption: !c.cfg.Guest}
	if !local {
		n.SpecifiedDialect = dialect311
	}
	domain, user := SplitUser(c.cfg.User)
	password := c.cfg.Password
	if c.cfg.Guest {
		domain, password = "", ""
		if user == "" {
			user = "Guest"
		}
	}
	return &smb2.Dialer{Negotiator: n, Initiator: &smb2.NTLMInitiator{
		User: user, Password: password, Domain: domain, TargetSPN: "cifs/" + c.cfg.Address.Host,
	}}
}

// peerLocal reports whether conn reached an address of the local network,
// as its socket tells.
func peerLocal(conn net.Conn) bool {
	if a, ok := conn.RemoteAddr().(*net.TCPAddr); ok {
		ip, ok := netip.AddrFromSlice(a.IP)
		return ok && listenbrainz.LocalAddr(ip)
	}
	ap, err := netip.ParseAddrPort(conn.RemoteAddr().String())
	return err == nil && listenbrainz.LocalAddr(ap.Addr())
}
