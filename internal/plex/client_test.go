package plex_test

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/plex"
	"github.com/fzn0x/mixmusic/internal/plex/plextest"
	"github.com/fzn0x/mixmusic/internal/sources"
)

var id = plex.Identity{ClientID: "c0ffee", Version: "0.5.19"}

// client is a client of srv's server, signed in with its token.
func client(srv *plextest.Server) *plex.Client {
	return plex.New(plex.Credentials{Server: srv.URL, Token: plextest.ServerToken, Identity: id}, nil)
}

// TestSignInByCode signs in by the code typed at plex.tv/link: the code
// plex.tv gives, the token once the user typed it, their name, and the
// account's servers, of which the address that answers is chosen, and
// other devices left out (#1925).
func TestSignInByCode(t *testing.T) {
	srv := plextest.New()
	defer srv.Close()
	ctx := context.Background()
	acct := plex.NewAccount(id, "", nil).At(srv.URL)
	pin, err := acct.NewPin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if pin.Code != plextest.Code || pin.ID != plextest.PinID {
		t.Fatalf("pin %+v", pin)
	}
	go func() {
		time.Sleep(1500 * time.Millisecond)
		srv.Link()
	}()
	got, err := acct.WaitPin(ctx, pin.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Token != plextest.AccountToken || acct.Token != plextest.AccountToken {
		t.Fatalf("token %q, account keeps %q", got.Token, acct.Token)
	}
	if user, err := acct.User(ctx); err != nil || user != plextest.User {
		t.Errorf("user %q, %v", user, err)
	}
	srv.AddServer("Cabin")
	servers, err := acct.Servers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, s := range servers {
		names = append(names, s.Name)
	}
	if !slices.Equal(names, []string{"Living room", "Cabin"}) {
		t.Fatalf("servers %q", names)
	}
	if s := servers[0]; s.ClientID != plextest.MachineID || s.AccessToken != plextest.ServerToken || !s.Owned || len(s.Connections) != 2 {
		t.Errorf("server %+v", s)
	}
	// The local address's name doesn't resolve: its address and port
	// answer, over plain http on the local network.
	addr, err := plex.Reach(ctx, nil, id, servers[0], nil)
	if err != nil || addr != srv.URL {
		t.Errorf("reached %q, %v, want %q", addr, err, srv.URL)
	}
	if _, err := plex.Reach(ctx, nil, id, servers[1], nil); !errors.Is(err, plex.ErrUnreachable) {
		t.Errorf("a server of no address that answers: %v", err)
	}
	for _, c := range srv.Calls() {
		if strings.HasPrefix(c.Path, "/api/v2/") && (c.Header.Get("X-Plex-Client-Identifier") != id.ClientID || c.Header.Get("X-Plex-Product") != "MixMusic") {
			t.Errorf("%s %s didn't say who calls: %v", c.Method, c.Path, c.Header)
		}
	}
}

// TestPinRunsOut stops waiting once the code ran out, and as the wait is
// given up.
func TestPinRunsOut(t *testing.T) {
	srv := plextest.New()
	defer srv.Close()
	acct := plex.NewAccount(id, "", nil).At(srv.URL)
	srv.Expire()
	if _, err := acct.WaitPin(context.Background(), plextest.PinID); !errors.Is(err, plex.ErrPinGone) {
		t.Errorf("a code that ran out: %v", err)
	}
	srv2 := plextest.New()
	defer srv2.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 1200*time.Millisecond)
	defer cancel()
	if _, err := plex.NewAccount(id, "", nil).At(srv2.URL).WaitPin(ctx, plextest.PinID); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a wait given up: %v", err)
	}
}

