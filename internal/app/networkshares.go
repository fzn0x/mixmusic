package app

// The network shares of the music folders (#925): a folder of music on a
// WebDAV server, as a NAS's, the user's files on a Nextcloud server, or a
// folder of an SMB share, which the library reads over the network without
// the system mounting it, as Settings › Playback › Music on this computer
// adds them. The settings keep each share's ID, kind, address and user,
// and whether an SMB share is read as a guest; its password is kept in the
// system's credential store under network-share-<id>, as the other
// sign-ins are, read once a scan first needs it, and a password changed
// rewrites that secret alone; a guest's keeps none. Plain http goes only to
// a server on the local network, as each connection to it is made; SMB
// unencrypted, and a guest's, likewise (internal/smb). The index reads each
// share as a music folder of its own (localfiles/share.go), on the timer
// of the folders on a network drive (localnetwork.go); its tracks play in
// the engine from the share, and from the offline cache once played whole
// (shareplay.go). Phones read their own folder of music alone: a share is
// a computer's.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/blockfile"
	"github.com/fzn0x/mixmusic/internal/listenbrainz"
	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/netdial"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/smb"
	"github.com/fzn0x/mixmusic/internal/webdav"
	"github.com/fzn0x/mixmusic/locales"
)

// shareSecret starts the key, in the system's credential store, of the
// password of a network share: "network-share-<id>".
const shareSecret = "network-share-"

// shareState is what the App keeps of the network shares: the connection
// to each, by its ID, as the settings have them.
type shareState struct {
	mu    sync.Mutex
	conns map[string]*shareConn
	// resolve stands in for the system's resolver, which tells whether
	// an address of plain http is on the local network, transport makes
	// the requests of https, and smb makes the client of an SMB share, as
	// smb.New does: tests give their own.
	resolve   listenbrainz.Resolver
	transport http.RoundTripper
	smb       func(cfg smb.Config) (shareClient, error)
}

// shareTransport makes the requests of the share at address. One of plain
// http dials only addresses of the local network, as it resolves its host
// for each connection, so that a computer moved to another network, or a
// name that resolves elsewhere now, sends the password unencrypted
// nowhere else; and never through a proxy, which would read it. One of
// https goes as the app's requests go.
func (a *App) shareTransport(address string) http.RoundTripper {
	if !plainShare(address) {
		return a.shares.transport
	}
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Proxy = nil
	t.DialContext = a.dialLocal
	return t
}

// dialLocal connects to address at its addresses of a local network
// alone, of the version of IP the settings keep to: a name of a NAS that
// resolves to a global IPv6 address too dials its local one, and an
// address, or a name, of none fails with errSharePlain, unconnected.
func (a *App) dialLocal(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	ips, err := a.shareAddrs(ctx, host)
	if err != nil {
		return nil, err
	}
	ips = slices.DeleteFunc(ips, func(ip netip.Addr) bool { return !listenbrainz.LocalAddr(ip) })
	if len(ips) == 0 {
		return nil, errSharePlain
	}
	family := netdial.CurrentFamily()
	ips = slices.DeleteFunc(ips, func(ip netip.Addr) bool {
		ip = ip.Unmap()
		return family == netdial.V4 && !ip.Is4() || family == netdial.V6 && !ip.Is6()
	})
	if len(ips) == 0 {
		return nil, &net.OpError{Op: "dial", Net: network, Err: errors.New("no address of the version of IP the settings keep to")}
	}
	d := net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}
	for _, ip := range ips {
		var c net.Conn
		if c, err = d.DialContext(ctx, network, net.JoinHostPort(ip.Unmap().String(), port)); err == nil {
			return c, nil
		}
	}
	return nil, err
}

// shareAddrs are the addresses of host, as the resolver tells them.
func (a *App) shareAddrs(ctx context.Context, host string) ([]netip.Addr, error) {
	if ip, err := netip.ParseAddr(host); err == nil {
		return []netip.Addr{ip}, nil
	}
	resolve := a.shares.resolve
	if resolve == nil {
		resolve = func(ctx context.Context, host string) ([]netip.Addr, error) {
			return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		}
	}
	ips, err := resolve(ctx, host)
	if err == nil && len(ips) == 0 {
		err = &net.DNSError{Err: "no addresses", Name: host, IsNotFound: true}
	}
	return ips, err
}

