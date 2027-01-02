// Package plex is a client of Plex: of plex.tv, which signs in by a code
// typed at plex.tv/link and lists the servers an account reaches, and of a
// Plex Media Server's API (https://developer.plex.tv/pms/), a
// sources.Source of its music libraries.
//
// Every call says who calls, as Plex asks: the product, its version and
// an ID this install made up, which the account's Authorized Devices list
// and the server's dashboard show it by, and the token in the X-Plex-Token
// header, never in an address, as a proxy's log would keep it. Answers are
// JSON, asked for with Accept; Plex sends some numbers and flags as
// numbers, others as strings, which the types here take both of.
package plex

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// maxAnswer bounds the bytes of an answer.
const maxAnswer = 64 << 20

// The hosts of plex.tv: its sign-in, and the list of an account's servers.
const (
	tvHost      = "https://plex.tv"
	clientsHost = "https://clients.plex.tv"
)

var (
	// ErrNotServer is why a call failed whose answer isn't a Plex server's.
	ErrNotServer = errors.New("plex: the answer isn't a Plex server's")
	// ErrRefused is Plex refusing the token: signed out on plex.tv, or a
	// server that no longer shares itself with the account.
	ErrRefused = errors.New("plex: the token was refused")
	// ErrNotFound is the server answering that it has no such item.
	ErrNotFound = errors.New("plex: no such item")
	// ErrPinGone is plex.tv answering that the code it gave is no more:
	// it ran out before it was typed.
	ErrPinGone = errors.New("plex: the code ran out")
	// ErrNoMusic is a server with no music library.
	ErrNoMusic = errors.New("plex: the server has no music library")
	// ErrUnreachable is a server none of whose addresses answers.
	ErrUnreachable = errors.New("plex: no address of the server answers")
)

// StatusError is an answer of another status than the call's.
type StatusError struct{ Status int }

func (e *StatusError) Error() string { return fmt.Sprintf("plex: HTTP %d", e.Status) }

// Identity is who calls: MixMusic's version, and ClientID, which tells
// this install apart from the account's other devices: made once
// (NewClientID), and kept.
type Identity struct {
	ClientID string `json:"clientId"`
	Version  string `json:"version,omitempty"`
}

// NewClientID makes the ID of a new install.
func NewClientID() string {
	var b [16]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// device names the system MixMusic runs on.
func device() string {
	switch runtime.GOOS {
	case "windows":
		return "Windows"
	case "darwin":
		return "macOS"
	case "linux":
		return "Linux"
	case "android":
		return "Android"
	case "ios":
		return "iOS"
	}
	return runtime.GOOS
}

// sign adds who calls to h, with token once there is one: not the
// platform, which a transcode's address says itself (transcodeQuery).
func (id Identity) sign(h http.Header, token string) {
	version := id.Version
	if version == "" {
		version = "dev"
	}
	h.Set("X-Plex-Product", "MixMusic")
	h.Set("X-Plex-Version", version)
	h.Set("X-Plex-Client-Identifier", id.ClientID)
	h.Set("X-Plex-Device", device())
	h.Set("X-Plex-Device-Name", "MixMusic on "+device())
	if token != "" {
		h.Set("X-Plex-Token", token)
	}
}

// call calls address with method, as id with token, and decodes the
// answer into out, when not nil.
func call(ctx context.Context, client *http.Client, id Identity, token, method, address string, out any) (http.Header, error) {
	req, err := http.NewRequestWithContext(ctx, method, address, nil)
	if err != nil {
		return nil, err
	}
	id.sign(req.Header, token)
	// A transcode's address names its platform (transcodeQuery): the
	// header would name another.
	if req.URL.Query().Get("X-Plex-Platform") == "" {
		req.Header.Set("X-Plex-Platform", device())
	}
	req.Header.Set("Accept", "application/json")
	res, err := client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, fmt.Errorf("plex: %s: %w", pathOf(address), err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer))
	if err != nil {
		return nil, fmt.Errorf("plex: %s: %w", pathOf(address), err)
	}
	switch {
	case res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden:
		return nil, ErrRefused
	case res.StatusCode == http.StatusNotFound:
		return nil, ErrNotFound
	case res.StatusCode >= 300:
		return nil, &StatusError{Status: res.StatusCode}
	}
	if out == nil {
		return res.Header, nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return nil, fmt.Errorf("%w (%v)", ErrNotServer, err)
	}
	return res.Header, nil
}

