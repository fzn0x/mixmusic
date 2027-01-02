package app

// The user's own music server (#641): Navidrome or another Subsonic
// server, Jellyfin, or Plex (#1925, serverplex.go), a source of its own
// beside the services, reached through its API at the address the user
// gives, or Plex lists, with a sign-in of its own, which the system's
// credential store keeps.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fzn0x/mixmusic/internal/jellyfin"
	"github.com/fzn0x/mixmusic/internal/listenbrainz"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/plex"
	"github.com/fzn0x/mixmusic/internal/scrobble"
	"github.com/fzn0x/mixmusic/internal/sources"
	"github.com/fzn0x/mixmusic/internal/subsonic"
	"github.com/fzn0x/mixmusic/locales"
)

// serverSecret is the key, in the system's credential store, of the
// sign-in to the user's music server: its address, its kind, and the
// user's name with their password, API key or token.
const serverSecret = "music-server"

// serverQueueFile is the file of the data folder where the plays not told
// to the server yet wait, which signing out deletes.
const serverQueueFile = "server-queue.json"

// serverTimeout bounds a call of the server's API, as a page waits for
// it; a stream has no such bound, and gives up once it stalls.
const serverTimeout = 30 * time.Second

// ServerKind is the kind of a music server, as its API tells it.
type ServerKind string

const (
	// ServerSubsonic is Navidrome, or another server of the Subsonic API.
	ServerSubsonic ServerKind = "subsonic"
	// ServerJellyfin is Jellyfin.
	ServerJellyfin ServerKind = "jellyfin"
	// ServerPlex is a Plex Media Server.
	ServerPlex ServerKind = "plex"
)

// serverCredentials sign in to the user's music server.
type serverCredentials struct {
	Kind   ServerKind `json:"kind"`
	Server string     `json:"server"`
	User   string     `json:"user,omitempty"`
	// Password or APIKey sign in to a Subsonic server; Token and UserID
	// are Jellyfin's, which its sign-in gives, and DeviceID the ID this
	// copy of MixMusic signed in with there. Plex's Token is the server's,
	// which plex.tv lists, and its DeviceID the install's client ID.
	Password string `json:"password,omitempty"`
	APIKey   string `json:"apiKey,omitempty"`
	Token    string `json:"token,omitempty"`
	UserID   string `json:"userId,omitempty"`
	DeviceID string `json:"deviceId,omitempty"`
	// Name names the server, as it tells it: "Navidrome".
	Name string `json:"name,omitempty"`
	// MachineID and Owned are a Plex server's as plex.tv listed it: its
	// ID, and whether the user owns it. Its addresses, which its client
	// reaches again when the one kept stops answering, are kept beside,
	// in plexAddressesFile: the credential store keeps little.
	MachineID   string            `json:"machineId,omitempty"`
	Owned       bool              `json:"owned,omitempty"`
	Connections []plex.Connection `json:"-"`
}

// host is the host of the server, as the windows name it.
func (c serverCredentials) host() string {
	if u, err := url.Parse(c.Server); err == nil && u.Host != "" {
		return u.Host
	}
	return c.Server
}

// identity tells the server and the user apart from others, for the names
// the offline cache keeps their tracks by: a Plex server by its ID, not by
// the address it's reached at, which changes.
func (c serverCredentials) identity() string {
	if c.Kind == ServerPlex && c.MachineID != "" {
		return "plex\x00" + c.MachineID + "\x00" + c.User
	}
	return c.Server + "\x00" + c.User + "\x00" + c.UserID
}

// serverStore keeps the sign-in as the other services' are kept: in the
// system's credential store, or where there is none, as secretStore does.
type serverStore = jsonSecret[serverCredentials]

// musicServer is the client of a music server, of either kind.
type musicServer interface {
	sources.Source
	sources.Shelves
	sources.Shuffler
	sources.Plays
	sources.Authorizer
	sources.Transcoder
}