// sharePassword is how a share's password is kept.
type sharePassword struct {
	Password string `json:"password"`
}

// shareStore is where the password of the share of id is kept.
func (a *App) shareStore(id string) jsonSecret[sharePassword] {
	name := shareSecret + id
	s := newSecretStore(a.opts.DataDir, name, name+".json", name+".dpapi")
	if a.opts.ShareSecrets != nil {
		s.keep = a.opts.ShareSecrets
	}
	return jsonSecret[sharePassword]{s}
}

// shareConn is the connection to a share: its client, made the first time
// it's needed, with the password kept then.
type shareConn struct {
	a     *App
	share settings.NetworkShare

	mu sync.Mutex
	cl shareClient
	// closed is set once the connection closed, as its share went or
	// changed: it makes no client after.
	closed bool
	// lan is set once it's known whether the share's host is of the local
	// network, as local is.
	lan, local bool
}

// shareClient is the client of a share's server, of its kind: the index's
// calls of a share (localfiles.Share), and Close, which ends its
// connections.
type shareClient interface {
	Stat(ctx context.Context, p string) (localfiles.RemoteFile, error)
	List(ctx context.Context, p string) ([]localfiles.RemoteFile, error)
	Open(ctx context.Context, p string, size int64) (*blockfile.File, error)
	Close() error
}

// davClient is the client of a WebDAV share.
type davClient struct{ dav *webdav.Client }

func (d davClient) Stat(ctx context.Context, p string) (localfiles.RemoteFile, error) {
	it, err := d.dav.Stat(ctx, p)
	return remoteOf(it), err
}

func (d davClient) List(ctx context.Context, p string) ([]localfiles.RemoteFile, error) {
	items, err := d.dav.List(ctx, p)
	if err != nil {
		return nil, err
	}
	out := make([]localfiles.RemoteFile, len(items))
	for i, it := range items {
		out[i] = remoteOf(it)
	}
	return out, nil
}

func (d davClient) Open(ctx context.Context, p string, size int64) (*blockfile.File, error) {
	return d.dav.Open(ctx, p, size)
}

func (d davClient) Close() error {
	d.dav.HTTP().CloseIdleConnections()
	return nil
}

// newShareClient is the client of the share n, of its kind, signed in
// with password: an SMB share's dials the server as the settings dial,
// but a guest's, which dials addresses of the local network alone.
func (a *App) newShareClient(n settings.NetworkShare, password string) (shareClient, error) {
	if n.Kind != settings.ShareSMB {
		dav, err := webdav.New(n.Address, n.User, password, a.shareTransport(n.Address))
		if err != nil {
			return nil, err
		}
		return davClient{dav}, nil
	}
	addr, err := smb.Parse(n.Address)
	if err != nil {
		return nil, err
	}
	cfg := smb.Config{Address: addr, User: n.User, Password: password, Guest: n.Guest, Dial: netdial.Default.DialContext}
	if n.Guest {
		cfg.Password, cfg.Dial = "", a.dialGuest
	}
	if a.shares.smb != nil {
		return a.shares.smb(cfg)
	}
	c, err := smb.New(cfg)
	if err != nil {
		return nil, err
	}
	return smbClient{c}, nil
}

// dialGuest connects to address, of a guest's SMB share, at its addresses
// of the local network alone, as dialLocal does.
func (a *App) dialGuest(ctx context.Context, network, address string) (net.Conn, error) {
	c, err := a.dialLocal(ctx, network, address)
	if errors.Is(err, errSharePlain) {
		return nil, smb.ErrGuestOff
	}
	return c, err
}

// smbClient is the client of an SMB share.
type smbClient struct{ c *smb.Client }

func (s smbClient) Stat(ctx context.Context, p string) (localfiles.RemoteFile, error) {
	it, err := s.c.Stat(ctx, p)
	return smbRemote(it), err
}