// TestServerInfo tells a Plex server by its identity, asked with no
// token, and takes only its own token.
func TestServerInfo(t *testing.T) {
	srv := plextest.New()
	defer srv.Close()
	ctx := context.Background()
	info, err := plex.New(plex.Credentials{Server: srv.URL, Identity: id}, nil).Info(ctx)
	if err != nil || info.MachineID != plextest.MachineID {
		t.Errorf("info %+v, %v", info, err)
	}
	if info, err := client(srv).Check(ctx); err != nil || info.Name != "Living room" {
		t.Errorf("check %+v, %v", info, err)
	}
	if _, err := plex.New(plex.Credentials{Server: srv.URL, Token: "wrong", Identity: id}, nil).Check(ctx); !errors.Is(err, plex.ErrRefused) {
		t.Errorf("a wrong token: %v", err)
	}
	other := httptest.NewServer(http.NotFoundHandler())
	defer other.Close()
	if _, err := plex.New(plex.Credentials{Server: other.URL, Identity: id}, nil).Info(ctx); !errors.Is(err, plex.ErrNotServer) {
		t.Errorf("another server: %v", err)
	}
}

// TestLibrary reads the server's albums, artists, playlists and a search,
// with the songs of an album, its disc and track numbers, artist and
// cover, the numbers Plex sends as strings too.
func TestLibrary(t *testing.T) {
	srv := plextest.New()
	defer srv.Close()
	ctx := context.Background()
	c := client(srv)
	albums, err := c.Albums(ctx)
	if err != nil || len(albums) != 2 || albums[0].Title != "Colorsmoke EP" || albums[0].TrackCount != 2 {
		t.Fatalf("albums %+v, %v", albums, err)
	}
	album, err := c.Album(ctx, "201")
	if err != nil {
		t.Fatal(err)
	}
	if len(album.Tracks) != 2 || album.Year != "2007" || len(album.Artists) != 1 || album.Artists[0].Name != "Synthetic" {
		t.Fatalf("album %+v", album)
	}
	tr := album.Tracks[0]
	if tr.ID != media.ID(media.SourceServer, "101") || tr.Title != "BrownSmoke" || tr.TrackNumber != 1 || tr.DiscNumber != 1 ||
		tr.DurationMs != 304000 || tr.Album == nil || tr.Album.Name != "Colorsmoke EP" || len(tr.Artists) != 1 || tr.Artists[0].Name != "Synthetic" {
		t.Errorf("track %+v", tr)
	}
	if len(tr.Artwork) != 2 || !strings.Contains(tr.Artwork[0].URL, "/photo/:/transcode?") || strings.Contains(tr.Artwork[0].URL, plextest.ServerToken) {
		t.Errorf("covers %+v, which carry no token", tr.Artwork)
	}
	artist, err := c.Artist(ctx, "301")
	if err != nil || artist.Name != "Synthetic" || len(artist.Albums) != 2 {
		t.Errorf("artist %+v, %v", artist, err)
	}
	if artists, err := c.Artists(ctx); err != nil || len(artists) != 1 {
		t.Errorf("artists %+v, %v", artists, err)
	}
	pls, err := c.Playlists(ctx)
	if err != nil || len(pls) != 1 || pls[0].Title != "Evening" || !pls[0].Mine {
		t.Fatalf("playlists %+v, %v", pls, err)
	}
	pl, err := c.Playlist(ctx, "401")
	if err != nil || len(pl.Tracks) != 2 || pl.Tracks[0].Title != "GreySmoke" {
		t.Errorf("playlist %+v, %v", pl, err)
	}
	res, err := c.Search(ctx, "smoke")
	if err != nil || len(res.Tracks) != 2 || len(res.Albums) != 1 || len(res.Artists) != 0 {
		t.Errorf("search %+v, %v", res, err)
	}
	if res, err := c.Search(ctx, "synth"); err != nil || len(res.Artists) != 1 {
		t.Errorf("search of the artist %+v, %v", res, err)
	}
	if shelves, err := c.Shelves(ctx); err != nil || len(shelves) != 2 || shelves[0].Key != sources.ShelfNewest {
		t.Errorf("shelves %+v, %v", shelves, err)
	}
	if songs, err := c.Shuffle(ctx, 2); err != nil || len(songs) != 2 {
		t.Errorf("shuffle %+v, %v", songs, err)
	}
}

