package app

// Control from a phone (#560): Settings › Desktop › Remote control lets a
// phone's browser control this computer, from a page internal/phoneremote
// serves on one address of a private network. remote.json keeps whether
// it's on, its network and port, whether phones stay paired, and, then,
// the hashes of their tokens; the window shows the QR code, the phone's
// ask and the code it types (the root package's remotephone.go).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/egoist/mygo/i18n"

	"github.com/fzn0x/mixmusic/internal/phoneremote"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/remote"
	"github.com/fzn0x/mixmusic/locales"
)

// PhonePort is the port phones reach this computer at, unless the user
// sets another.
const PhonePort = 8285

// PhoneNetwork is an address of this computer phones may reach it at, and
// the name of its network adapter.
type PhoneNetwork struct {
	Addr string
	Name string
}

// PhoneAsk is a phone's ask to control this computer, which the window
// asks its user about.
type PhoneAsk struct {
	Name   string
	answer chan bool
}

// phoneState is control from a phone's, in remoteState: the server while
// it runs, at addr, and why it doesn't run where it's on; the phone that
// asks to pair, and the code one types; and the look the window gives
// the page.
type phoneState struct {
	server  *phoneremote.Server
	addr    string
	problem error
	ask     *PhoneAsk
	code    *RemoteCode
	look    func() map[string]string
}

// errNoPhoneNetwork: the computer has no private network address.
var errNoPhoneNetwork = errors.New("no private network address")

// phonePortBusy is the error of a port another program uses.
type phonePortBusy struct{ port int }

func (e phonePortBusy) Error() string { return "port " + strconv.Itoa(e.port) + " is in use" }

// PhoneOn reports whether phones may control this computer.
func (rc *Remote) PhoneOn() bool { return rc.a.remoteKept().Phone }

// SetPhoneOn lets phones control this computer, or no longer: off, every
// phone's access ends at once.
func (rc *Remote) SetPhoneOn(on bool) error {
	a := rc.a
	f, err := a.remoteFile()
	if err != nil {
		return err
	}
	if err := f.Update(func(v *remoteFile) error { v.Phone = on; return nil }); err != nil {
		return err
	}
	if on {
		a.startPhone()
	} else {
		a.stopPhone()
	}
	a.notifyRemote("")
	return nil
}

// PhoneURL is the address the QR code opens, with a secret that pairs one
// phone once, until the time it returns; false while the server doesn't
// run.
func (rc *Remote) PhoneURL() (string, time.Time, bool) {
	srv := rc.a.phoneServer()
	if srv == nil {
		return "", time.Time{}, false
	}
	url, until := srv.URL()
	return url, until, true
}

// PhoneAddress is the address phones type, as "http://192.168.1.20:8285",
// or "" while the server doesn't run.
func (rc *Remote) PhoneAddress() string {
	r := &rc.a.remote
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.phone.server == nil {
		return ""
	}
	return "http://" + r.phone.addr
}

// PhoneProblem tells why the server doesn't run while it's on, or "".
func (rc *Remote) PhoneProblem() string {
	r := &rc.a.remote
	r.mu.Lock()
	err := r.phone.problem
	r.mu.Unlock()
	var busy phonePortBusy
	switch {
	case err == nil:
		return ""
	case errors.Is(err, errNoPhoneNetwork):
		return locales.PhoneRemoteNoAddress()
	case errors.As(err, &busy):
		return locales.PhoneRemotePortBusy(strconv.Itoa(busy.port))
	}
	return locales.PhoneRemoteCantStart(ErrorText(err))
}

// PhoneNetworks are the addresses phones may reach this computer at, Wi-Fi
// and Ethernet first, then virtual and VPN adapters, and the one chosen.
func (rc *Remote) PhoneNetworks() (all []PhoneNetwork, chosen string) {
	all = phoneNetworks()
	return all, chooseNetwork(all, rc.a.remoteKept().PhoneAddr)
}

// SetPhoneNetwork has phones reach this computer at addr, one of
// PhoneNetworks.
func (rc *Remote) SetPhoneNetwork(addr string) error {
	return rc.a.setPhone(func(v *remoteFile) { v.PhoneAddr = addr })
}