// serverState is what the App keeps of the user's music server: where the
// sign-in is kept, and the connection, nil until the user signs in, which
// a.mu guards.
type serverState struct {
	store serverStore
	conn  *serverConn
	// resolve stands in for the system's resolver in tests, which tells
	// whether an address of plain http is on the local network.
	resolve listenbrainz.Resolver
	// api and streams call the server: its API with a bound, and its
	// audio without one. Tests replace them.
	api, streams *http.Client
	// version counts the sign-ins and sign-outs, which change the names
	// the offline cache keeps the server's tracks by (SourcesVersion).
	version atomic.Uint64
	// plex is a sign-in to Plex under way (serverplex.go).
	plex plexState
	// saving holds a change of the sign-in kept whole: a sign-in, a
	// sign-out, a Plex server's new address.
	saving sync.Mutex
}

// serverConn is the connection to the user's music server: its client,
// the scrobbler of the plays it hears of, when it last didn't answer, and
// the streams found last, which Track info tells of.
type serverConn struct {
	scrobbling
	creds serverCredentials
	src   musicServer
	// down is when a call last failed for want of an answer, in Unix
	// nanoseconds: 0 while the server answers.
	down atomic.Int64

	mu sync.Mutex
	// streams are the streams found last, and found their keys, the oldest
	// first.
	streams map[string]sources.Stream
	found   []string
	opened  map[string]openedAs
}

// openedAs is what the engine, or a cast device, opened last of a track: the
// stream at quality, or another, stream, a device got in its place, or copy,
// the file of the offline cache.
type openedAs struct {
	quality sources.Quality
	copy    string
	stream  *sources.Stream
}

// opens keeps o as what was opened of the track native, for Track info.
func (c *serverConn) opens(native string, o openedAs) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.opened == nil || len(c.opened) >= maxStreamsKept {
		c.opened = map[string]openedAs{}
	}
	c.opened[native] = o
}

// openedAs returns what was opened last of the track native.
func (c *serverConn) openedAs(native string) (openedAs, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	o, ok := c.opened[native]
	return o, ok
}

// maxStreamsKept bounds the streams a connection keeps, for Track info and
// for the tracks a cast device queues, 99 at most.
const maxStreamsKept = 256

// keepStream keeps s, the stream found of the track of id, in place of the
// one found first of all once they are too many.
func (c *serverConn) keepStream(id string, s sources.Stream) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.streams[id]; !ok {
		if len(c.found) >= maxStreamsKept {
			delete(c.streams, c.found[0])
			c.found = c.found[1:]
		}
		c.found = append(c.found, id)
	}
	c.streams[id] = s
}

// stream returns the stream found last of the track of id.
func (c *serverConn) stream(id string) (sources.Stream, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, ok := c.streams[id]
	return s, ok
}

// ServerAccount is the state of the sign-in to the user's music server.
type ServerAccount struct {
	SignedIn bool       `json:"signedIn"`
	Kind     ServerKind `json:"kind,omitempty"`
	// Name names the server as it tells it, as "Navidrome" or "Jellyfin";
	// Address is its address, Host its host, and User the user signed in.
	Name    string `json:"name,omitempty"`
	Address string `json:"address,omitempty"`
	Host    string `json:"host,omitempty"`
	User    string `json:"user,omitempty"`
	// Plain is set when the server is reached over plain http, where the
	// password travels unencrypted.
	Plain bool `json:"plain,omitempty"`
	// Waiting is how many plays wait to be told to the server.
	Waiting int `json:"waiting,omitempty"`
}

// ServerCheck is what testing a server's address and sign-in found.
type ServerCheck struct {
	Kind    ServerKind `json:"kind"`
	Name    string     `json:"name"`
	Version string     `json:"version"`
	User    string     `json:"user"`
}

// serverClients returns the clients the server is called with: of its API,
// and of its audio. Their connections are their own, through the system's
// proxy.
func (a *App) serverClients() (api, streams *http.Client) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.server.api == nil {
		t := http.DefaultTransport.(*http.Transport).Clone()
		a.server.api = &http.Client{Timeout: serverTimeout, Transport: t, CheckRedirect: keepTokens}
		a.server.streams = &http.Client{Transport: t, CheckRedirect: keepTokens}
	}
	return a.server.api, a.server.streams
}