// TestStream plays a song's file as the server keeps it, with its token
// in a header alone, and an MP3 the server makes of it at a lower quality,
// of a kind the engine doesn't play, once the server decided it can; a
// server with no bandwidth left refuses, in its words.
func TestStream(t *testing.T) {
	srv := plextest.New()
	defer srv.Close()
	ctx := context.Background()
	c := client(srv)
	s, err := c.Stream(ctx, "101", sources.Original)
	if err != nil {
		t.Fatal(err)
	}
	if !s.Original || s.Format != "flac" || s.Bitrate != 880 || s.SampleRate != 44100 || s.BitDepth != 16 ||
		s.URL != srv.URL+"/library/parts/101/1700000000/file.flac" {
		t.Errorf("original %+v", s)
	}
	req, _ := http.NewRequest(http.MethodGet, s.URL, nil)
	s.Authorize(req)
	if req.Header.Get("X-Plex-Token") != plextest.ServerToken {
		t.Errorf("the stream's request carries no token: %v", req.Header)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("the file: %v %v", res, err)
	}
	res.Body.Close()
	for _, tc := range []struct {
		key string
		q   sources.Quality
		kb  string
	}{{"101", sources.Low, "128"}, {"103", sources.Original, "320"}} {
		s, err := c.Stream(ctx, tc.key, tc.q)
		if err != nil {
			t.Fatal(err)
		}
		u, _ := url.Parse(s.URL)
		if s.Original || s.Format != "mp3" || u.Path != "/music/:/transcode/universal/start.mp3" || u.Query().Get("musicBitrate") != tc.kb ||
			u.Query().Get("path") != "/library/metadata/"+tc.key || strings.Contains(s.URL, plextest.ServerToken) {
			t.Errorf("%s at %d: %+v", tc.key, tc.q, s)
		}
		req, _ := http.NewRequest(http.MethodGet, s.URL, nil)
		s.Authorize(req)
		res, err := http.DefaultClient.Do(req)
		if err != nil || res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "audio/mpeg" {
			t.Fatalf("the transcode: %v %v", res, err)
		}
		res.Body.Close()
	}
	srv.RefuseStreams()
	var re *plex.RefusedError
	if _, err := c.Stream(ctx, "101", sources.Low); !errors.As(err, &re) || re.Code != 2000 || re.Text != "Not enough bandwidth" {
		t.Errorf("a refused transcode: %v", err)
	}
}

// TestLikesAndPlays rates a liked song 5 stars, lists it among those liked
// and takes the rating away again, and tells the server what plays and
// what was played.
func TestLikesAndPlays(t *testing.T) {
	srv := plextest.New()
	defer srv.Close()
	ctx := context.Background()
	c := client(srv)
	if err := c.SetLiked(ctx, "101", true); err != nil {
		t.Fatal(err)
	}
	if r := srv.Rating("101"); r != "10" {
		t.Errorf("rated %q", r)
	}
	liked, err := c.Liked(ctx)
	if err != nil || len(liked) != 1 || liked[0].Title != "BrownSmoke" {
		t.Errorf("liked %+v, %v", liked, err)
	}
	if err := c.SetLiked(ctx, "101", false); err != nil {
		t.Fatal(err)
	}
	if r := srv.Rating("101"); r != "" {
		t.Errorf("still rated %q", r)
	}
	if err := c.NowPlaying(ctx, "102"); err != nil {
		t.Fatal(err)
	}
	if tl := srv.Timeline(); !slices.Equal(tl, []string{"102 playing"}) {
		t.Errorf("timeline %q", tl)
	}
	if err := c.Played(ctx, []sources.Play{{ID: "102", Start: time.Now()}, {ID: "gone", Start: time.Now()}}); err != nil {
		t.Fatal(err)
	}
	if n := srv.Played("102"); n != 1 {
		t.Errorf("played %d times", n)
	}
}

// TestAuthorize signs the requests of the server's addresses alone.
func TestAuthorize(t *testing.T) {
	c := plex.New(plex.Credentials{Server: "http://192.168.1.10:32400/", Token: "t", Identity: id}, nil)
	for addr, want := range map[string]bool{
		"http://192.168.1.10:32400/photo/:/transcode?url=x": true,
		"http://192.168.1.10:32401/photo/:/transcode":       false,
		"https://example.com/photo":                         false,
	} {
		req, _ := http.NewRequest(http.MethodGet, addr, nil)
		if got := c.Authorize(req); got != want || (req.Header.Get("X-Plex-Token") == "t") != want {
			t.Errorf("%s: %v, %v", addr, got, req.Header)
		}
	}
}