func (s smbClient) List(ctx context.Context, p string) ([]localfiles.RemoteFile, error) {
	items, err := s.c.List(ctx, p)
	if err != nil {
		return nil, err
	}
	out := make([]localfiles.RemoteFile, len(items))
	for i, it := range items {
		out[i] = smbRemote(it)
	}
	return out, nil
}

func (s smbClient) Open(ctx context.Context, p string, size int64) (*blockfile.File, error) {
	return s.c.Open(ctx, p, size)
}

func (s smbClient) Close() error { return s.c.Close() }

// smbRemote is it as the index has the items of a share.
func smbRemote(it smb.Item) localfiles.RemoteFile {
	return localfiles.RemoteFile{Path: it.Path, Dir: it.Dir, Size: it.Size, Modified: it.Modified, ETag: it.ETag}
}

// client is the share's client: made of its password, once the
// credential store gives it, without one when it keeps none, which the
// server then refuses. One of plain http dials the local network alone
// (shareTransport).
func (c *shareConn) client(ctx context.Context) (shareClient, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil, errShareClosed
	}
	if c.cl != nil {
		return c.cl, nil
	}
	password := ""
	if !c.share.Guest {
		kept, err := c.a.shareStore(c.share.ID).Load()
		if err != nil && !errors.Is(err, mygo.ErrSecretNotFound) {
			return nil, err
		}
		password = kept.Password
	}
	cl, err := c.a.newShareClient(c.share, password)
	if err != nil {
		return nil, err
	}
	c.cl = cl
	return cl, nil
}

// close ends the connections of the share's client, as the share goes or
// another connection takes its place: a walk of it under way makes none
// again.
func (c *shareConn) close() {
	c.mu.Lock()
	cl := c.cl
	c.cl, c.closed = nil, true
	c.mu.Unlock()
	if cl != nil {
		cl.Close()
	}
}

// onLAN reports whether the share's host is of the local network, as a
// NAS is, which answers while the internet is gone: looked up once.
func (c *shareConn) onLAN(ctx context.Context) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.lan {
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		c.local, c.lan = listenbrainz.Local(ctx, c.share.Address, c.a.shares.resolve), true
	}
	return c.local
}

// errSharePlain is why a share of plain http isn't read off the local
// network.
var errSharePlain = localfiles.ErrSharePlain

// plainShare reports whether address is of plain http.
func plainShare(address string) bool { return strings.HasPrefix(strings.ToLower(address), "http:") }

// The share's calls, as the index makes them (localfiles.Share).

func (c *shareConn) Stat(ctx context.Context, p string) (localfiles.RemoteFile, error) {
	cl, err := c.client(ctx)
	if err != nil {
		return localfiles.RemoteFile{}, err
	}
	it, err := cl.Stat(ctx, p)
	return it, shareErr(err)
}

func (c *shareConn) List(ctx context.Context, p string) ([]localfiles.RemoteFile, error) {
	cl, err := c.client(ctx)
	if err != nil {
		return nil, err
	}
	items, err := cl.List(ctx, p)
	if err != nil {
		return nil, shareErr(err)
	}
	return items, nil
}

func (c *shareConn) Open(ctx context.Context, p string, size int64) (io.ReadSeekCloser, error) {
	cl, err := c.client(ctx)
	if err != nil {
		return nil, err
	}
	f, err := cl.Open(ctx, p, size)
	if err != nil {
		return nil, shareErr(err)
	}
	return refusals{f}, nil
}

// refusals is a file of a share whose reads tell a refused sign-in as the
// index knows it.
type refusals struct{ *blockfile.File }

func (r refusals) Read(b []byte) (int, error) {
	n, err := r.File.Read(b)
	return n, shareErr(err)
}

// remoteOf is it as the index has the items of a share.
func remoteOf(it webdav.Item) localfiles.RemoteFile {
	return localfiles.RemoteFile{Path: it.Path, Dir: it.Dir, Size: it.Size, Modified: it.Modified, ETag: it.ETag}
}