// pathOf is the path of address, as the errors name it: not its query,
// which may hold a search's words.
func pathOf(address string) string {
	if u, err := url.Parse(address); err == nil {
		return u.Path
	}
	return ""
}

// The lenient types of Plex's JSON, which names a number or a flag as a
// number in one answer and a string in another.

// num is a number, as a number or a string.
type num float64

func (n *num) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "" || s == "null" {
		*n = 0
		return nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return nil // a field of another kind than it should be is left out
	}
	*n = num(f)
	return nil
}

// flag is true or false, as a bool, a number or a string.
type flag bool

func (f *flag) UnmarshalJSON(b []byte) error {
	s := strings.ToLower(strings.Trim(string(b), `"`))
	*f = flag(s == "true" || s == "1")
	return nil
}

// str is a string, as a string or a number: ratingKey, which Plex says is
// opaque.
type str string

func (s *str) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '"' {
		var v string
		if err := json.Unmarshal(b, &v); err != nil {
			return err
		}
		*s = str(v)
		return nil
	}
	if string(b) == "null" {
		*s = ""
		return nil
	}
	*s = str(b)
	return nil
}

// Account calls plex.tv as a user: its sign-in, and the list of the
// servers the user reaches.
type Account struct {
	http  *http.Client
	id    Identity
	Token string
	// tv and clients are plex.tv's hosts: tests' servers stand in.
	tv, clients string
}

// NewAccount returns a client of plex.tv, as id, signed in with token, or
// not yet for "".
func NewAccount(id Identity, token string, client *http.Client) *Account {
	if client == nil {
		client = http.DefaultClient
	}
	return &Account{http: client, id: id, Token: token, tv: tvHost, clients: clientsHost}
}

// At has a calls go to host, for plex.tv's two: a test's server.
func (a *Account) At(host string) *Account {
	a.tv, a.clients = strings.TrimRight(host, "/"), strings.TrimRight(host, "/")
	return a
}

// Pin is a code of plex.tv's sign-in: ID polls it, Code is what the user
// types at plex.tv/link, and Token is the user's token once they did.
type Pin struct {
	ID    int64
	Code  string
	Token string
}

// pin is plex.tv's answer of a code.
type pin struct {
	ID        num    `json:"id"`
	Code      string `json:"code"`
	AuthToken string `json:"authToken"`
}

// NewPin asks plex.tv for a code the user types at plex.tv/link: a short
// one, as Plex makes for that page, which runs out within minutes.
func (a *Account) NewPin(ctx context.Context) (Pin, error) {
	var out pin
	if _, err := call(ctx, a.http, a.id, "", http.MethodPost, a.tv+"/api/v2/pins", &out); err != nil {
		return Pin{}, err
	}
	if out.ID == 0 || out.Code == "" {
		return Pin{}, ErrNotServer
	}
	return Pin{ID: int64(out.ID), Code: out.Code}, nil
}

// CheckPin asks plex.tv whether the code of id was typed: the Pin has the
// user's token once it was, which the account keeps, and ErrPinGone once
// the code ran out.
func (a *Account) CheckPin(ctx context.Context, id int64) (Pin, error) {
	var out pin
	_, err := call(ctx, a.http, a.id, "", http.MethodGet, a.tv+"/api/v2/pins/"+strconv.FormatInt(id, 10), &out)
	var se *StatusError
	switch {
	case errors.Is(err, ErrNotFound), errors.As(err, &se) && se.Status == http.StatusGone:
		return Pin{}, ErrPinGone
	case err != nil:
		return Pin{}, err
	}
	if out.AuthToken != "" {
		a.Token = out.AuthToken
	}
	return Pin{ID: id, Code: out.Code, Token: out.AuthToken}, nil
}

