package app

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/plex/plextest"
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