// shareErr is err, of a share's client, as the index tells the problems
// of its folder: a refused sign-in, as of a user let in as a guest, an
// untrusted certificate, a redirect not followed, SMB unencrypted off the
// local network; plain http off the local network is the index's own.
func shareErr(err error) error {
	switch {
	case errors.Is(err, webdav.ErrRefused), errors.Is(err, smb.ErrRefused), errors.Is(err, smb.ErrGuestOnly):
		return errors.Join(localfiles.ErrShareRefused, err)
	case errors.Is(err, smb.ErrUnencrypted):
		return errors.Join(localfiles.ErrShareUnencrypted, err)
	case errors.Is(err, smb.ErrGuestRefused):
		return errors.Join(localfiles.ErrShareGuestRefused, err)
	case errors.Is(err, webdav.ErrCertificate):
		return errors.Join(localfiles.ErrShareCertificate, err)
	case errors.Is(err, webdav.ErrRedirect):
		return errors.Join(localfiles.ErrShareRedirect, err)
	}
	return err
}

// ShareProblemWords words the problem of the folder of a share of host,
// as the index tells it, in the windows' words.
func ShareProblemWords(problem, host string) string {
	switch problem {
	case localfiles.ProblemRefused:
		return locales.ComputerShareRefused()
	case localfiles.ProblemShareGone:
		return locales.ComputerShareGone()
	case localfiles.ProblemCertificate:
		return locales.ErrorShareCertificate(host)
	case localfiles.ProblemRedirect:
		return locales.ErrorShareRedirect(host)
	case localfiles.ProblemPlain:
		return locales.ServerErrorPlain()
	case localfiles.ProblemUnencrypted:
		return locales.ErrorShareUnencrypted(host)
	case localfiles.ProblemGuestRefused:
		return locales.ErrorShareGuestRefused(host)
	}
	return locales.ComputerShareUnreachable()
}

// shareRoots are the music folders of shares, as the index scans them.
func shareRoots(shares []settings.NetworkShare) []string {
	roots := make([]string, len(shares))
	for i, n := range shares {
		roots[i] = localfiles.ShareRoot(n.ID)
	}
	return roots
}

// followShares has the index read the shares the settings s name: a
// share's connection stays while its address and user do, and one no
// longer named goes, with its password, beside the caller: as it's taken
// out, or the settings are reset. Phones read none.
func (a *App) followShares(s settings.Settings) {
	if a.localFiles == nil || a.readsPhone() {
		return
	}
	shares := s.Clean().NetworkShares
	a.shares.mu.Lock()
	next := make(map[string]*shareConn, len(shares))
	same := len(shares) == len(a.shares.conns)
	for _, n := range shares {
		c := a.shares.conns[n.ID]
		if c == nil || c.share != n {
			c, same = &shareConn{a: a, share: n}, false
		}
		next[n.ID] = c
	}
	var gone []string
	var dropped []*shareConn
	for id, c := range a.shares.conns {
		if next[id] == nil {
			gone = append(gone, id)
		}
		if next[id] != c {
			dropped = append(dropped, c)
		}
	}
	a.shares.conns = next
	a.shares.mu.Unlock()
	for _, c := range dropped {
		c.close()
	}
	for _, id := range gone {
		go (&LocalFiles{a}).ForgetShare(id)
	}
	if same {
		return
	}
	a.giveShares(next)
}

// giveShares gives the index the connections of conns.
func (a *App) giveShares(conns map[string]*shareConn) {
	folders := make(map[string]localfiles.ShareFolder, len(conns))
	for id, c := range conns {
		folders[id] = localfiles.ShareFolder{Share: c, Name: c.share.Name()}
	}
	a.localFiles.SetShares(folders)
}

// shareConnOf is the connection to the share of id, nil for one the
// settings don't name.
func (a *App) shareConnOf(id string) *shareConn {
	a.shares.mu.Lock()
	defer a.shares.mu.Unlock()
	return a.shares.conns[id]
}