// WaitPin checks the code of id once a second, as plex.tv asks, until the
// user typed it, it ran out or ctx ends.
func (a *Account) WaitPin(ctx context.Context, id int64) (Pin, error) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		p, err := a.CheckPin(ctx, id)
		switch {
		case err == nil && p.Token != "":
			return p, nil
		case errors.Is(err, ErrPinGone), errors.Is(err, ErrRefused):
			return Pin{}, ErrPinGone
		case err != nil && ctx.Err() != nil:
			return Pin{}, ctx.Err()
		}
		// Another error, as the network's for a moment, tries again.
		select {
		case <-ctx.Done():
			return Pin{}, ctx.Err()
		case <-t.C:
		}
	}
}

// User returns the name of the user signed in: ErrRefused once plex.tv no
// longer takes the token.
func (a *Account) User(ctx context.Context) (string, error) {
	var out struct {
		Username string `json:"username"`
		Title    string `json:"title"`
	}
	if _, err := call(ctx, a.http, a.id, a.Token, http.MethodGet, a.tv+"/api/v2/user", &out); err != nil {
		return "", err
	}
	if out.Username != "" {
		return out.Username, nil
	}
	return out.Title, nil
}

// Resource is a server the account reaches: its name, the ID it tells
// itself by (Info.MachineID), the token it takes, whether the user owns
// it, and its addresses.
type Resource struct {
	Name        string
	ClientID    string
	AccessToken string
	Owned       bool
	Connections []Connection
}

// Connection is an address of a server: on the local network, over the
// internet, or through Plex's relay, whose bandwidth is small. Address and
// Port are its host's, of which a local address is also asked over plain
// http: a router that guards against DNS rebinding resolves no plex.direct
// name of a private address.
type Connection struct {
	URI          string `json:"uri"`
	Address      string `json:"address,omitempty"`
	Port         int    `json:"port,omitempty"`
	Local, Relay bool   `json:",omitempty"`
	HTTPS, IPv6  bool   `json:",omitempty"`
}

// Servers returns the Plex servers the account reaches, its own first, and
// of each kind those online first.
func (a *Account) Servers(ctx context.Context) ([]Resource, error) {
	var out []struct {
		Name             string `json:"name"`
		ClientIdentifier string `json:"clientIdentifier"`
		AccessToken      string `json:"accessToken"`
		Provides         string `json:"provides"`
		Owned            flag   `json:"owned"`
		Presence         *flag  `json:"presence"`
		Connections      []struct {
			URI      string `json:"uri"`
			Protocol string `json:"protocol"`
			Address  string `json:"address"`
			Port     num    `json:"port"`
			Local    flag   `json:"local"`
			Relay    flag   `json:"relay"`
			IPv6     flag   `json:"IPv6"`
		} `json:"connections"`
	}
	q := url.Values{"includeHttps": {"1"}, "includeRelay": {"1"}, "includeIPv6": {"1"}}
	if _, err := call(ctx, a.http, a.id, a.Token, http.MethodGet, a.clients+"/api/v2/resources?"+q.Encode(), &out); err != nil {
		return nil, err
	}
	var servers []Resource
	online := map[string]bool{}
	for _, r := range out {
		if !slices.Contains(strings.Split(r.Provides, ","), "server") || r.ClientIdentifier == "" {
			continue
		}
		s := Resource{Name: r.Name, ClientID: r.ClientIdentifier, AccessToken: r.AccessToken, Owned: bool(r.Owned)}
		online[s.ClientID] = r.Presence == nil || bool(*r.Presence)
		for _, c := range r.Connections {
			if c.URI == "" {
				continue
			}
			s.Connections = append(s.Connections, Connection{URI: strings.TrimRight(c.URI, "/"), Address: c.Address, Port: int(c.Port),
				Local: bool(c.Local), Relay: bool(c.Relay), HTTPS: c.Protocol == "https" || strings.HasPrefix(c.URI, "https:"), IPv6: bool(c.IPv6)})
		}
		servers = append(servers, s)
	}
	order := func(r Resource) int {
		n := 0
		if !r.Owned {
			n += 2
		}
		if !online[r.ClientID] {
			n++
		}
		return n
	}
	slices.SortStableFunc(servers, func(x, y Resource) int { return order(x) - order(y) })
	return servers, nil
}