// keepTokens follows a redirect as Go does, but without Plex's token to
// another host, as a proxy's sign-in page: Go drops Authorization alone.
func keepTokens(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("stopped after 10 redirects")
	}
	if req.URL.Host != via[0].URL.Host {
		req.Header.Del("X-Plex-Token")
	}
	return nil
}

// serverClient is the client of the server c signs in to.
func (a *App) serverClient(c serverCredentials) musicServer {
	api, _ := a.serverClients()
	switch c.Kind {
	case ServerJellyfin:
		return a.jellyfinClient(c, api)
	case ServerPlex:
		return a.plexClient(c, api)
	}
	return subsonic.New(subsonic.Credentials{Server: c.Server, User: c.User, Password: c.Password, APIKey: c.APIKey}, api)
}

// jellyfinClient is the client of the Jellyfin server c signs in to.
func (a *App) jellyfinClient(c serverCredentials, api *http.Client) *jellyfin.Client {
	return jellyfin.New(jellyfin.Credentials{Server: c.Server, Token: c.Token, UserID: c.UserID, DeviceID: c.DeviceID, Version: a.opts.Version}, api)
}

// openServer connects to the user's music server with the sign-in kept,
// if any.
func (a *App) openServer() {
	c, err := a.server.store.Load()
	if err != nil || c.Server == "" {
		return
	}
	a.startServer(c)
}

// startServer connects to the server of c, with the queue of the plays
// not told to it yet.
func (a *App) startServer(c serverCredentials) {
	src := a.serverClient(c)
	s := scrobble.New(serverPlays{src}, "server", scrobble.Options{Batch: 50})
	queue := filepath.Join(a.opts.DataDir, serverQueueFile)
	if plays := loadQueue(queue); plays != nil {
		s.SetQueue(plays)
	}
	s.OnQueue = queueSaver(queue)
	conn := &serverConn{scrobbling: scrobbling{scrobbler: s, name: c.User, service: c.Name}, creds: c, src: src,
		streams: map[string]sources.Stream{}}
	a.mu.Lock()
	old := a.server.conn
	a.server.conn = conn
	a.server.version.Add(1)
	a.mu.Unlock()
	if old != nil {
		old.sends.stop()
	}
}

// serverConnection is the connection to the user's music server, nil while
// they aren't signed in.
func (a *App) serverConnection() *serverConn {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.server.conn
}

func (a *App) serverAccount() ServerAccount {
	c := a.serverConnection()
	if c == nil {
		return ServerAccount{}
	}
	return ServerAccount{SignedIn: true, Kind: c.creds.Kind, Name: c.creds.Name, Address: c.creds.Server, Host: c.creds.host(),
		User: c.creds.User, Plain: strings.HasPrefix(c.creds.Server, "http:"), Waiting: c.scrobbler.Waiting()}
}

// serverCheck finds the server at the address the user wrote, and signs in
// to it as user, with secret: a password, or, without a user's name, an
// API key of a Subsonic server's. It returns the credentials to keep, and
// what the server told of itself. Plain http goes only to a server on the
// local network.
func (a *App) serverCheck(ctx context.Context, address, user, secret string) (serverCredentials, ServerCheck, error) {
	server, plain, err := sources.ParseAddress(address)
	if err != nil {
		return serverCredentials{}, ServerCheck{}, worded(err.Error(), locales.ServerErrorAddress(), err)
	}
	if plain && !listenbrainz.Local(ctx, server, a.server.resolve) {
		return serverCredentials{}, ServerCheck{}, worded("plain http is for a server on your local network alone", locales.ServerErrorPlain(), nil)
	}
	user = strings.TrimSpace(user)
	c := serverCredentials{Kind: ServerSubsonic, Server: server, User: user, Password: secret}
	if user == "" {
		c.Password, c.APIKey = "", strings.TrimSpace(secret)
	}
	api, _ := a.serverClients()
	client := subsonic.New(subsonic.Credentials{Server: server, User: c.User, Password: c.Password, APIKey: c.APIKey}, api)
	info, err := client.Check(ctx)
	c.Name = client.Name()
	switch {
	case err == nil:
		c.Name = info.Name
		if c.User == "" {
			c.User = info.User
		}
		return c, ServerCheck{Kind: ServerSubsonic, Name: info.Name, Version: info.Version, User: c.User}, nil
	case errors.Is(err, subsonic.ErrNotServer):
		return a.jellyfinCheck(ctx, server, user, secret)
	}
	return serverCredentials{}, ServerCheck{}, a.serverWords(c, err)
}