// PhonePort is the port phones reach this computer at.
func (rc *Remote) PhonePort() int {
	if p := rc.a.remoteKept().PhonePort; p != 0 {
		return p
	}
	return PhonePort
}

// SetPhonePort has phones reach this computer at port, from 1024 to 65535.
func (rc *Remote) SetPhonePort(port int) error {
	if port < 1024 || port > 65535 {
		return wordedLater(fmt.Sprintf("port %d is out of range", port), locales.PhoneRemotePortInvalid, nil)
	}
	return rc.a.setPhone(func(v *remoteFile) { v.PhonePort = port })
}

// KeepPhones reports whether phones stay paired while unused, and from
// start to start.
func (rc *Remote) KeepPhones() bool { return rc.a.remoteKept().KeepPhones }

// SetKeepPhones keeps phones paired, or no longer: then a phone unused for
// 30 minutes, and every phone at the next start, pairs again.
func (rc *Remote) SetKeepPhones(keep bool) error {
	a := rc.a
	f, err := a.remoteFile()
	if err != nil {
		return err
	}
	if err := f.Update(func(v *remoteFile) error { v.KeepPhones = keep; return nil }); err != nil {
		return err
	}
	if srv := a.phoneServer(); srv != nil {
		srv.SetKeep(keep)
	} else if !keep {
		_ = f.Update(func(v *remoteFile) error { v.Phones = nil; return nil })
	}
	a.notifyRemote("")
	return nil
}

// Phones are the phones paired, in the order they paired.
func (rc *Remote) Phones() []phoneremote.Phone {
	if srv := rc.a.phoneServer(); srv != nil {
		return srv.Phones()
	}
	return nil
}

// RemovePhone unpairs a phone: its access ends at once.
func (rc *Remote) RemovePhone(id string) {
	if srv := rc.a.phoneServer(); srv != nil {
		srv.Remove(id)
	}
}

// PhoneAsk is the phone that asks to control this computer, while one
// does.
func (rc *Remote) PhoneAsk() (PhoneAsk, bool) {
	r := &rc.a.remote
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.phone.ask == nil {
		return PhoneAsk{}, false
	}
	return *r.phone.ask, true
}

// AnswerPhone answers the phone that asks: allow lets it control this
// computer.
func (rc *Remote) AnswerPhone(allow bool) {
	r := &rc.a.remote
	r.mu.Lock()
	ask := r.phone.ask
	r.phone.ask = nil
	r.mu.Unlock()
	if ask != nil {
		ask.answer <- allow
	}
	rc.a.notifyRemote("")
}

// PhoneCode is the code a phone types to pair, while one shows.
func (rc *Remote) PhoneCode() (RemoteCode, bool) {
	r := &rc.a.remote
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.phone.code == nil {
		return RemoteCode{}, false
	}
	return *r.phone.code, true
}

// CancelPhoneCode ends the pairing whose code shows: the user refused it.
func (rc *Remote) CancelPhoneCode() {
	r := &rc.a.remote
	r.mu.Lock()
	code := r.phone.code
	r.mu.Unlock()
	if code != nil && code.cancel != nil {
		code.cancel()
	}
}

// SetPhoneLook has the page take the window's colors, by the names of
// page/app.css's variables, from look.
func (rc *Remote) SetPhoneLook(look func() map[string]string) {
	r := &rc.a.remote
	r.mu.Lock()
	r.phone.look = look
	r.mu.Unlock()
}

// phoneServer is the server while it runs.
func (a *App) phoneServer() *phoneremote.Server {
	r := &a.remote
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.phone.server
}

// setPhone keeps a change of the server's network or port, and starts it
// again there, where it's on.
func (a *App) setPhone(change func(v *remoteFile)) error {
	f, err := a.remoteFile()
	if err != nil {
		return err
	}
	if err := f.Update(func(v *remoteFile) error { change(v); return nil }); err != nil {
		return err
	}
	if a.remoteKept().Phone {
		a.stopPhone()
		a.startPhone()
	}
	a.notifyRemote("")
	return nil
}

