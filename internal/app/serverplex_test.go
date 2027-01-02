package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/plex"
	"github.com/fzn0x/mixmusic/internal/plex/plextest"
	"github.com/fzn0x/mixmusic/internal/scrobble"
	"github.com/fzn0x/mixmusic/internal/subsonic/subsonictest"
)

// plexApp is a serverApp whose plex.tv is srv's.
func plexApp(t *testing.T, srv *plextest.Server) (*App, *fakeKeeper) {
	t.Helper()
	a, keep := serverApp(t)
	a.opts.PlexTV = srv.URL
	return a, keep
}

// TestServerPlex signs in with Plex by the code typed at plex.tv/link, to
// the account's only server, whose token the credential store keeps, not
// the account's; its library, a like and a song that plays, with the
// token in a header; a stream it refuses, in plain words (#1925).
func TestServerPlex(t *testing.T) {
	srv := plextest.New()
	defer srv.Close()
	a, keep := plexApp(t, srv)
	acc := &Accounts{a}
	ctx := context.Background()
	code, err := acc.PlexStart(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if code.Code != plextest.Code || code.Link != "https://plex.tv/link" {
		t.Fatalf("code %+v", code)
	}
	srv.Link()
	status, picks, err := acc.PlexWait(ctx, code.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := status.Server; picks != nil || !got.SignedIn || got.Kind != ServerPlex || got.Name != "Living room" || got.User != plextest.User ||
		got.Address != srv.URL {
		t.Fatalf("status %+v, picks %+v", got, picks)
	}
	kept := string(keep.kept[serverSecret])
	if !strings.Contains(kept, plextest.ServerToken) || strings.Contains(kept, plextest.AccountToken) {
		t.Errorf("the credential store keeps %s", kept)
	}
	if al, err := (&Catalog{a}).Album(ctx, "srv:201"); err != nil || len(al.Tracks) != 2 {
		t.Errorf("Album = %+v, %v", al, err)
	}
	song := media.Track{ID: "srv:101", Source: media.SourceServer, Title: "BrownSmoke", Artists: []media.Ref{{Name: "Synthetic"}}}
	if err := (&Collection{a}).SetLiked(ctx, song, true); err != nil || srv.Rating("101") != "10" {
		t.Errorf("SetLiked: %v, rated %q", err, srv.Rating("101"))
	}
	src, err := (&Player{a}).Prepare(ctx, song)
	if err != nil {
		t.Fatal(err)
	}
	r, err := a.openNative(ctx, src.URL, func() bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(r)
	r.Close()
	if !bytes.Equal(data, srv.Songs[0].Data) {
		t.Errorf("played %d bytes", len(data))
	}
	for _, c := range srv.Calls() {
		if strings.HasPrefix(c.Path, "/library/parts/") && (c.Header.Get("X-Plex-Token") != plextest.ServerToken || c.Query["X-Plex-Token"] != nil) {
			t.Errorf("the file was asked for with %v, %v", c.Header, c.Query)
		}
	}
	srv.RefuseStreams()
	grey := media.Track{ID: "srv:102", Source: media.SourceServer, Title: "GreySmoke"}
	src, err = (&Player{a}).Prepare(ctx, grey)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.openNative(ctx, src.URL, func() bool { return false }); err == nil ||
		ErrorWords(err) != "Living room refused to stream this song: it may have no bandwidth left for it" {
		t.Errorf("a refused stream: %q", ErrorWords(err))
	}
	if _, err := acc.ServerLogout(ctx); err != nil {
		t.Fatal(err)
	}
	if _, ok := keep.kept[serverSecret]; ok {
		t.Error("the sign-in stays once signed out")
	}
}

// TestServerPlexPick lists the servers of an account of several to pick
// from, and signs in to the one picked.
func TestServerPlexPick(t *testing.T) {
	srv := plextest.New()
	defer srv.Close()
	srv.AddServer("Cabin")
	a, _ := plexApp(t, srv)
	acc := &Accounts{a}
	ctx := context.Background()
	srv.Link()
	status, picks, err := acc.PlexWait(ctx, plextest.PinID, "")
	if err != nil {
		t.Fatal(err)
	}
	if status.Server.SignedIn || len(picks) != 2 || picks[0].Name != "Living room" || !picks[0].Owned || picks[1].Name != "Cabin" {
		t.Fatalf("status %+v, picks %+v", status.Server, picks)
	}
	if _, err := acc.PlexPick(ctx, picks[1].ID); err == nil || ErrorWords(err) != "no address of Cabin answers: check that the server runs" {
		t.Errorf("a server of no address that answers: %q", ErrorWords(err))
	}
	status, err = acc.PlexPick(ctx, picks[0].ID)
	if err != nil || !status.Server.SignedIn || status.Server.Name != "Living room" {
		t.Errorf("picked: %+v, %v", status.Server, err)
	}
}

// TestServerPlexAddress signs in with Plex to the server at the address
// typed, one the account reaches; another server's address isn't one, and
// a Plex server's address in the form of a password says to sign in with
// Plex.
func TestServerPlexAddress(t *testing.T) {
	srv := plextest.New()
	defer srv.Close()
	other := subsonictest.New("alice", "sesame")
	defer other.Close()
	a, _ := plexApp(t, srv)
	acc := &Accounts{a}
	ctx := context.Background()
	host := strings.TrimPrefix(srv.URL, "http://")
	if _, err := acc.ServerTest(ctx, srv.URL, "alice", "sesame"); err == nil || ErrorWords(err) != host+" is a Plex server, which signs in with Plex by a code, not a password" {
		t.Errorf("a Plex server's address with a password: %q", ErrorWords(err))
	}
	srv.Link()
	if _, _, err := acc.PlexWait(ctx, plextest.PinID, other.URL); err == nil ||
		!strings.HasSuffix(ErrorWords(err), " isn't a Subsonic, Jellyfin or Plex server") {
		t.Errorf("another server's address: %q", ErrorWords(err))
	}
	status, picks, err := acc.PlexWait(ctx, plextest.PinID, srv.URL)
	if err != nil || picks != nil || !status.Server.SignedIn || status.Server.Address != srv.URL {
		t.Errorf("signed in at the address: %+v, %+v, %v", status.Server, picks, err)
	}
}

// TestServerPlexCodeRunsOut says that the code ran out, as plex.tv tells.
func TestServerPlexCodeRunsOut(t *testing.T) {
	srv := plextest.New()
	defer srv.Close()
	a, _ := plexApp(t, srv)
	srv.Expire()
	if _, _, err := (&Accounts{a}).PlexWait(context.Background(), plextest.PinID, ""); err == nil ||
		ErrorWords(err) != "the code ran out before it was typed: sign in with Plex again" {
		t.Errorf("a code that ran out: %q", ErrorWords(err))
	}
}

// TestServerPlexKeeps keeps with the sign-in the server's ID and its
// addresses, a new address its client reached it at, and the offline
// cache's names of its tracks by its ID, not its address; this install's
// ID to Plex is the same after a restart; plays the server refuses for its
// token wait for another sign-in rather than go (#1925).
func TestServerPlexKeeps(t *testing.T) {
	srv := plextest.New()
	defer srv.Close()
	a, keep := plexApp(t, srv)
	acc := &Accounts{a}
	ctx := context.Background()
	srv.Link()
	if _, _, err := acc.PlexWait(ctx, plextest.PinID, ""); err != nil {
		t.Fatal(err)
	}
	c, err := a.server.store.Load()
	if err != nil || c.MachineID != plextest.MachineID || !c.Owned || len(a.plexAddresses(c.MachineID)) != 2 {
		t.Fatalf("kept %+v, addresses %+v, %v", c, a.plexAddresses(c.MachineID), err)
	}
	if kept := string(keep.kept[serverSecret]); strings.Contains(kept, "connections") {
		t.Errorf("the credential store keeps the addresses: %s", kept)
	}
	// The address kept stops answering: the next call reaches the server
	// at another of its addresses, which the sign-in keeps then.
	moved := c
	moved.Server = "http://127.0.0.1:1"
	if err := a.server.store.Save(moved); err != nil {
		t.Fatal(err)
	}
	a.startServer(moved)
	if al, err := (&Catalog{a}).Album(ctx, "srv:201"); err != nil || len(al.Tracks) != 2 {
		t.Fatalf("Album at a dead address = %+v, %v", al, err)
	}
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if now, _ := a.server.store.Load(); now.Server == srv.URL {
			break
		}
		if time.Now().After(deadline) {
			now, _ := a.server.store.Load()
			t.Fatalf("the new address isn't kept: %q", now.Server)
		}
	}
	if c.identity() != moved.identity() {
		t.Error("the offline cache names the server's tracks by its address")
	}
	again := &App{opts: Options{DataDir: a.opts.DataDir}}
	if a.plexIdentity().ClientID != again.plexIdentity().ClientID || !strings.Contains(string(keep.kept[serverSecret]), a.plexIdentity().ClientID) {
		t.Error("this install's ID to Plex isn't kept")
	}
	srv.Revoke()
	err = serverPlays{src: a.serverConnection().src}.Scrobble(ctx, "", []scrobble.Play{{ID: "srv:101", Start: time.Now()}})
	var refused refusedPlays
	if err == nil || errors.As(err, &refused) {
		t.Errorf("plays refused for the token: %v, which drops them", err)
	}
}

// TestServerPlexWaitsTooLong says the code ran out once the wait outlasts
// it, not the wait's own words.
func TestServerPlexWaitsTooLong(t *testing.T) {
	srv := plextest.New()
	defer srv.Close()
	a, _ := plexApp(t, srv)
	ctx, cancel := context.WithTimeout(context.Background(), 1200*time.Millisecond)
	defer cancel()
	if _, _, err := (&Accounts{a}).PlexWait(ctx, plextest.PinID, ""); err == nil ||
		ErrorWords(err) != "the code ran out before it was typed: sign in with Plex again" {
		t.Errorf("a wait outlasting the code: %q", ErrorWords(err))
	}
}

// TestKeepTokens takes Plex's token off a redirect to another host, as a
// proxy's sign-in page, and keeps it to the same host.
func TestKeepTokens(t *testing.T) {
	var got []string
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got = append(got, r.Header.Get("X-Plex-Token")) }))
	defer other.Close()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/away":
			http.Redirect(w, r, other.URL+"/signin", http.StatusFound)
		case "/here":
			http.Redirect(w, r, srv.URL+"/landed", http.StatusFound)
		default:
			got = append(got, r.Header.Get("X-Plex-Token"))
		}
	}))
	defer srv.Close()
	client := &http.Client{CheckRedirect: keepTokens}
	for _, path := range []string{"/away", "/here"} {
		req, _ := http.NewRequest(http.MethodGet, srv.URL+path, nil)
		req.Header.Set("X-Plex-Token", "secret")
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
	}
	if len(got) != 2 || got[0] != "" || got[1] != "secret" {
		t.Errorf("the tokens the redirects reached: %q", got)
	}
}

// TestServerPlexListsOwnedAnew asks plex.tv for the addresses of a server
// the user owns once none of those kept answers, and of a shared one, whose
// token plex.tv may not take, never.
func TestServerPlexListsOwnedAnew(t *testing.T) {
	srv := plextest.New()
	defer srv.Close()
	a, _ := plexApp(t, srv)
	api, _ := a.serverClients()
	resources := func() (n int) {
		for _, c := range srv.Calls() {
			if c.Path == "/api/v2/resources" {
				n++
			}
		}
		return n
	}
	for _, owned := range []bool{false, true} {
		before := resources()
		c := a.plexClient(serverCredentials{Kind: ServerPlex, Server: "http://127.0.0.1:1", Token: plextest.ServerToken, MachineID: plextest.MachineID,
			Owned: owned, Connections: []plex.Connection{{URI: "http://127.0.0.1:1", Local: true}}}, api)
		c.Albums(context.Background())
		if asked := resources() > before; asked != owned {
			t.Errorf("owned %v: plex.tv asked %v", owned, asked)
		}
	}
}
