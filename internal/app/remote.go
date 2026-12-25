package app

// Remote control (#353): Settings › Remote control lets the other
// MixMusic apps on the network find this computer, pair with it by a code
// it shows, and control what it plays (remotehost.go); and this computer
// finds the others, pairs with them and controls them, from the page of
// each (remotecontrol.go). internal/remote is the protocol;
// docs/architecture/remote.md tells why it is so.
//
// remote.json in the data folder keeps whether it is on and the computers
// paired; the credential store keeps the computer's key.

import (
	"errors"
	"fmt"
	"log"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/phoneremote"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/remote"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/locales"
)

// RemoteOptions configure remote control in place of the network and the
// credential store: tests set them, so that nothing listens but on
// 127.0.0.1.
type RemoteOptions struct {
	// Discovery finds and announces the computers in place of mDNS.
	Discovery remote.Discovery
	// Listen listens for the others' connections in place of every
	// network.
	Listen func() (net.Listener, error)
	// Identity is the computer's key in place of the one the credential
	// store keeps, and Name its name in place of its host name.
	Identity *remote.Identity
	Name     string
	// Timing is the protocol's.
	Timing remote.Timing
	// Player is the player the others control, in place of the app's:
	// the window's, in tests of the windows.
	Player func() *player.Player
	// PhoneListen listens for phones in place of the network chosen and
	// its port (#560).
	PhoneListen func() (net.Listener, error)
	// FindEvery is how long a look for the computers holds before Find
	// looks again: castBrowseAgain when 0.
	FindEvery time.Duration
}

// remoteSecret is the key of the computer's key in the credential store.
const remoteSecret = "remote control key"

// remoteFile is remote.json: whether remote control is on, and the
// computers paired with this one.
type remoteFile struct {
	// On lets the other computers find this one, pair with it, and control
	// it. It is off at first.
	On bool `json:"on"`
	// Computers are those paired, in the order they paired.
	Computers []PairedComputer `json:"computers"`
	// Port is the port remote control listens on, kept so that the
	// address a phone typed (#900) stays from start to start: the one the
	// system picked at the first start, 0 before.
	Port int `json:"port,omitempty"`
	// Phone lets a phone's browser control this computer (#560); off at
	// first. PhoneAddr is the address of the network it listens on, ""
	// for the first, and PhonePort its port, 0 for PhonePort.
	Phone     bool   `json:"phone,omitempty"`
	PhoneAddr string `json:"phoneAddr,omitempty"`
	PhonePort int    `json:"phonePort,omitempty"`
	// KeepPhones keeps phones paired while unused and from start to start,
	// and Phones are those kept: the hashes of their tokens, never the
	// tokens.
	KeepPhones bool                `json:"keepPhones,omitempty"`
	Phones     []phoneremote.Phone `json:"phones,omitempty"`
}

// PairedComputer is a computer paired with this one: its ID, its key's
// fingerprint, its name as it told it, and what each does to the other.
type PairedComputer struct {
	ID   string `json:"id"`
	Key  string `json:"key"`
	Name string `json:"name"`
	// ControlsThis is set when it may control this computer, and Controlled
	// when this one controls it.
	ControlsThis bool      `json:"controlsThis,omitempty"`
	Controlled   bool      `json:"controlled,omitempty"`
	Paired       time.Time `json:"paired"`
	// Addr is the address this computer paired with it at by hand, a host
	// and its port, where discovery doesn't find it (#900); "" for one
	// found.
	Addr string `json:"addr,omitempty"`
}

// remoteKey is the computer's key, as the credential store keeps it.
type remoteKey struct {
	Seed []byte `json:"seed"`
}