// newShareID is the ID of a new share: 16 hex digits, at random.
func newShareID() string {
	var b [8]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// shareAddress is the address of a folder the user wrote, or copied from
// their browser: one without a scheme is of https.
func shareAddress(address string) (*url.URL, error) {
	address = strings.TrimSpace(address)
	if address != "" && !strings.Contains(address, "://") {
		address = "https://" + address
	}
	u, err := url.Parse(address)
	if err != nil || u.Host == "" || u.User != nil || u.Scheme != "https" && u.Scheme != "http" {
		return nil, worded("this isn't the address of a server", locales.ServerErrorAddress(), webdav.ErrAddress)
	}
	u.RawQuery, u.Fragment, u.RawFragment, u.ForceQuery = "", "", "", false
	return u, nil
}

// nextcloudFiles is where a Nextcloud at u keeps the files of user, as its
// WebDAV address: remote.php/dav/files/<user>/, after what u names of the
// server, without its pages' paths, as index.php/apps/files.
func nextcloudFiles(u *url.URL, user string) string {
	v := *u
	p := v.Path
	for _, page := range []string{"/index.php", "/apps/", "/login", "/remote.php"} {
		if i := strings.Index(p, page); i >= 0 {
			p = p[:i]
		}
	}
	v.Path = strings.TrimRight(p, "/") + "/remote.php/dav/files/" + user + "/"
	v.RawPath = ""
	return v.String()
}

// nextcloudLegacy is Nextcloud's older WebDAV address of the files of the
// user signed in, remote.php/webdav/, at u.
func nextcloudLegacy(u *url.URL) string {
	v, err := url.Parse(nextcloudFiles(u, "x"))
	if err != nil {
		return ""
	}
	v.Path = strings.TrimSuffix(v.Path, "dav/files/x/") + "webdav/"
	return v.String()
}

// checkShare finds the folder at the address the user wrote, as user with
// password: a WebDAV folder there, or, of a Nextcloud's address, the
// user's files there. It returns the share to keep, of a new ID. Plain
// http goes only to a server on the local network.
func (a *App) checkShare(ctx context.Context, address, user, password string) (settings.NetworkShare, error) {
	if SMBAddress(address) {
		return a.checkSMBShare(ctx, address, user, password, false)
	}
	u, err := shareAddress(address)
	if err != nil {
		return settings.NetworkShare{}, err
	}
	if u.Scheme == "http" && !listenbrainz.Local(ctx, u.String(), a.shares.resolve) {
		return settings.NetworkShare{}, worded("plain http is for a server on your local network alone", locales.ServerErrorPlain(), nil)
	}
	user = strings.TrimSpace(user)
	try := func(addr string) (string, error) {
		dav, err := webdav.New(addr, user, password, a.shareTransport(addr))
		if err != nil {
			return "", err
		}
		it, err := dav.Stat(ctx, "")
		if err == nil && !it.Dir {
			err = webdav.ErrNotWebDAV
		}
		return dav.Address(), err
	}
	found, err := try(u.String())
	kind := settings.ShareWebDAV
	missed := func(err error) bool {
		return errors.Is(err, webdav.ErrNotWebDAV) || errors.Is(err, webdav.ErrNotFound) || errors.Is(err, webdav.ErrRefused)
	}
	if missed(err) && user != "" && !strings.Contains(u.Path, "/remote.php/") {
		// A Nextcloud's own address: the user's files there, by the user
		// name, else at its older address, which a sign-in by another
		// name than the user's ID, as an email, needs.
		for _, addr := range []string{nextcloudFiles(u, user), nextcloudLegacy(u)} {
			got, nerr := try(addr)
			if nerr == nil || !errors.Is(nerr, webdav.ErrNotWebDAV) && !errors.Is(nerr, webdav.ErrNotFound) {
				found, err = got, nerr
			}
			if !missed(nerr) {
				break
			}
		}
	}
	if err != nil {
		return settings.NetworkShare{}, shareWords(u.Host, err)
	}
	if strings.Contains(found, "/remote.php/") {
		kind = settings.ShareNextcloud
	}
	return settings.NetworkShare{ID: newShareID(), Kind: kind, Address: found, User: user}, nil
}

// SMBAddress reports whether address is of an SMB share, as the user wrote
// it: smb://, or \\host\share as Windows' Explorer copies it.
func SMBAddress(address string) bool {
	address = strings.TrimSpace(address)
	return strings.HasPrefix(strings.ToLower(address), "smb:") || strings.HasPrefix(address, `\\`)
}

// checkSMBShare finds the folder of an SMB share at the address the user
// wrote, as user with password, or as a guest when guest is set, of no
// password: it returns the share to keep, of a new ID. A user's sign-in is
// signed, and off the local network encrypted; a guest's is read on the
// local network alone.
func (a *App) checkSMBShare(ctx context.Context, address, user, password string, guest bool) (settings.NetworkShare, error) {
	addr, err := smb.Parse(address)
	if err != nil {
		return settings.NetworkShare{}, worded("this isn't the address of an SMB share", locales.ErrorShareSMBAddress(), err)
	}
	user = strings.TrimSpace(user)
	if guest {
		password = ""
	}
	n := settings.NetworkShare{ID: newShareID(), Kind: settings.ShareSMB, Address: addr.String(), User: user, Guest: guest}
	if !guest && user == "" {
		return settings.NetworkShare{}, smbWords(n.Host(), smb.ErrRefused)
	}
	cl, err := a.newShareClient(n, password)
	if err != nil {
		return settings.NetworkShare{}, smbWords(n.Host(), err)
	}
	defer cl.Close()
	it, err := cl.Stat(ctx, "")
	if err == nil && !it.Dir {
		err = fs.ErrNotExist
	}
	if err != nil {
		return settings.NetworkShare{}, smbWords(n.Host(), err)
	}
	return n, nil
}

// smbWords is err, of a call of the SMB share at host, in the words the
// windows say: the server out of reach, a sign-in refused, or let in as a
// guest alone, a guest refused, no share or folder of the address's
// name, a server of no SMB 2 or 3, of none encrypted off the local
// network, a guest's off it.
func smbWords(host string, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, smb.ErrGuestOnly):
		return wordedLater(host+" let MixMusic in as a guest, not as this user", func() string { return locales.ErrorShareGuestOnly(host) }, err)
	case errors.Is(err, smb.ErrRefused):
		return wordedLater(host+" refused the user name or the password", func() string { return locales.ServerErrorPassword(host) }, err)
	case errors.Is(err, smb.ErrGuestRefused):
		return wordedLater(host+" lets no guest in", func() string { return locales.ErrorShareGuestRefused(host) }, err)
	case errors.Is(err, smb.ErrUnencrypted):
		return wordedLater(host+" doesn't offer SMB 3.1.1 with encryption", func() string { return locales.ErrorShareUnencrypted(host) }, err)
	case errors.Is(err, smb.ErrGuestOff):
		return wordedLater("a guest's connection is for a share on the local network alone", locales.ErrorShareGuestOff, err)
	case errors.Is(err, smb.ErrAddress):
		return wordedLater("this isn't the address of an SMB share", locales.ErrorShareSMBAddress, err)
	case errors.Is(err, smb.ErrNotSMB):
		return wordedLater(host+" doesn't answer as an SMB 2 or 3 server", func() string { return locales.ErrorShareNotSMB(host) }, err)
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, smb.ErrTooBig):
		return wordedLater(host+" has no SMB share or folder of this name", func() string { return locales.ErrorShareNoShare(host) }, err)
	case unreachable(err):
		return wordedLater(host+" doesn't answer", func() string { return locales.ServerErrorNoAnswer(host) }, err)
	}
	return err
}

