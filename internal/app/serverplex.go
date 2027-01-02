package app

// A Plex server as the user's music server (#1925): signed in to by a code
// the user types at plex.tv/link, on any device signed in to Plex, which
// gives MixMusic the account's token; plex.tv then lists the servers the
// account reaches, of which the user types the address of one, or picks
// one, and the server's own token is kept, not the account's. No password
// goes through MixMusic, and no key of the project's.

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/fzn0x/mixmusic/internal/listenbrainz"
	"github.com/fzn0x/mixmusic/internal/plex"
	"github.com/fzn0x/mixmusic/internal/sources"
	"github.com/fzn0x/mixmusic/locales"
)

// plexLink is the page the user types the code at.
const plexLink = "https://plex.tv/link"

// plexIDFile is the file of the data folder that keeps this install's ID
// to Plex, which plex.tv lists it by among the account's devices: made
// once, as Plex asks, and kept past a sign-out. It's no secret.
const plexIDFile = "plex-client-id"

// plexAddressesFile is the file of the data folder that keeps the
// addresses of the Plex server signed in to, which plex.tv listed: no
// secret, and more than the credential store keeps.
const plexAddressesFile = "plex-addresses.json"

// plexState is a sign-in to Plex under way, which a.mu guards: the ID of
// this install (plexIDFile), and once the code was typed and the account
// reaches several servers, the account's name and its servers, to pick
// from.
type plexState struct {
	clientID string
	user     string
	servers  []plex.Resource
}

// PlexCode is the code of a sign-in to Plex, which the user types at
// Link; ID is what PlexWait waits for.
type PlexCode struct {
	ID   int64  `json:"id"`
	Code string `json:"code"`
	Link string `json:"link"`
}

// PlexServer is a server the Plex account reaches, to pick: ID tells it
// to PlexPick.
type PlexServer struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Owned bool   `json:"owned"`
}

// plexIdentity is who this install is to Plex: its ID, read from
// plexIDFile, or made and kept there.
func (a *App) plexIdentity() plex.Identity {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.server.plex.clientID == "" {
		path := filepath.Join(a.opts.DataDir, plexIDFile)
		data, err := os.ReadFile(path)
		switch {
		case err == nil && len(strings.TrimSpace(string(data))) >= 16:
			a.server.plex.clientID = strings.TrimSpace(string(data))
		case err == nil || errors.Is(err, fs.ErrNotExist):
			a.server.plex.clientID = plex.NewClientID()
			if err := os.WriteFile(path, []byte(a.server.plex.clientID+"\n"), 0o600); err != nil {
				log.Printf("mixmusic: keeping the ID of this install to Plex: %v", err)
			}
		default:
			// A file that can't be read now stays: an ID of this run alone.
			log.Printf("mixmusic: reading the ID of this install to Plex: %v", err)
			a.server.plex.clientID = plex.NewClientID()
		}
	}
	return plex.Identity{ClientID: a.server.plex.clientID, Version: a.opts.Version}
}

// plexPlain tells whether plain http may go to uri: on the local network
// alone, as for the other servers, as the token would travel unencrypted.
func (a *App) plexPlain(uri string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return listenbrainz.Local(ctx, uri, a.server.resolve)
}

// plexAccount is a client of plex.tv, signed in with token.
func (a *App) plexAccount(token string) *plex.Account {
	api, _ := a.serverClients()
	acct := plex.NewAccount(a.plexIdentity(), token, api)
	if a.opts.PlexTV != "" {
		acct.At(a.opts.PlexTV)
	}
	return acct
}

// plexClient is the client of the Plex server c signs in to.
// Once it reached the server anew at another address, the sign-in keeps
// that one, which the next start calls first.
func (a *App) plexClient(c serverCredentials, api *http.Client) *plex.Client {
	id := plex.Identity{ClientID: c.DeviceID, Version: a.opts.Version}
	if id.ClientID == "" {
		id = a.plexIdentity()
	}
	conns := c.Connections
	if conns == nil && c.MachineID != "" {
		conns = a.plexAddresses(c.MachineID)
	}
	creds := plex.Credentials{Server: c.Server, Token: c.Token, Identity: id, MachineID: c.MachineID, Owned: c.Owned,
		Connections: conns, Plain: a.plexPlain}
	if c.MachineID != "" && c.Owned {
		// plex.tv lists the server's addresses now, with its token: the
		// account's for a server the user owns. A shared server's token is
		// the server's alone, which plex.tv may not take.
		creds.Refresh = func(ctx context.Context) ([]plex.Connection, error) {
			servers, err := a.plexAccount(c.Token).Servers(ctx)
			if err != nil {
				return nil, err
			}
			for _, r := range servers {
				if r.ClientID == c.MachineID {
					return r.Connections, nil
				}
			}
			return nil, plex.ErrUnreachable
		}
	}
	client := plex.New(creds, api)
	if c.MachineID != "" {
		client.OnMove(func(server string, conns []plex.Connection) { go a.plexMoved(client, server, conns) })
	}
	return client
}