// remoteState is remote control's, on both sides.
type remoteState struct {
	// once opens remote.json, at the first use of remote control.
	once     sync.Once
	file     *store.File[remoteFile]
	fileErr  error
	flushing sync.Once

	// id is the computer's key, once read or made. idMu is held while it
	// is read or made, apart from mu: see identity.
	id   atomic.Pointer[remote.Identity]
	idMu sync.Mutex
	// keys keeps the key: the credential store when nil; tests give
	// theirs. idMu is held.
	keys *secretStore

	mu sync.Mutex
	// server runs while remote control is on, announced until unannounce,
	// at port; addrs are this computer's addresses, as last read, at
	// addrsAt.
	server     *remote.Server
	unannounce func()
	port       int
	addrs      []netip.Addr
	addrsAt    time.Time
	// code is the code this computer shows while another pairs with it.
	code *RemoteCode
	// signInAsk is the computer that asks for this one's YouTube Music
	// sign-in, which the window asks its user about (#901).
	signInAsk *remoteSignInAsk
	// The computers found, and when a look last ran.
	found    map[string]remoteFound
	browsing bool
	browsed  time.Time
	shown    atomic.Pointer[[]RemoteComputer]
	// control is the computer whose page shows, and pairing a pairing
	// this computer runs with another.
	control  *remoteControl
	pairing  *remotePairing
	watchers []*func(string)
	// sounds are the sound outputs the computers that control this one
	// see (remoteoutputs.go), and pokes are told when what they see
	// changes otherwise than as the player does, as a track liked.
	sounds remoteSounds
	pokes  []*func()
	// phone is control from a phone's (phoneremote.go).
	phone phoneState
	// orders are the commands that wait to be sent (remoteorders.go).
	orders remoteOrders
}

// Remote is remote control, for the windows.
type Remote struct{ a *App }

// Remote returns remote control.
func (a *App) Remote() *Remote { return &Remote{a} }

// remoteOptions are the options of remote control, the network's when the
// app's have none.
func (a *App) remoteOptions() RemoteOptions {
	var o RemoteOptions
	if a.opts.Remote != nil {
		o = *a.opts.Remote
	}
	switch {
	case o.Discovery != nil:
	case browsesBonjour:
		// iOS's own Bonjour, as its raw multicast needs an entitlement (#982).
		o.Discovery = bonjourDiscovery{}
	default:
		o.Discovery = remote.MDNS{}
	}
	if o.Listen == nil {
		o.Listen = a.listenRemote
	}
	if o.Name == "" {
		o.Name = computerName()
	}
	return o
}

// listenRemote listens for the others' connections on every network of the
// computer, at the port remote.json keeps: the others find it by the
// announcement, and a phone that typed the address (#900) keeps finding
// it. The system picks the port at the first start, or again when another
// program took the one kept, which stays kept for the next start.
func (a *App) listenRemote() (net.Listener, error) {
	if p := a.remoteKept().Port; p != 0 {
		if ln, err := net.Listen("tcp", net.JoinHostPort(remoteListenHost, strconv.Itoa(p))); err == nil {
			return ln, nil
		}
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(remoteListenHost, "0"))
	if err != nil {
		return nil, err
	}
	if addr, ok := ln.Addr().(*net.TCPAddr); ok && a.remoteKept().Port == 0 {
		if f, err := a.remoteFile(); err == nil {
			if err := f.Update(func(v *remoteFile) error { v.Port = addr.Port; return nil }); err != nil {
				log.Printf("mixmusic: remote control: keeping its port: %v", err)
			}
		}
	}
	return ln, nil
}

// remoteListenHost is where listenRemote listens: every network of the
// computer, or, in tests, 127.0.0.1 alone, which no firewall asks about.
var remoteListenHost = ""

// Addresses are where a phone reaches this computer's remote control by
// hand (#900), while it's on: its port at each address of the computer's
// own networks, private ones and a VPN's, as "192.168.1.20:52341". The
// addresses are read again each half minute.
func (rc *Remote) Addresses() []string {
	r := &rc.a.remote
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.port == 0 {
		return nil
	}
	if r.addrsAt.IsZero() || time.Since(r.addrsAt) > 30*time.Second {
		r.addrs, r.addrsAt = ownAddrs(), time.Now()
	}
	out := make([]string, len(r.addrs))
	for i, ip := range r.addrs {
		out[i] = net.JoinHostPort(ip.String(), strconv.Itoa(r.port))
	}
	return out
}

// sharedRange is the range VPNs such as Tailscale give their computers
// (RFC 6598).
var sharedRange = netip.MustParsePrefix("100.64.0.0/10")

// ownAddrs are the IPv4 addresses of the computer's interfaces that are up
// on a private network or a VPN's, which a phone on the same network or
// VPN reaches. Tests give theirs.
var ownAddrs = func() []netip.Addr {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []netip.Addr
	for _, ifi := range ifaces {
		if ifi.Flags&net.FlagUp == 0 || ifi.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := ifi.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip, ok := netip.AddrFromSlice(ipn.IP)
			if ip = ip.Unmap(); ok && ip.Is4() && (ip.IsPrivate() || sharedRange.Contains(ip)) {
				out = append(out, ip)
			}
		}
	}
	slices.SortFunc(out, func(x, y netip.Addr) int { return x.Compare(y) })
	return slices.Compact(out)
}