// shareWords is err, of a call of the share at host, in the words the
// windows say: the server out of reach, a sign-in or a certificate it
// refuses, a redirect not followed, or no WebDAV folder there.
func shareWords(host string, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, webdav.ErrRefused):
		return wordedLater(host+" refused the user name or the password", func() string { return locales.ServerErrorPassword(host) }, err)
	case errors.Is(err, webdav.ErrCertificate):
		return wordedLater(host+"'s certificate isn't one this computer trusts", func() string { return locales.ErrorShareCertificate(host) }, err)
	case errors.Is(err, webdav.ErrRedirect):
		return wordedLater(host+" sent MixMusic to another address", func() string { return locales.ErrorShareRedirect(host) }, err)
	case errors.Is(err, errSharePlain):
		return worded("plain http is for a server on your local network alone", locales.ServerErrorPlain(), err)
	case errors.Is(err, webdav.ErrNotWebDAV), errors.Is(err, webdav.ErrNotFound), errors.Is(err, webdav.ErrTooBig):
		return wordedLater(host+" has no WebDAV folder at this address", func() string { return locales.ErrorShareNotWebDAV(host) }, err)
	case unreachable(err):
		return wordedLater(host+" doesn't answer", func() string { return locales.ServerErrorNoAnswer(host) }, err)
	}
	return err
}