// plexNetworkChanged has a Plex server's client check its addresses of
// plain http anew before they get its token: on the network the computer
// joined, or woke on, another server may answer there.
func (a *App) plexNetworkChanged() {
	if c := a.serverConnection(); c != nil {
		if p, ok := c.src.(*plex.Client); ok {
			p.NetworkChanged()
		}
	}
}

// plexMoved keeps server as the address of the Plex server its client
// reached anew, and conns as its addresses: while that client is still
// the connection's, as no sign-out nor another sign-in came meanwhile.
func (a *App) plexMoved(client *plex.Client, server string, conns []plex.Connection) {
	a.server.saving.Lock()
	defer a.server.saving.Unlock()
	if conn := a.serverConnection(); conn == nil || conn.src != musicServer(client) {
		return
	}
	c, err := a.server.store.Load()
	if err != nil || c.Kind != ServerPlex {
		return
	}
	a.keepPlexAddresses(c.MachineID, conns)
	if c.Server == server {
		return
	}
	c.Server = server
	if err := a.server.store.Save(c); err != nil {
		log.Printf("mixmusic: keeping the Plex server's new address: %v", err)
	}
}

// plexAddresses returns the addresses kept of the Plex server of id.
func (a *App) plexAddresses(id string) []plex.Connection {
	data, err := os.ReadFile(filepath.Join(a.opts.DataDir, plexAddressesFile))
	if err != nil {
		return nil
	}
	var kept struct {
		MachineID   string            `json:"machineId"`
		Connections []plex.Connection `json:"connections"`
	}
	if json.Unmarshal(data, &kept) != nil || kept.MachineID != id {
		return nil
	}
	return kept.Connections
}

// keepPlexAddresses keeps conns as the addresses of the Plex server of id.
func (a *App) keepPlexAddresses(id string, conns []plex.Connection) {
	data, err := json.Marshal(struct {
		MachineID   string            `json:"machineId"`
		Connections []plex.Connection `json:"connections"`
	}{id, conns})
	if err == nil {
		err = os.WriteFile(filepath.Join(a.opts.DataDir, plexAddressesFile), data, 0o600)
	}
	if err != nil {
		log.Printf("mixmusic: keeping the Plex server's addresses: %v", err)
	}
}

// PlexStart asks plex.tv for a code of a sign-in, which the user types at
// plex.tv/link.
func (s *Accounts) PlexStart(ctx context.Context) (PlexCode, error) {
	pin, err := s.a.plexAccount("").NewPin(ctx)
	if err != nil {
		return PlexCode{}, s.a.plexErr("", err)
	}
	return PlexCode{ID: pin.ID, Code: pin.Code, Link: plexLink}, nil
}

// PlexWait waits until the user typed the code of id, and signs in then
// to the server at address, or without one to the account's only server.
// An account of several servers returns them to pick from (PlexPick),
// and signs in to none.
func (s *Accounts) PlexWait(ctx context.Context, id int64, address string) (AccountsStatus, []PlexServer, error) {
	a := s.a
	acct := a.plexAccount("")
	if _, err := acct.WaitPin(ctx, id); err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			// Waited as long as the window does: the code ran out by then.
			err = plex.ErrPinGone
		}
		return AccountsStatus{}, nil, a.plexErr("", err)
	}
	user, _ := acct.User(ctx) // the name shows as who signed in; none is no harm
	servers, err := acct.Servers(ctx)
	if err != nil {
		return AccountsStatus{}, nil, a.plexErr("", err)
	}
	if address != "" {
		return s.plexAt(ctx, user, servers, address)
	}
	switch len(servers) {
	case 0:
		return AccountsStatus{}, nil, worded("your Plex account reaches no Plex server", locales.ServerErrorPlexNoServer(), nil)
	case 1:
		status, err := s.plexSignIn(ctx, user, servers[0], "")
		return status, nil, err
	}
	a.mu.Lock()
	a.server.plex.user, a.server.plex.servers = user, servers
	a.mu.Unlock()
	picks := make([]PlexServer, len(servers))
	for i, r := range servers {
		picks[i] = PlexServer{ID: r.ClientID, Name: r.Name, Owned: r.Owned}
	}
	return AccountsStatus{}, picks, nil
}