// TestReachAgain calls the server at another of its addresses once the one
// it called stops answering, as a phone's away from home, and tells of it:
// two calls that fail at once share one reach; a request of a known https
// address, as of a song that started streaming there, keeps the token;
// plain http goes to no public address, nor an unknown one.
func TestReachAgain(t *testing.T) {
	srv := plextest.New()
	defer srv.Close()
	ctx := context.Background()
	var mu sync.Mutex
	var moved []string
	dead := "http://127.0.0.1:1"
	// An https address of the server's, which TLS tells apart from any
	// other's: its requests keep the token without a check.
	secure := httptest.NewTLSServer(http.NotFoundHandler())
	defer secure.Close()
	c := plex.New(plex.Credentials{Server: dead, Token: plextest.ServerToken, Identity: id, MachineID: plextest.MachineID, Owned: true,
		Connections: []plex.Connection{{URI: dead, Local: true}, {URI: secure.URL, HTTPS: true}, {URI: srv.URL, Local: true}}}, nil)
	c.OnMove(func(s string, _ []plex.Connection) {
		mu.Lock()
		defer mu.Unlock()
		moved = append(moved, s)
	})
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = c.Albums(ctx)
		}()
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil {
		t.Fatalf("the calls that failed at once: %v", errs)
	}
	mu.Lock()
	if c.Server() != srv.URL || !slices.Equal(moved, []string{srv.URL}) {
		t.Errorf("calls %q, moved %q", c.Server(), moved)
	}
	mu.Unlock()
	req, _ := http.NewRequest(http.MethodGet, secure.URL+"/library/parts/101/1700000000/file.flac", nil)
	if !c.Authorize(req) || req.Header.Get("X-Plex-Token") != plextest.ServerToken {
		t.Errorf("a request of a known https address carries no token: %v", req.Header)
	}

	// An address that answers, of plain http where it may not go.
	never := func(string) bool { return false }
	if _, err := plex.Reach(ctx, nil, id, plex.Resource{ClientID: plextest.MachineID, Owned: true, Connections: []plex.Connection{{URI: srv.URL, Local: true}}}, never); !errors.Is(err, plex.ErrUnreachable) {
		t.Errorf("plain http where it may not go: %v", err)
	}
	for _, conn := range []plex.Connection{
		{URI: "http://8.8.8.8:32400", Local: true},
		{URI: "http://plex.example.com:32400", Local: true},
		{URI: "http://93.184.215.14:32400"},
	} {
		if _, err := plex.Reach(ctx, nil, id, plex.Resource{ClientID: plextest.MachineID, Owned: true, Connections: []plex.Connection{conn}}, nil); !errors.Is(err, plex.ErrUnreachable) {
			t.Errorf("plain http to %s: %v", conn.URI, err)
		}
	}
}

// TestReachRefreshed asks plex.tv's list anew once none of the addresses
// kept answers, as a home's address changed, and reaches the server at one
// of those it lists now.
func TestReachRefreshed(t *testing.T) {
	srv := plextest.New()
	defer srv.Close()
	var kept []plex.Connection
	c := plex.New(plex.Credentials{Server: "http://127.0.0.1:1", Token: plextest.ServerToken, Identity: id, MachineID: plextest.MachineID, Owned: true,
		Connections: []plex.Connection{{URI: "http://127.0.0.1:1", Local: true}},
		Refresh: func(context.Context) ([]plex.Connection, error) {
			return []plex.Connection{{URI: srv.URL, Local: true}}, nil
		}}, nil)
	c.OnMove(func(_ string, conns []plex.Connection) { kept = conns })
	if _, err := c.Albums(context.Background()); err != nil {
		t.Fatal(err)
	}
	if c.Server() != srv.URL || len(kept) != 1 || kept[0].URI != srv.URL {
		t.Errorf("calls %q, keeps %+v", c.Server(), kept)
	}
}