// computerName is the computer's name, which the others show: its host
// name, without a domain.
func computerName() string {
	name, err := os.Hostname()
	if err != nil {
		return "Another computer"
	}
	name, _, _ = strings.Cut(name, ".")
	if name == "" {
		return "Another computer"
	}
	return name
}

// remoteFile opens remote.json at its first use.
func (a *App) remoteFile() (*store.File[remoteFile], error) {
	r := &a.remote
	r.once.Do(func() {
		r.file, r.fileErr = store.Open(filepath.Join(a.opts.DataDir, "remote.json"), remoteFile{})
		if r.fileErr != nil {
			inner := r.fileErr
			r.fileErr = wordedLater("opening remote.json: "+inner.Error(), func() string { return locales.RemoteErrorFile(ErrorText(inner)) }, inner)
		}
	})
	return r.file, r.fileErr
}

// remoteKept returns what remote.json keeps, or nothing when it doesn't
// open.
func (a *App) remoteKept() remoteFile {
	f, err := a.remoteFile()
	if err != nil {
		return remoteFile{}
	}
	return f.Get()
}

// errKeyBusy is what identity returns while another call reads or makes
// the key.
var errKeyBusy = errors.New("this computer's key is being read: try again in a moment")

// errRemoteListen: remote control can't listen on the network.
var errRemoteListen = errors.New("remote control can't listen on the network")

// identity returns the computer's key, made and kept at its first use.
//
// r.mu must not be held, nor any lock a frame takes: on the main thread,
// mygo reads and keeps a secret on another goroutine and runs the window's
// events while it waits, and a frame then takes r.mu (Code, View) (#464).
// For the same reason, a call while another reads or makes the key returns
// errKeyBusy, unless wait: on the main thread, the other may be this very
// thread's, under a click it handles meanwhile. Only callers on another
// goroutine wait.
func (a *App) identity(wait bool) (*remote.Identity, error) {
	r := &a.remote
	if id := r.id.Load(); id != nil {
		return id, nil
	}
	// What runs of remote control, on either side, ends as MixMusic
	// quits.
	r.flushing.Do(func() { a.OnFlush(a.closeRemote) })
	if o := a.opts.Remote; o != nil && o.Identity != nil {
		r.id.CompareAndSwap(nil, o.Identity)
		return r.id.Load(), nil
	}
	if wait {
		r.idMu.Lock()
	} else if !r.idMu.TryLock() {
		return nil, errKeyBusy
	}
	defer r.idMu.Unlock()
	if id := r.id.Load(); id != nil {
		return id, nil
	}
	if r.keys == nil {
		r.keys = newSecretStore(a.opts.DataDir, remoteSecret, "remote-key.json", "remote-key.dpapi")
	}
	keep := jsonSecret[remoteKey]{r.keys}
	k, err := keep.Load()
	if err == nil {
		var id *remote.Identity
		if id, err = remote.IdentityOf(k.Seed); err == nil {
			r.id.Store(id)
			return id, nil
		}
		log.Printf("mixmusic: the remote control key doesn't read (%v): making another, which the computers paired don't know", err)
	} else if !errors.Is(err, mygo.ErrSecretNotFound) {
		return nil, wordedLater("reading this computer's key: "+err.Error(), func() string { return remoteKeyReadWords(ErrorText(err)) }, err)
	}
	id, err := remote.NewIdentity()
	if err != nil {
		return nil, err
	}
	if err := keep.Save(remoteKey{Seed: id.Seed()}); err != nil {
		return nil, wordedLater("keeping this computer's key: "+err.Error(), func() string { return remoteKeyKeepWords(ErrorText(err)) }, err)
	}
	r.id.Store(id)
	return id, nil
}

// On reports whether remote control is on: whether the others find this
// computer, and may pair with it.
func (rc *Remote) On() bool { return rc.a.remoteKept().On }