// startPhone starts the server on the network and port chosen, with the
// phones kept, unless it runs. Where it can't, PhoneProblem tells why.
func (a *App) startPhone() {
	r := &a.remote
	r.flushing.Do(func() { a.OnFlush(a.closeRemote) })
	kept := a.remoteKept()
	all := phoneNetworks()
	host := chooseNetwork(all, kept.PhoneAddr)
	port := kept.PhonePort
	if port == 0 {
		port = PhonePort
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.phone.server != nil {
		return
	}
	if o := a.opts.Remote; o != nil && o.PhoneListen != nil {
		host = "127.0.0.1"
	}
	if host == "" {
		r.phone.problem = errNoPhoneNetwork
		return
	}
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	listen := func() (net.Listener, error) { return net.Listen("tcp", addr) }
	if o := a.opts.Remote; o != nil && o.PhoneListen != nil {
		listen = o.PhoneListen
	}
	ln, err := listen()
	if err != nil {
		if addrInUse(err) {
			err = phonePortBusy{port}
		}
		r.phone.problem = err
		log.Printf("mixmusic: control from a phone: %v", err)
		return
	}
	addr = ln.Addr().String()
	var phones []phoneremote.Phone
	if kept.KeepPhones {
		phones = kept.Phones
	}
	srv := phoneremote.New(phoneremote.Config{Addr: addr, Host: phoneHost{a}, Keep: kept.KeepPhones, Phones: phones,
		OnPhones: a.keepPhones})
	go func() {
		if err := srv.Serve(ln); err != nil {
			log.Printf("mixmusic: control from a phone: %v", err)
		}
	}()
	r.phone.server, r.phone.addr, r.phone.problem = srv, addr, nil
	log.Printf("mixmusic: control from a phone: on, at %s", addr)
}

// stopPhone stops the server: every phone's access ends, and an ask or a
// code that shows goes.
func (a *App) stopPhone() {
	r := &a.remote
	r.mu.Lock()
	srv, ask := r.phone.server, r.phone.ask
	r.phone.server, r.phone.addr, r.phone.problem, r.phone.ask = nil, "", nil, nil
	r.mu.Unlock()
	if ask != nil {
		ask.answer <- false
	}
	if srv != nil {
		srv.Close()
		log.Print("mixmusic: control from a phone: off")
	}
}

// keepPhones keeps the phones paired in remote.json, while they're kept:
// otherwise none is kept, and every phone pairs again at the next start.
func (a *App) keepPhones(phones []phoneremote.Phone) {
	if f, err := a.remoteFile(); err == nil {
		err := f.Update(func(v *remoteFile) error {
			v.Phones = nil
			if v.KeepPhones {
				v.Phones = phones
			}
			return nil
		})
		if err != nil {
			log.Printf("mixmusic: control from a phone: keeping the phones: %v", err)
		}
	}
	a.notifyRemote("")
}

// phoneHost is the app as the page controls it.
type phoneHost struct{ a *App }

func (h phoneHost) State() remote.State           { return remoteHost(h).State() }
func (h phoneHost) Do(c remote.Command)           { remoteHost(h).Do(c) }
func (h phoneHost) Watch(fn func()) (stop func()) { return remoteHost(h).Watch(fn) }

// Cover is the cover of the queue's entry, or the track that plays for
// "": a music file's too.
func (h phoneHost) Cover(ctx context.Context, entry string) ([]byte, error) {
	p := remoteHost(h).player()
	if p == nil {
		return nil, errors.New("no player")
	}
	st := p.State()
	i := st.Index
	if entry != "" {
		i = slices.IndexFunc(st.Queue, func(it player.Item) bool { return it.UID == entry })
	}
	if i < 0 || i >= len(st.Queue) {
		return nil, errors.New("no such entry")
	}
	url := controlsArtwork(st.Queue[i].Track.Artwork)
	if url == "" {
		return nil, errors.New("no cover")
	}
	return h.a.coverBytes(ctx, url)
}

// Search finds up to 10 songs, videos, albums, artists and playlists, as
// the assistants' search does.
func (h phoneHost) Search(ctx context.Context, query string) (json.RawMessage, error) {
	args, _ := json.Marshal(map[string]any{"query": query, "limit": 10})
	res, err := h.a.toolSearch(ctx, args)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(res.Text), nil
}

// Play plays what a search found, now, next or last.
func (h phoneHost) Play(ctx context.Context, id, when string) error {
	args, _ := json.Marshal(map[string]string{"id": id, "when": when})
	_, err := h.a.toolPlayResult(ctx, args)
	return err
}

// Look is the page's: the computer's name, its colors as the window gives
// them, and its words in the language of MixMusic's interface.
func (h phoneHost) Look() phoneremote.Look {
	a := h.a
	r := &a.remote
	r.mu.Lock()
	look := r.phone.look
	r.mu.Unlock()
	var colors map[string]string
	if look != nil {
		colors = look()
	}
	name := a.remoteOptions().Name
	lang := i18n.Locale()
	return phoneremote.Look{Computer: name, Lang: lang, Dir: i18n.Direction(lang).String(), Colors: colors, Words: phoneWords(name)}
}

// phoneWords are the page's words, by the keys app.js reads. A word with
// {title}, or another name in braces, has it filled in by the page.
func phoneWords(name string) map[string]string {
	const title = "{title}"
	return map[string]string{
		"title": locales.PhonePageTitle(name), "introQR": locales.PhonePageIntro(name),
		"introCode": locales.RemotePageAskPair(name), "typeCode": locales.RemotePageTypeCode(name),
		"name": locales.PhonePageName(), "code": locales.RemotePageCode(), "pair": locales.RemotePagePair(),
		"getCode": locales.PhonePageGetCode(), "waiting": locales.PhonePageWaiting(name),
		"checking": locales.RemotePageChecking(name), "wrong": locales.PhonePageWrong(name),
		"expired": locales.PhonePageExpired(), "refused": locales.PhonePageRefused(name),
		"canceled": locales.PhonePageCanceled(name), "busy": locales.PhonePageBusy(name),
		"nameNeeded": locales.PhonePageNameNeeded(), "connecting": locales.RemotePageConnecting(name),
		"offline": locales.PhonePageOffline(name), "unpaired": locales.PhonePageUnpaired(name),
		"nothing": locales.RemotePageNothing(name), "play": locales.PlayerPlay(), "pause": locales.PlayerPause(),
		"next": locales.PlayerNext(), "previous": locales.PlayerPrevious(), "shuffle": locales.PlayerShuffle(),
		"repeatOff": locales.PlayerRepeatOff(), "repeatAll": locales.PlayerRepeatAll(),
		"repeatOne": locales.PlayerRepeatOne(), "mute": locales.VolumeMute(), "unmute": locales.VolumeUnmute(),
		"volume": locales.PlayerVolume(), "seek": locales.PlayerSeek(), "upNext": locales.RemoteQueueNext(name),
		"clear": locales.RemoteQueueClear(), "clearLabel": locales.RemoteQueueClearLabel(name),
		"remove": locales.PanelRemoveTrack(title), "moveUp": locales.PhonePageMoveTitleUp(title),
		"moveDown": locales.PhonePageMoveTitleDown(title), "search": locales.HomeSearchMusic(),
		// ArrangeMoved takes numbers, which only the page knows.
		"moved":  locales.Catalog.Say("arrangeMoved", map[string]any{"title": title, "place": "{place}", "total": "{total}"}),
		"seekAt": locales.MiniSeekValue("{at}", "{total}"),
		"songs":  locales.SearchSongs(), "videos": locales.SearchVideos(), "albums": locales.SearchAlbums(),
		"artists": locales.SearchArtists(), "playlists": locales.SearchPlaylists(),
		"playNext": locales.QueueButtonPlayNext(title), "addToQueue": locales.QueueButtonAdd(title),
		"searching": locales.PhonePageSearching(), "noResults": locales.PhonePageNoResults(),
		"searchFailed": locales.PhonePageSearchFailed(),
	}
}

// Ask asks the window's user whether the phone named name may control
// this computer, until they answer or ctx ends.
func (h phoneHost) Ask(ctx context.Context, name string) (bool, error) {
	a := h.a
	r := &a.remote
	ask := &PhoneAsk{Name: name, answer: make(chan bool, 1)}
	r.mu.Lock()
	r.phone.ask = ask
	r.mu.Unlock()
	log.Printf("mixmusic: control from a phone: %s asks to pair", name)
	a.notifyRemote("")
	defer func() {
		r.mu.Lock()
		if r.phone.ask == ask {
			r.phone.ask = nil
		}
		r.mu.Unlock()
		a.notifyRemote("")
	}()
	select {
	case allow := <-ask.answer:
		if allow {
			log.Printf("mixmusic: control from a phone: %s may control this computer", name)
		}
		return allow, nil
	case <-ctx.Done():
		return false, ctx.Err()
	}
}

// ShowCode shows the code a phone types to pair, until hide.
func (h phoneHost) ShowCode(name, code string, until time.Time, cancel func()) (hide func()) {
	a := h.a
	r := &a.remote
	shown := &RemoteCode{Name: name, Code: code, Until: until, cancel: cancel}
	r.mu.Lock()
	r.phone.code = shown
	r.mu.Unlock()
	a.notifyRemote("")
	return func() {
		r.mu.Lock()
		if r.phone.code == shown {
			r.phone.code = nil
		}
		r.mu.Unlock()
		a.notifyRemote("")
	}
}

// phoneNetworks are the computer's private IPv4 addresses, as ownAddrs
// finds them, with their adapters' names: Wi-Fi and Ethernet first, then
// virtual adapters and VPNs, as a VM's, WSL's or Tailscale's. Tests give
// theirs.
var phoneNetworks = func() []PhoneNetwork {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	type found struct {
		PhoneNetwork
		virtual bool
		ip      netip.Addr
	}
	var out []found
	for _, ifi := range ifaces {
		if ifi.Flags&net.FlagUp == 0 || ifi.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := ifi.Addrs()
		if err != nil {
			continue
		}
		for _, ad := range addrs {
			ipn, ok := ad.(*net.IPNet)
			if !ok {
				continue
			}
			ip, ok := netip.AddrFromSlice(ipn.IP)
			if ip = ip.Unmap(); !ok || !ip.Is4() || !(ip.IsPrivate() || sharedRange.Contains(ip)) {
				continue
			}
			virtual := ifi.Flags&net.FlagPointToPoint != 0 || sharedRange.Contains(ip) || virtualAdapter(ifi.Name)
			out = append(out, found{PhoneNetwork{Addr: ip.String(), Name: ifi.Name}, virtual, ip})
		}
	}
	slices.SortStableFunc(out, func(x, y found) int {
		if x.virtual != y.virtual {
			if x.virtual {
				return 1
			}
			return -1
		}
		return x.ip.Compare(y.ip)
	})
	nets := make([]PhoneNetwork, len(out))
	for i, f := range out {
		nets[i] = f.PhoneNetwork
	}
	return nets
}

// virtualAdapter tells whether an adapter's name is a virtual machine's,
// a container's or a VPN's.
func virtualAdapter(name string) bool {
	n := strings.ToLower(name)
	for _, w := range []string{"virtual", "vethernet", "vmware", "vmnet", "vbox", "hyper-v", "docker", "br-", "veth",
		"virbr", "tailscale", "zerotier", "wireguard", "wg", "tun", "tap", "utun", "vpn", "bridge", "loopback"} {
		if strings.Contains(n, w) {
			return true
		}
	}
	return false
}

// chooseNetwork is the address chosen among all: the one kept, while the
// computer has it, else the first.
func chooseNetwork(all []PhoneNetwork, kept string) string {
	if slices.ContainsFunc(all, func(n PhoneNetwork) bool { return n.Addr == kept }) {
		return kept
	}
	if len(all) > 0 {
		return all[0].Addr
	}
	return ""
}

// addrInUse tells whether a listen failed because another program has
// the port: EADDRINUSE, or Windows' WSAEADDRINUSE.
func addrInUse(err error) bool {
	var errno syscall.Errno
	return errors.As(err, &errno) && (errno == syscall.EADDRINUSE || errno == 10048)
}