// TestPlainImpostor checks that the server at an address of plain http is
// this one before it gets the token: on another network another server
// may answer there.
func TestPlainImpostor(t *testing.T) {
	srv := plextest.New()
	defer srv.Close()
	var tokens []string
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tokens = append(tokens, r.Header.Get("X-Plex-Token"))
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"MediaContainer":{"machineIdentifier":"someone-else","version":"1.40"}}`))
	}))
	defer other.Close()
	c := plex.New(plex.Credentials{Server: other.URL, Token: plextest.ServerToken, Identity: id, MachineID: plextest.MachineID, Owned: true,
		Connections: []plex.Connection{{URI: other.URL, Local: true}, {URI: srv.URL, Local: true}}}, nil)
	if _, err := c.Albums(context.Background()); err != nil {
		t.Fatal(err)
	}
	if c.Server() != srv.URL || slices.Contains(tokens, plextest.ServerToken) {
		t.Errorf("calls %q; the other server got %q", c.Server(), tokens)
	}
	// A cover kept of that address, of a client just made, isn't signed.
	fresh := plex.New(plex.Credentials{Server: other.URL, Token: plextest.ServerToken, Identity: id, MachineID: plextest.MachineID, Owned: true}, nil)
	req, _ := http.NewRequest(http.MethodGet, other.URL+"/photo/:/transcode?url=x", nil)
	if fresh.Authorize(req) || req.Header.Get("X-Plex-Token") != "" {
		t.Errorf("a cover of another server's plain http address is signed: %v", req.Header)
	}
}

// TestNetworkChanged checks a plain http address anew once the network
// changed: on the one joined, another server answers there.
func TestNetworkChanged(t *testing.T) {
	srv := plextest.New()
	defer srv.Close()
	var mu sync.Mutex
	impostor := false
	var tokens []string
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		other := impostor
		if other {
			tokens = append(tokens, r.Header.Get("X-Plex-Token"))
		}
		mu.Unlock()
		if other {
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"MediaContainer":{"machineIdentifier":"someone-else"}}`))
			return
		}
		// This server, as on the network the check was on.
		srv.Config.Handler.ServeHTTP(w, r)
	}))
	defer front.Close()
	c := plex.New(plex.Credentials{Server: front.URL, Token: plextest.ServerToken, Identity: id, MachineID: plextest.MachineID, Owned: true}, nil)
	if _, err := c.Albums(context.Background()); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	impostor = true
	mu.Unlock()
	c.NetworkChanged()
	c.Albums(context.Background())
	req, _ := http.NewRequest(http.MethodGet, front.URL+"/photo/:/transcode?url=x", nil)
	c.Authorize(req)
	mu.Lock()
	defer mu.Unlock()
	if slices.Contains(tokens, plextest.ServerToken) || req.Header.Get("X-Plex-Token") != "" {
		t.Errorf("the server at the address after the network changed got the token: %q, %v", tokens, req.Header)
	}
}

// TestReachEndsWithItsCall ends a call as its context does, though the
// reach it started goes on, and the calls after it find the client moved.
func TestReachEndsWithItsCall(t *testing.T) {
	srv := plextest.New()
	defer srv.Close()
	// An address that takes connections and never answers.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	var mu sync.Mutex
	var held []net.Conn
	t.Cleanup(func() {
		mu.Lock()
		defer mu.Unlock()
		for _, conn := range held {
			conn.Close()
		}
	})
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			held = append(held, conn)
			mu.Unlock()
		}
	}()
	hang := "http://" + ln.Addr().String()
	c := plex.New(plex.Credentials{Server: "http://127.0.0.1:1", Token: plextest.ServerToken, Identity: id, MachineID: plextest.MachineID, Owned: true,
		Connections: []plex.Connection{{URI: hang, Local: true}, {URI: srv.URL, Local: true}}}, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	c.Albums(ctx)
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("the call waited %v for the reach it started", d)
	}
	deadline := time.Now().Add(10 * time.Second)
	for c.Server() != srv.URL && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := c.Albums(context.Background()); err != nil || c.Server() != srv.URL {
		t.Errorf("after the reach: %q, %v", c.Server(), err)
	}
}