// SetOn turns remote control on or off, now and at the next start.
func (rc *Remote) SetOn(on bool) error {
	a := rc.a
	f, err := a.remoteFile()
	if err != nil {
		return err
	}
	if on {
		if err := a.startRemote(); err != nil {
			return err
		}
	} else {
		a.stopRemote()
	}
	if err := f.Update(func(v *remoteFile) error { v.On = on; return nil }); err != nil {
		return err
	}
	a.notifyRemote("")
	return nil
}

// Name returns the name the others show this computer by.
func (rc *Remote) Name() string { return rc.a.remoteOptions().Name }

// Paired returns the computers paired with this one, in the order they
// paired.
func (rc *Remote) Paired() []PairedComputer { return slices.Clone(rc.a.remoteKept().Computers) }

// Forget forgets the computer id: it may no longer control this one, and
// this one no longer controls it. A session of it ends at once.
func (rc *Remote) Forget(id string) error {
	a := rc.a
	f, err := a.remoteFile()
	if err != nil {
		return err
	}
	var gone PairedComputer
	err = f.Update(func(v *remoteFile) error {
		i := slices.IndexFunc(v.Computers, func(c PairedComputer) bool { return c.ID == id })
		if i < 0 {
			return nil
		}
		gone = v.Computers[i]
		v.Computers = slices.Delete(slices.Clone(v.Computers), i, i+1)
		return nil
	})
	if err != nil {
		return err
	}
	if gone.ID == "" {
		return nil
	}
	log.Printf("mixmusic: remote control: forgot %s", gone.Name)
	r := &a.remote
	r.mu.Lock()
	server := r.server
	r.mu.Unlock()
	if key, err := remote.ParseFingerprint(gone.Key); err == nil && server != nil {
		server.Drop(key)
	}
	a.endControl(id)
	a.relistRemote()
	a.notifyRemote("")
	return nil
}

// keepPaired keeps the computer of key as paired, as one that controls
// this one or one this one controls, in place of what was kept of it.
func (a *App) keepPaired(key remote.Fingerprint, name string, controlsThis bool) error {
	f, err := a.remoteFile()
	if err != nil {
		return err
	}
	return f.Update(func(v *remoteFile) error {
		c := PairedComputer{ID: key.ID(), Key: key.String(), Name: name, Paired: time.Now().UTC()}
		cs := slices.Clone(v.Computers)
		if i := slices.IndexFunc(cs, func(o PairedComputer) bool { return o.Key == c.Key }); i >= 0 {
			c.ControlsThis, c.Controlled = cs[i].ControlsThis, cs[i].Controlled
			cs = slices.Delete(cs, i, i+1)
		}
		if controlsThis {
			c.ControlsThis = true
		} else {
			c.Controlled = true
		}
		v.Computers = append(cs, c)
		return nil
	})
}

// unkeepPaired undoes keepPaired's keeping the computer of key as one that
// controls this one, for a pairing that didn't finish: was is what
// remote.json kept before, whose entry of it comes back, at its place, or
// goes, when it had none. Whether this computer controls that one, which
// the pairing didn't change, stays.
func (a *App) unkeepPaired(key remote.Fingerprint, was []PairedComputer) {
	f, err := a.remoteFile()
	if err != nil {
		return
	}
	err = f.Update(func(v *remoteFile) error {
		of := func(o PairedComputer) bool { return o.Key == key.String() }
		cs := slices.Clone(v.Computers)
		i := slices.IndexFunc(cs, of)
		if i < 0 {
			return nil
		}
		switch j := slices.IndexFunc(was, of); {
		case j >= 0:
			c := was[j]
			c.Controlled = cs[i].Controlled
			cs = slices.Delete(cs, i, i+1)
			cs = slices.Insert(cs, min(j, len(cs)), c)
		case cs[i].Controlled:
			cs[i].ControlsThis = false
		default:
			cs = slices.Delete(cs, i, i+1)
		}
		v.Computers = cs
		return nil
	})
	if err != nil {
		log.Printf("mixmusic: remote control: dropping the pairing that didn't finish: %v", err)
	}
}

// dropControlled keeps that this computer no longer controls the one of
// key, which removed it: what that one may do to this one stays.
func (a *App) dropControlled(key remote.Fingerprint) {
	f, err := a.remoteFile()
	if err != nil {
		return
	}
	_ = f.Update(func(v *remoteFile) error {
		cs := slices.Clone(v.Computers)
		i := slices.IndexFunc(cs, func(o PairedComputer) bool { return o.Key == key.String() })
		if i < 0 {
			return nil
		}
		if cs[i].ControlsThis {
			cs[i].Controlled = false
		} else {
			cs = slices.Delete(cs, i, i+1)
		}
		v.Computers = cs
		return nil
	})
}