// AddShare finds the network folder at address, as user with password,
// and keeps its password in the credential store: the share to add to the
// settings, of an ID of its own. An address of a Nextcloud server is read
// at the user's files there.
func (l *LocalFiles) AddShare(ctx context.Context, address, user, password string) (settings.NetworkShare, error) {
	n, err := l.a.checkShare(ctx, address, user, password)
	if err != nil {
		return settings.NetworkShare{}, err
	}
	if err := l.a.shareStore(n.ID).Save(sharePassword{password}); err != nil {
		return settings.NetworkShare{}, err
	}
	return n, nil
}

// AddShareAsGuest finds the folder of the SMB share at address, read as a
// guest, which only one on the local network is: the share to add to the
// settings, of an ID of its own, which keeps no password.
func (l *LocalFiles) AddShareAsGuest(ctx context.Context, address string) (settings.NetworkShare, error) {
	return l.a.checkSMBShare(ctx, address, "", "", true)
}

// SetSharePassword checks password with the share of id, and keeps it in
// place of the one kept: the share is read again.
func (l *LocalFiles) SetSharePassword(ctx context.Context, id, password string) error {
	a := l.a
	c := a.shareConnOf(id)
	if c == nil {
		return errors.New("no network folder of this ID")
	}
	n := c.share
	if n.Guest {
		return errors.New("a guest's network folder keeps no password")
	}
	words := shareWords
	if n.Kind == settings.ShareSMB {
		words = smbWords
	}
	cl, err := a.newShareClient(n, password)
	if err != nil {
		return words(n.Host(), err)
	}
	_, err = cl.Stat(ctx, "")
	cl.Close()
	if err != nil {
		return words(n.Host(), err)
	}
	// Kept, outside the lock, as the credential store may ask the user,
	// only while the share is still the settings': one taken out
	// meanwhile leaves no password behind.
	if a.shareConnOf(id) != c {
		return errShareTakenOut
	}
	if err := a.shareStore(id).Save(sharePassword{password}); err != nil {
		return err
	}
	a.shares.mu.Lock()
	if a.shares.conns[id] != c {
		a.shares.mu.Unlock()
		a.shareStore(id).Clear()
		return errShareTakenOut
	}
	conns := make(map[string]*shareConn, len(a.shares.conns))
	for k, v := range a.shares.conns {
		conns[k] = v
	}
	conns[id] = &shareConn{a: a, share: n}
	a.shares.conns = conns
	a.shares.mu.Unlock()
	c.close()
	a.giveShares(conns)
	a.scanLocalFiles(a.musicFolders(a.settings.Get()), true)
	return nil
}

// errShareTakenOut is why a password typed again isn't kept for a share
// taken out meanwhile.
var errShareTakenOut = errors.New("the network folder was taken out")

// errShareClosed is why a connection to a share that closed makes no
// client again: the share was taken out, or changed, as when its password
// was typed again and a new connection took its place.
var errShareClosed = errors.New("the network folder's connection closed, as it was taken out or changed")

// ForgetShare forgets the password of the share of id, as it is taken out
// of the library.
func (l *LocalFiles) ForgetShare(id string) error {
	if err := l.a.shareStore(id).Clear(); err != nil {
		log.Printf("mixmusic: forgetting the password of a network folder: %v", err)
		return err
	}
	return nil
}