// jellyfinCheck finds a Jellyfin server at server, of no Subsonic API, and
// signs in to it as user with password, which Jellyfin trades for a token:
// the credentials keep the token, not the password.
func (a *App) jellyfinCheck(ctx context.Context, server, user, password string) (serverCredentials, ServerCheck, error) {
	api, _ := a.serverClients()
	c := serverCredentials{Kind: ServerJellyfin, Server: server, User: user, Name: "Jellyfin", DeviceID: newDeviceID()}
	client := a.jellyfinClient(c, api)
	info, err := client.PublicInfo(ctx)
	if errors.Is(err, jellyfin.ErrNotServer) {
		host := c.host()
		// A Plex server signs in by a code, not a password.
		if _, perr := a.plexClient(serverCredentials{Server: server}, api).Info(ctx); perr == nil {
			return serverCredentials{}, ServerCheck{}, wordedLater(host+" is a Plex server, which signs in with Plex by a code, not a password",
				func() string { return locales.ServerErrorPlexAddress(host) }, err)
		}
		return serverCredentials{}, ServerCheck{}, wordedLater(host+" isn't a Subsonic, Jellyfin or Plex server",
			func() string { return locales.ServerErrorNotServer(host) }, err)
	}
	if err != nil {
		return serverCredentials{}, ServerCheck{}, a.serverWords(c, err)
	}
	if user == "" {
		return serverCredentials{}, ServerCheck{}, worded("type your user name: Jellyfin signs in with it", locales.ServerErrorUser(), nil)
	}
	session, err := client.SignIn(ctx, user, password)
	if err != nil {
		return serverCredentials{}, ServerCheck{}, a.serverWords(c, err)
	}
	c.Token, c.UserID = session.Token, session.UserID
	if session.User != "" {
		c.User = session.User
	}
	return c, ServerCheck{Kind: ServerJellyfin, Name: c.Name, Version: info.Version, User: c.User}, nil
}

// newDeviceID is the ID of a new sign-in to Jellyfin, which its dashboard
// lists the device by.
func newDeviceID() string {
	var b [16]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// serverWords is err, of a call of the server of c, in the words the
// windows say: the server out of reach, a sign-in it refuses, or its own
// words.
func (a *App) serverWords(c serverCredentials, err error) error {
	if err == nil {
		return nil
	}
	name, host := c.Name, c.host()
	if name == "" {
		name = host
	}
	var se *subsonic.Error
	if c.Kind == ServerPlex {
		if werr := a.plexWords(name, err); werr != nil {
			return werr
		}
	}
	switch {
	case unreachable(err):
		return wordedLater(host+" doesn't answer", func() string { return locales.ServerErrorNoAnswer(host) }, err)
	case errors.Is(err, subsonic.ErrNoAPIKeys):
		return worded("this server takes no API keys", locales.ServerErrorNoKeys(), err)
	case subsonic.Refused(err) || errors.Is(err, jellyfin.ErrRefused):
		return wordedLater(name+" refused the user name or the password", func() string { return locales.ServerErrorPassword(name) }, err)
	case errors.As(err, &se) && se.Message != "":
		return wordedLater(fmt.Sprintf("%s refused it: %s", name, se.Message), func() string { return locales.ServerErrorRefused(name, se.Message) }, err)
	}
	return err
}

// unreachable reports whether err is the network's, rather than the
// server's answer: the server is down, or out of reach.
func unreachable(err error) bool {
	var ne net.Error
	var oe *net.OpError
	return errors.As(err, &ne) || errors.As(err, &oe) || errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, os.ErrDeadlineExceeded)
}