// TestLibraryQuirks reads a whole list of pages shorter than asked, lists
// a song found by the searches of two libraries once, and the liked songs
// of their rating alone of a server that ignores the filter.
func TestLibraryQuirks(t *testing.T) {
	srv := plextest.New()
	defer srv.Close()
	ctx := context.Background()
	srv.PageSize(1)
	srv.SecondLibrary()
	srv.IgnoreFilters()
	c := client(srv)
	if albums, err := c.Albums(ctx); err != nil || len(albums) != 2 {
		t.Errorf("albums of pages of one: %+v, %v", albums, err)
	}
	if res, err := c.Search(ctx, "smoke"); err != nil || len(res.Tracks) != 2 || len(res.Albums) != 1 {
		t.Errorf("search of two libraries: %+v, %v", res, err)
	}
	if err := c.SetLiked(ctx, "102", true); err != nil {
		t.Fatal(err)
	}
	if liked, err := c.Liked(ctx); err != nil || len(liked) != 1 || liked[0].Title != "GreySmoke" {
		t.Errorf("liked %+v, %v", liked, err)
	}
}

// TestReachedMeanwhile calls again at once, at the address reached, a call
// that started before another moved the client, and failed after.
func TestReachedMeanwhile(t *testing.T) {
	srv := plextest.New()
	defer srv.Close()
	// An address whose first connection hangs, then breaks, and whose
	// others break at once.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for n := 0; ; n++ {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				if n == 0 {
					time.Sleep(600 * time.Millisecond)
				}
				conn.(*net.TCPConn).SetLinger(0)
				conn.Close()
			}()
		}
	}()
	dead := "http://" + ln.Addr().String()
	c := plex.New(plex.Credentials{Server: dead, Token: plextest.ServerToken, Identity: id, MachineID: plextest.MachineID, Owned: true,
		Connections: []plex.Connection{{URI: srv.URL, Local: true}}}, nil)
	slow := make(chan error, 1)
	go func() {
		_, err := c.Albums(context.Background())
		slow <- err
	}()
	time.Sleep(100 * time.Millisecond) // the slow call holds the first connection
	if _, err := c.Albums(context.Background()); err != nil {
		t.Fatalf("the call that moves the client: %v", err)
	}
	if err := <-slow; err != nil {
		t.Errorf("the call that started before the move: %v", err)
	}
}

// front is a plain http server in front of srv, of three modes: srv's own,
// another server's, whose identity is another's, and none, which breaks
// each connection; gate, once set, holds /identity until it's closed.
type front struct {
	*httptest.Server
	mu     sync.Mutex
	mode   string
	gate   chan struct{}
	tokens []string
}