// reachTimeout bounds the wait for one address of a server.
const reachTimeout = 5 * time.Second

// Reach returns the address of r that answers, asking each at once: of
// those that answer, the one Plex would have chosen, on the local network
// before the internet and the relay last, https before http, IPv4 before
// IPv6, without waiting for those after it once it answered. A server
// shared with the user is reached over the internet alone, as its local
// addresses are another network's. An address of plain http is asked only
// when plain says it may be, as on the local network, where the token may
// travel unencrypted; with none, only one of a private or loopback IP.
func Reach(ctx context.Context, client *http.Client, id Identity, r Resource, plain func(uri string) bool) (string, error) {
	if plain == nil {
		plain = privateHTTP
	}
	type try struct {
		uri  string
		rank int
	}
	var tries []try
	add := func(uri string, rank int) {
		if !strings.HasPrefix(uri, "https:") && !plain(uri) {
			return
		}
		tries = append(tries, try{uri, rank})
	}
	for _, c := range r.Connections {
		if c.Local && !r.Owned {
			continue
		}
		rank := 0
		switch {
		case c.Relay:
			rank = 200
		case !c.Local:
			rank = 100
		}
		if c.IPv6 {
			rank++
		}
		if c.HTTPS {
			add(c.URI, rank)
		} else {
			add(c.URI, rank+10)
		}
		if c.Local && c.HTTPS && c.Address != "" && c.Port > 0 {
			add("http://"+net.JoinHostPort(c.Address, strconv.Itoa(c.Port)), rank+10)
		}
	}
	slices.SortStableFunc(tries, func(x, y try) int { return x.rank - y.rank })
	tries = slices.CompactFunc(tries, func(x, y try) bool { return x.uri == y.uri })
	if len(tries) == 0 {
		return "", ErrUnreachable
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	type result struct {
		i  int
		ok bool
	}
	results := make(chan result, len(tries))
	for i, t := range tries {
		go func() {
			ctx, cancel := context.WithTimeout(ctx, reachTimeout)
			defer cancel()
			info, err := New(Credentials{Server: t.uri, Identity: id}, client).Info(ctx)
			results <- result{i, err == nil && info.MachineID == r.ClientID}
		}()
	}
	done := make([]bool, len(tries))
	answered := make([]bool, len(tries))
	for range tries {
		res := <-results
		done[res.i], answered[res.i] = true, res.ok
		// The best that answered, once none before it may still answer.
		for i := range tries {
			if !done[i] {
				break
			}
			if answered[i] {
				return tries[i].uri, nil
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return "", ErrUnreachable
}

// privateHTTP tells whether the address of uri is a private or loopback
// IP, which plain http may go to.
func privateHTTP(uri string) bool {
	u, err := url.Parse(uri)
	if err != nil {
		return false
	}
	ip, err := netip.ParseAddr(u.Hostname())
	return err == nil && (ip.IsPrivate() || ip.IsLoopback())
}

// Credentials sign in to a server: its address, and the token it takes.
// MachineID, Owned and Connections are the server's as plex.tv listed
// them, whose addresses the client reaches again (Reach) when the one it
// calls stops answering, as a phone's does away from home; Plain tells
// which of them plain http may go to, and Refresh, when set, lists the
// server's addresses anew, as plex.tv has them now, once none of those
// kept answers: a home's address changes, and its plex.direct name with it.
type Credentials struct {
	Server string
	Token  string
	Identity
	MachineID   string
	Owned       bool
	Connections []Connection
	Plain       func(uri string) bool
	Refresh     func(ctx context.Context) ([]Connection, error)
}

// reachAgainAfter is how soon after the client reached the server anew it
// may again, so that a server down isn't asked at every address each call;
// reachFor bounds a reach anew, which no one call's end cuts short.
const (
	reachAgainAfter = 30 * time.Second
	reachFor        = 2*reachTimeout + 20*time.Second
)

// Client calls a Plex Media Server's API.
type Client struct {
	http  *http.Client
	creds Credentials

	// mu guards the server's address and addresses, which a reach anew
	// changes, when it ended last, the reach under way, which the calls
	// that failed meanwhile wait for, the plain http addresses whose
	// server was checked to be this one, and those whose check failed
	// lately, of the generation of checks gen, which a network change and
	// a reach begin anew, and the server's music libraries, found once.
	mu       sync.Mutex
	reached  time.Time
	reaching chan struct{}
	checked  map[string]bool
	failed   map[string]failedCheck
	gen      int
	sections []string
	// moved hears of an address the client reached the server at anew,
	// and of its addresses, when they were listed anew.
	moved func(server string, connections []Connection)
}

// New returns a client of the server of c, which calls it with client.
func New(c Credentials, client *http.Client) *Client {
	if client == nil {
		client = http.DefaultClient
	}
	c.Server = strings.TrimRight(c.Server, "/")
	return &Client{http: client, creds: c, checked: map[string]bool{}, failed: map[string]failedCheck{}}
}

// failedCheck is a check of a plain http address that failed, at when, and
// why: another server's answer (errNotThis), or none.
type failedCheck struct {
	at  time.Time
	err error
}

// checkAgainAfter is how soon a check that failed is made again, so that
// the covers of an address left don't each ask it.
const checkAgainAfter = 30 * time.Second

// OnMove has moved hear of the address the client reached the server at
// anew, and of the server's addresses.
func (c *Client) OnMove(moved func(server string, connections []Connection)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.moved = moved
}

// Server returns the address the client calls.
func (c *Client) Server() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.creds.Server
}

// Authorize adds the token to req, a request of one of the server's
// addresses, as of a cover or a stream, and reports whether it is one: of
// the one called, or another the client knows, as the one a song started
// streaming from before the client moved. An address of plain http gets
// none once another server answered its check (checkPlain): on another
// network, another server may answer there. A check that got no answer
// leaves the request its token, as none would answer it either, and a
// request that lost it would be refused for good.
func (c *Client) Authorize(req *http.Request) bool {
	at := req.URL.Scheme + "://" + req.URL.Host + req.URL.Path
	base := ""
	c.mu.Lock()
	bases := []string{c.creds.Server}
	for _, conn := range c.creds.Connections {
		bases = append(bases, conn.URI)
		if conn.Local && conn.Address != "" && conn.Port > 0 {
			bases = append(bases, "http://"+net.JoinHostPort(conn.Address, strconv.Itoa(conn.Port)))
		}
	}
	c.mu.Unlock()
	for _, b := range bases {
		if strings.HasPrefix(at, b+"/") {
			base = b
			break
		}
	}
	if base == "" {
		return false
	}
	if strings.HasPrefix(base, "http:") {
		ctx, cancel := context.WithTimeout(req.Context(), reachTimeout)
		defer cancel()
		if errors.Is(c.checkPlain(ctx, base), errNotThis) {
			return false
		}
	}
	c.creds.Identity.sign(req.Header, c.creds.Token)
	return true
}

// NetworkChanged forgets which plain http addresses were checked to be
// this server's: on the network the computer joined, another may answer
// there.
func (c *Client) NetworkChanged() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.forgetChecks()
	// A reach that failed as the network went may be made again now.
	c.reached = time.Time{}
}

// forgetChecks begins a new generation of checks. c.mu is held.
func (c *Client) forgetChecks() {
	c.gen++
	clear(c.checked)
	clear(c.failed)
}

// address is the address of path, with query.
func (c *Client) address(path string, query url.Values) string {
	return at(c.Server(), path, query)
}

// at is the address of path at server, with query.
func at(server, path string, query url.Values) string {
	if len(query) == 0 {
		return server + path
	}
	return server + path + "?" + query.Encode()
}

// do calls path, with query, as method, into out: once more at another
// address of the server when the one it called doesn't answer, and the
// client moved meanwhile, or reached another. An address of plain http is
// called with the token only once its server was checked to be this one,
// as on another network another server may have the same address.
func (c *Client) do(ctx context.Context, method, path string, query url.Values, out any) (http.Header, error) {
	server := c.Server()
	err := c.checkPlain(ctx, server)
	if err == nil {
		var h http.Header
		h, err = call(ctx, c.http, c.creds.Identity, c.creds.Token, method, at(server, path, query), out)
		if err == nil {
			return h, nil
		}
	}
	if !unreachable(err) || ctx.Err() != nil {
		return nil, err
	}
	if !c.reachAgain(ctx, server) {
		return nil, err
	}
	server = c.Server()
	if err := c.checkPlain(ctx, server); err != nil {
		return nil, err
	}
	return call(ctx, c.http, c.creds.Identity, c.creds.Token, method, at(server, path, query), out)
}

// errNotThis is a server of plain http that answers, but isn't this one.
var errNotThis = &net.OpError{Op: "check", Net: "tcp", Err: errors.New("another server answers at this address")}

// checkPlain checks that the server at the plain http address server is
// this one, with no token: once a generation of checks, which a network
// change or a reach begins anew; a check that failed is made again after
// checkAgainAfter. A check that ended as a new generation began counts
// for neither.
func (c *Client) checkPlain(ctx context.Context, server string) error {
	if !strings.HasPrefix(server, "http:") || c.creds.MachineID == "" {
		return nil
	}
	c.mu.Lock()
	gen, ok := c.gen, c.checked[server]
	f, failed := c.failed[server]
	c.mu.Unlock()
	switch {
	case ok:
		return nil
	case failed && time.Since(f.at) < checkAgainAfter:
		return f.err
	}
	info, err := New(Credentials{Server: server, Identity: c.creds.Identity}, c.http).Info(ctx)
	switch {
	case errors.Is(err, ErrNotServer), err == nil && info.MachineID != c.creds.MachineID:
		err = errNotThis
	case err != nil && ctx.Err() != nil:
		return err // the caller's end, which tells nothing of the server
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.gen == gen {
		if err == nil {
			c.checked[server] = true
			delete(c.failed, server)
		} else {
			c.failed[server] = failedCheck{at: time.Now(), err: err}
		}
	}
	return err
}

// reachAgain reaches the server anew at the address of it that answers,
// and reports whether the client calls another address than was now: one
// reach at a time, which the calls that fail meanwhile wait for, and none
// within reachAgainAfter of the last. It asks the addresses kept, then
// those Refresh lists.
func (c *Client) reachAgain(ctx context.Context, was string) bool {
	c.mu.Lock()
	switch {
	case c.creds.Server != was:
		c.mu.Unlock()
		return true
	case c.reaching != nil:
		ch := c.reaching
		c.mu.Unlock()
		select {
		case <-ch:
		case <-ctx.Done():
			return false
		}
		return c.Server() != was
	case c.creds.MachineID == "" || len(c.creds.Connections) == 0 && c.creds.Refresh == nil || time.Since(c.reached) < reachAgainAfter:
		c.mu.Unlock()
		return false
	}
	ch := make(chan struct{})
	c.reaching = ch
	// Where it is now, the addresses of plain http are checked anew.
	c.forgetChecks()
	c.mu.Unlock()
	// A reach the calls share, of its own goroutine: one call's end ends
	// neither the reach nor the others' wait, and it waits no longer than
	// its context, as the others do.
	go c.reach(context.WithoutCancel(ctx), was, ch)
	select {
	case <-ch:
	case <-ctx.Done():
		return false
	}
	return c.Server() != was
}

// reach is reachAgain's reach, which ends closing ch.
func (c *Client) reach(ctx context.Context, was string, ch chan struct{}) {
	rctx, cancel := context.WithTimeout(ctx, reachFor)
	defer cancel()
	c.mu.Lock()
	conns := c.creds.Connections
	c.mu.Unlock()
	r := Resource{ClientID: c.creds.MachineID, Owned: c.creds.Owned, Connections: conns}
	addr, err := Reach(rctx, c.http, c.creds.Identity, r, c.creds.Plain)
	listed := false
	if err != nil && c.creds.Refresh != nil {
		if fresh, ferr := c.creds.Refresh(rctx); ferr == nil && len(fresh) > 0 {
			r.Connections, listed = fresh, true
			addr, err = Reach(rctx, c.http, c.creds.Identity, r, c.creds.Plain)
		}
	}
	c.mu.Lock()
	c.reached = time.Now()
	c.reaching = nil
	moved := err == nil && addr != was
	if moved {
		c.creds.Server = addr
	}
	if listed {
		c.creds.Connections = r.Connections
	}
	hear := c.moved
	server, connections := c.creds.Server, c.creds.Connections
	c.mu.Unlock()
	close(ch)
	if (moved || listed) && hear != nil {
		hear(server, connections)
	}
}

// unreachable reports whether err is the network's: the address doesn't
// answer, or doesn't resolve.
func unreachable(err error) bool {
	var ne net.Error
	var oe *net.OpError
	return errors.As(err, &ne) || errors.As(err, &oe)
}

// get reads path, with query, into out.
func (c *Client) get(ctx context.Context, path string, query url.Values, out any) (http.Header, error) {
	return c.do(ctx, http.MethodGet, path, query, out)
}

// put calls path, with query, as PUT.
func (c *Client) put(ctx context.Context, path string, query url.Values) error {
	_, err := c.do(ctx, http.MethodPut, path, query, nil)
	return err
}

// Info is what a server tells of itself.
type Info struct {
	// MachineID tells the server apart, as plex.tv lists it
	// (Resource.ClientID); Name is its owner's name of it.
	MachineID, Name, Version string
}

// Info asks the server what it is, with no token: ErrNotServer when it
// isn't Plex.
func (c *Client) Info(ctx context.Context) (Info, error) {
	var out struct {
		MediaContainer struct {
			MachineIdentifier string `json:"machineIdentifier"`
			Version           string `json:"version"`
		} `json:"MediaContainer"`
	}
	_, err := call(ctx, c.http, c.creds.Identity, "", http.MethodGet, c.address("/identity", nil), &out)
	var se *StatusError
	if errors.Is(err, ErrNotFound) || errors.Is(err, ErrRefused) || errors.As(err, &se) && se.Status != http.StatusServiceUnavailable {
		return Info{}, ErrNotServer
	}
	if err != nil {
		return Info{}, err
	}
	if out.MediaContainer.MachineIdentifier == "" {
		return Info{}, ErrNotServer
	}
	return Info{MachineID: out.MediaContainer.MachineIdentifier, Version: out.MediaContainer.Version}, nil
}

// Check asks the server what it is with the token: its name, and
// ErrRefused when it doesn't take the token, ErrNoMusic when it has no
// music library.
func (c *Client) Check(ctx context.Context) (Info, error) {
	var out struct {
		MediaContainer struct {
			FriendlyName      string `json:"friendlyName"`
			MachineIdentifier string `json:"machineIdentifier"`
			Version           string `json:"version"`
		} `json:"MediaContainer"`
	}
	if _, err := c.get(ctx, "/", nil, &out); err != nil {
		return Info{}, err
	}
	m := out.MediaContainer
	if m.MachineIdentifier == "" {
		return Info{}, ErrNotServer
	}
	if _, err := c.musicSections(ctx); err != nil {
		return Info{}, err
	}
	return Info{MachineID: m.MachineIdentifier, Name: m.FriendlyName, Version: m.Version}, nil
}