// ServerTest finds the server at address, and checks that it takes the
// sign-in of user and secret, without signing in.
func (s *Accounts) ServerTest(ctx context.Context, address, user, secret string) (ServerCheck, error) {
	c, check, err := s.a.serverCheck(ctx, address, user, secret)
	if err == nil && c.Kind == ServerJellyfin {
		// The test's session ends: the sign-in makes its own.
		api, _ := s.a.serverClients()
		s.a.jellyfinClient(c, api).SignOut(ctx)
	}
	return check, err
}

// ServerLogin signs in to the user's music server at address, as user with
// secret: a password, or, without a user's name, an API key.
func (s *Accounts) ServerLogin(ctx context.Context, address, user, secret string) (AccountsStatus, error) {
	c, _, err := s.a.serverCheck(ctx, address, user, secret)
	if err != nil {
		return AccountsStatus{}, err
	}
	if err := s.a.server.store.Save(c); err != nil {
		return AccountsStatus{}, err
	}
	s.a.startServer(c)
	notify()
	return s.a.accountsStatus(ctx), nil
}

// ServerLogout signs out of the user's music server: the sign-in leaves
// the credential store, and the plays waiting for it go.
func (s *Accounts) ServerLogout(ctx context.Context) (AccountsStatus, error) {
	s.a.server.saving.Lock()
	defer s.a.server.saving.Unlock()
	s.a.mu.Lock()
	c := s.a.server.conn
	s.a.server.conn = nil
	s.a.server.version.Add(1)
	s.a.mu.Unlock()
	if c != nil {
		c.sends.stop() // before its files go
		if j, ok := c.src.(*jellyfin.Client); ok {
			// Jellyfin forgets the token, as its own apps sign out.
			j.SignOut(ctx)
		}
	}
	err := s.a.server.store.Clear()
	for _, f := range []string{serverQueueFile, plexAddressesFile} {
		if rmErr := os.Remove(filepath.Join(s.a.opts.DataDir, f)); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
			err = errors.Join(err, rmErr)
		}
	}
	notify()
	return s.a.accountsStatus(ctx), err
}

// serverPlays tells the server what the user plays of its tracks, as a
// scrobbling service is told: what starts, as now playing, and the plays
// that count, with their times. The plays of other sources, which the
// server doesn't hold, go nowhere.
type serverPlays struct{ src sources.Plays }

func (p serverPlays) NowPlaying(ctx context.Context, _ string, t scrobble.Track) error {
	id, ok := serverNative(t.ID)
	if !ok {
		return nil
	}
	return p.src.NowPlaying(ctx, id)
}

func (p serverPlays) Scrobble(ctx context.Context, _ string, plays []scrobble.Play) error {
	var mine []sources.Play
	for _, play := range plays {
		if id, ok := serverNative(play.ID); ok {
			mine = append(mine, sources.Play{ID: id, Start: play.Start})
		}
	}
	err := p.src.Played(ctx, mine)
	if err != nil && !unreachable(err) && !subsonic.Refused(err) && !errors.Is(err, jellyfin.ErrRefused) && !errors.Is(err, plex.ErrRefused) {
		// The server's answer, as a song it no longer holds: they go.
		return refusedPlays{err}
	}
	return err
}

// refusedPlays is the server refusing plays it was told of, which aren't
// told again (scrobble.IsRejected).
type refusedPlays struct{ err error }

func (e refusedPlays) Error() string  { return e.err.Error() }
func (e refusedPlays) Unwrap() error  { return e.err }
func (e refusedPlays) Rejected() bool { return true }

// serverNative returns the server's own ID of the track of id, and false
// for a track of another source.
func serverNative(id string) (string, bool) {
	source, native, err := media.ParseID(id)
	return native, err == nil && source == media.SourceServer
}

// authorizeArtwork adds the sign-in to the request of a cover of the
// user's music server, whose address carries none.
func (a *App) authorizeArtwork(req *http.Request) {
	if c := a.serverConnection(); c != nil {
		c.src.Authorize(req)
	}
}