func newFront(t *testing.T, srv *plextest.Server, prefix string) *front {
	f := &front{mode: "srv"}
	inner := http.Handler(srv.Config.Handler)
	if prefix != "" {
		inner = http.StripPrefix(prefix, inner)
	}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		mode, gate := f.mode, f.gate
		if mode == "other" {
			f.tokens = append(f.tokens, r.Header.Get("X-Plex-Token"))
		}
		f.mu.Unlock()
		if gate != nil && strings.HasSuffix(r.URL.Path, "/identity") {
			<-gate
		}
		switch mode {
		case "other":
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"MediaContainer":{"machineIdentifier":"someone-else"}}`))
		case "none":
			conn, _, _ := w.(http.Hijacker).Hijack()
			conn.(*net.TCPConn).SetLinger(0)
			conn.Close()
		default:
			inner.ServeHTTP(w, r)
		}
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *front) set(mode string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.mode = mode
}

// got reports whether the other server got the token.
func (f *front) got() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Contains(f.tokens, plextest.ServerToken)
}

// cover is whether the client signs a cover of base.
func cover(c *plex.Client, base string) bool {
	req, _ := http.NewRequest(http.MethodGet, base+"/photo/:/transcode?url=x", nil)
	return c.Authorize(req) && req.Header.Get("X-Plex-Token") == plextest.ServerToken
}

// TestCheckOfAGeneration counts no check that ended as the network
// changed: on the network joined another server answers there.
func TestCheckOfAGeneration(t *testing.T) {
	srv := plextest.New()
	defer srv.Close()
	f := newFront(t, srv, "")
	c := plex.New(plex.Credentials{Server: f.URL, Token: plextest.ServerToken, Identity: id, MachineID: plextest.MachineID, Owned: true}, nil)
	gate := make(chan struct{})
	f.mu.Lock()
	f.gate = gate
	f.mu.Unlock()
	done := make(chan bool)
	go func() { done <- cover(c, f.URL) }()
	time.Sleep(100 * time.Millisecond) // the check waits at the gate
	c.NetworkChanged()
	close(gate)
	<-done
	f.set("other")
	if cover(c, f.URL) || f.got() {
		t.Error("a check of the network left let another server have the token")
	}
}

// TestPlainBaseWithAPath signs the covers of a server of plain http behind
// a path, as a proxy of the local network puts it, as its calls are.
func TestPlainBaseWithAPath(t *testing.T) {
	srv := plextest.New()
	defer srv.Close()
	f := newFront(t, srv, "/plex")
	base := f.URL + "/plex"
	c := plex.New(plex.Credentials{Server: base, Token: plextest.ServerToken, Identity: id, MachineID: plextest.MachineID, Owned: true}, nil)
	if _, err := c.Albums(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !cover(c, base) {
		t.Error("a cover of the server behind a path isn't signed")
	}
}

// TestCheckWithNoAnswer signs a request whose address's check got no
// answer, as the network comes up: no one answers the request either, and
// one refused for its token would be for good.
func TestCheckWithNoAnswer(t *testing.T) {
	srv := plextest.New()
	defer srv.Close()
	f := newFront(t, srv, "")
	gate := make(chan struct{})
	defer close(gate)
	f.mu.Lock()
	f.gate = gate
	f.mu.Unlock()
	c := plex.New(plex.Credentials{Server: f.URL, Token: plextest.ServerToken, Identity: id, MachineID: plextest.MachineID, Owned: true}, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, f.URL+"/photo/:/transcode?url=x", nil)
	if !c.Authorize(req) || req.Header.Get("X-Plex-Token") != plextest.ServerToken {
		t.Errorf("a request whose check got no answer isn't signed: %v", req.Header)
	}
}

// TestReachOnNewNetwork reaches the server again at once on a new network,
// though a reach failed moments before, as the network went.
func TestReachOnNewNetwork(t *testing.T) {
	srv := plextest.New()
	defer srv.Close()
	var mu sync.Mutex
	up := false
	c := plex.New(plex.Credentials{Server: "http://127.0.0.1:1", Token: plextest.ServerToken, Identity: id, MachineID: plextest.MachineID, Owned: true,
		Connections: []plex.Connection{{URI: "http://127.0.0.1:1", Local: true}},
		Refresh: func(context.Context) ([]plex.Connection, error) {
			mu.Lock()
			defer mu.Unlock()
			if !up {
				return nil, errors.New("no network")
			}
			return []plex.Connection{{URI: srv.URL, Local: true}}, nil
		}}, nil)
	if _, err := c.Albums(context.Background()); err == nil {
		t.Fatal("a call with no network answered")
	}
	mu.Lock()
	up = true
	mu.Unlock()
	c.NetworkChanged()
	if _, err := c.Albums(context.Background()); err != nil || c.Server() != srv.URL {
		t.Errorf("on the new network: %q, %v", c.Server(), err)
	}
}

// TestReachForgetsChecks checks a plain http address anew after a reach:
// where the client is now, another server may answer there.
func TestReachForgetsChecks(t *testing.T) {
	srv := plextest.New()
	defer srv.Close()
	f := newFront(t, srv, "")
	c := plex.New(plex.Credentials{Server: f.URL, Token: plextest.ServerToken, Identity: id, MachineID: plextest.MachineID, Owned: true,
		Connections: []plex.Connection{{URI: f.URL, Local: true}, {URI: srv.URL, Local: true}}}, nil)
	if _, err := c.Albums(context.Background()); err != nil {
		t.Fatal(err)
	}
	f.set("none")
	if _, err := c.Albums(context.Background()); err != nil || c.Server() != srv.URL {
		t.Fatalf("after the front broke: %q, %v", c.Server(), err)
	}
	f.set("other")
	if cover(c, f.URL) || f.got() {
		t.Error("the address checked before the reach let another server have the token")
	}
}