// startRemote starts the server and announces it, unless it runs.
func (a *App) startRemote() error {
	// The key first, with r.mu free: see identity.
	id, err := a.identity(false)
	if err != nil {
		return err
	}
	r := &a.remote
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.server != nil {
		return nil
	}
	o := a.remoteOptions()
	ln, err := o.Listen()
	if err != nil {
		return fmt.Errorf("%w: %w", errRemoteListen, err)
	}
	srv := &remote.Server{Identity: id, Name: o.Name, Host: remoteHost{a}, Timing: o.Timing}
	go func() {
		if err := srv.Serve(ln); err != nil {
			log.Printf("mixmusic: remote control: %v", err)
		}
	}()
	port := 0
	if addr, ok := ln.Addr().(*net.TCPAddr); ok {
		port = addr.Port
	}
	stop, err := o.Discovery.Announce(remote.Announcement{ID: id.Fingerprint().ID(), Name: o.Name, Port: port})
	if err != nil {
		srv.Close()
		return wordedLater("remote control can't announce this computer on the network: "+err.Error(),
			func() string { return locales.RemoteErrorAnnounce(ErrorText(err)) }, err)
	}
	r.server, r.unannounce, r.port = srv, stop, port
	log.Printf("mixmusic: remote control: on, at port %d, as %s", port, o.Name)
	return nil
}

// stopRemote stops the server, its sessions and the announcement, and
// ends a pairing that shows its code.
func (a *App) stopRemote() {
	r := &a.remote
	r.mu.Lock()
	srv, stop := r.server, r.unannounce
	r.server, r.unannounce, r.port = nil, nil, 0
	code := r.code
	r.mu.Unlock()
	if code != nil {
		code.cancel()
	}
	if stop != nil {
		stop()
	}
	if srv != nil {
		srv.Close()
		log.Print("mixmusic: remote control: off")
	}
}

// closeRemote stops remote control on both sides, and control from a
// phone, as MixMusic quits.
func (a *App) closeRemote() {
	a.stopRemote()
	a.stopPhone()
	r := &a.remote
	r.mu.Lock()
	ctl, p := r.control, r.pairing
	r.control, r.pairing = nil, nil
	r.mu.Unlock()
	if ctl != nil {
		ctl.close()
	}
	if p != nil {
		p.cancel()
	}
}

// watchRemote starts the server at start, where remote control was on,
// and looks for the other computers a moment after, then every
// castBrowseEvery, as for cast devices. A phone controls computers alone:
// it never starts the server (#900), whatever remote.json brought over
// from a computer says.
func (a *App) watchRemote() {
	if a.hostsAtStart() {
		if err := a.startRemote(); err != nil {
			log.Printf("mixmusic: remote control: %v", err)
		}
	}
	if a.remoteKept().Phone && !onPhone {
		a.startPhone()
	}
	go func() {
		time.Sleep(castFirstBrowse)
		for {
			a.browseRemote()
			time.Sleep(castBrowseEvery)
		}
	}()
}

// hostsAtStart reports whether the server starts as MixMusic does: where
// remote control was on, but on a phone.
func (a *App) hostsAtStart() bool { return a.remoteKept().On && !onPhone }

// OnRemote has fn told, from any goroutine, as what remote control shows
// changes, until cancel: note, when not "", is what to tell, as a pairing
// that ended.
func (a *App) OnRemote(fn func(note string)) (cancel func()) {
	f := &fn
	r := &a.remote
	r.mu.Lock()
	r.watchers = append(slices.Clone(r.watchers), f)
	r.mu.Unlock()
	return func() {
		r.mu.Lock()
		r.watchers = slices.DeleteFunc(slices.Clone(r.watchers), func(g *func(string)) bool { return g == f })
		r.mu.Unlock()
	}
}

func (a *App) notifyRemote(note string) {
	r := &a.remote
	r.mu.Lock()
	fns := r.watchers
	r.mu.Unlock()
	for _, fn := range fns {
		(*fn)(note)
	}
}