// plexAt signs in to the server at address, among servers: of plain http
// only on the local network, as the other servers.
func (s *Accounts) plexAt(ctx context.Context, user string, servers []plex.Resource, address string) (AccountsStatus, []PlexServer, error) {
	a := s.a
	server, plain, err := sources.ParseAddress(address)
	if err != nil {
		return AccountsStatus{}, nil, worded(err.Error(), locales.ServerErrorAddress(), err)
	}
	if plain && !listenbrainz.Local(ctx, server, a.server.resolve) {
		return AccountsStatus{}, nil, worded("plain http is for a server on your local network alone", locales.ServerErrorPlain(), nil)
	}
	c := serverCredentials{Kind: ServerPlex, Server: server}
	api, _ := a.serverClients()
	info, err := a.plexClient(c, api).Info(ctx)
	host := c.host()
	switch {
	case errors.Is(err, plex.ErrNotServer):
		return AccountsStatus{}, nil, wordedLater(host+" isn't a Subsonic, Jellyfin or Plex server",
			func() string { return locales.ServerErrorNotServer(host) }, err)
	case err != nil:
		return AccountsStatus{}, nil, a.serverWords(c, err)
	}
	i := slices.IndexFunc(servers, func(r plex.Resource) bool { return r.ClientID == info.MachineID })
	if i < 0 {
		return AccountsStatus{}, nil, wordedLater(host+" isn't a server your Plex account reaches",
			func() string { return locales.ServerErrorPlexNotYours(host) }, nil)
	}
	status, err := s.plexSignIn(ctx, user, servers[i], server)
	return status, nil, err
}

// PlexPick signs in to the server of id, of those PlexWait returned.
func (s *Accounts) PlexPick(ctx context.Context, id string) (AccountsStatus, error) {
	a := s.a
	a.mu.Lock()
	user, servers := a.server.plex.user, a.server.plex.servers
	a.mu.Unlock()
	i := slices.IndexFunc(servers, func(r plex.Resource) bool { return r.ClientID == id })
	if i < 0 {
		return AccountsStatus{}, worded("your Plex account reaches no Plex server", locales.ServerErrorPlexNoServer(), nil)
	}
	status, err := s.plexSignIn(ctx, user, servers[i], "")
	if err == nil {
		a.mu.Lock()
		a.server.plex.user, a.server.plex.servers = "", nil
		a.mu.Unlock()
	}
	return status, err
}

// plexSignIn signs in as user to the server r, at address, or without one
// at the address of r that answers first as Plex would choose it, and
// keeps the server's token.
func (s *Accounts) plexSignIn(ctx context.Context, user string, r plex.Resource, address string) (AccountsStatus, error) {
	a := s.a
	api, _ := a.serverClients()
	id := a.plexIdentity()
	if address == "" {
		var err error
		if address, err = plex.Reach(ctx, api, id, r, a.plexPlain); err != nil {
			return AccountsStatus{}, a.plexErr(r.Name, err)
		}
	}
	c := serverCredentials{Kind: ServerPlex, Server: address, User: user, Token: r.AccessToken, DeviceID: id.ClientID, Name: r.Name,
		MachineID: r.ClientID, Owned: r.Owned, Connections: r.Connections}
	info, err := a.plexClient(c, api).Check(ctx)
	if err != nil {
		return AccountsStatus{}, a.serverWords(c, err)
	}
	if c.Name == "" {
		c.Name = info.Name
	}
	if c.User == "" {
		c.User = c.Name
	}
	a.server.saving.Lock()
	if err := a.server.store.Save(c); err != nil {
		a.server.saving.Unlock()
		return AccountsStatus{}, err
	}
	a.keepPlexAddresses(c.MachineID, c.Connections)
	a.startServer(c)
	a.server.saving.Unlock()
	notify()
	return a.accountsStatus(ctx), nil
}

// plexErr is err, of a call of Plex, in the words the windows say, with
// name the server's, as plexWords has them, else err.
func (a *App) plexErr(name string, err error) error {
	if w := a.plexWords(name, err); w != nil {
		return w
	}
	return err
}

// plexWords is err, of a call of Plex, in the words the windows say, with
// name the server's; nil for one that isn't Plex's own.
func (a *App) plexWords(name string, err error) error {
	var re *plex.RefusedError
	var se *sources.StatusError
	switch {
	case err == nil:
		return nil
	case errors.Is(err, plex.ErrPinGone):
		return worded("the code ran out before it was typed: sign in with Plex again", locales.ServerErrorPlexExpired(), err)
	case errors.Is(err, plex.ErrNoMusic):
		return wordedLater(name+" has no music library", func() string { return locales.ServerErrorPlexNoMusic(name) }, err)
	case errors.Is(err, plex.ErrUnreachable):
		return wordedLater("no address of "+name+" answers", func() string { return locales.ServerErrorPlexUnreachable(name) }, err)
	case (errors.Is(err, plex.ErrRefused) || errors.As(err, &se) && (se.Status == http.StatusUnauthorized || se.Status == http.StatusForbidden)) && name != "":
		return wordedLater(name+" no longer takes your Plex sign-in", func() string { return locales.ServerErrorPlexSignedOut(name) }, err)
	case errors.As(err, &re),
		errors.As(err, &se) && (se.Status == http.StatusInternalServerError || se.Status == http.StatusServiceUnavailable || se.Status == 509):
		// Plex refuses a stream so when its owner's bandwidth is used up.
		return wordedLater(name+" refused to stream this song", func() string { return locales.ServerErrorPlexStream(name) }, err)
	}
	return nil
}
