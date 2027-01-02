package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/downloads"
	"github.com/fzn0x/mixmusic/internal/jellyfin/jellyfintest"
	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/sources"
	"github.com/fzn0x/mixmusic/internal/spotify"
	"github.com/fzn0x/mixmusic/internal/stream"
	"github.com/fzn0x/mixmusic/internal/subsonic/subsonictest"
	"github.com/fzn0x/mixmusic/internal/youtube"
)

// serverApp is an App whose music server sign-in is kept in a store of the
// test's, with a library and an offline cache of its own.
func serverApp(t *testing.T, fn ...func(*settings.Settings)) (*App, *fakeKeeper) {
	t.Helper()
	lib, err := library.Open(filepath.Join(t.TempDir(), "library.json"))
	if err != nil {
		t.Fatal(err)
	}
	keep := newKeeper()
	auth := spotify.NewAuth("")
	a := &App{opts: Options{DataDir: t.TempDir(), Version: "1.2.3"}, settings: testSettings(t, fn...), library: lib,
		cache: stream.NewCache(t.TempDir(), 1<<30), auth: auth, spotify: spotify.NewClient(auth), youtube: youtube.New()}
	a.server.store = serverStore{&secretStore{key: serverSecret, keep: keep}}
	a.server.resolve = func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("93.184.215.14")}, nil
	}
	t.Cleanup(a.stopScrobbling)
	// The record of a track the cache keeps, written beside the player, is
	// written before the folders go.
	t.Cleanup(a.keptOffline.noting.Wait)
	return a, keep
}

// signIn signs a in to srv as alice.
func signIn(t *testing.T, a *App, srv *subsonictest.Server) {
	t.Helper()
	if _, err := (&Accounts{a}).ServerLogin(context.Background(), srv.URL, "alice", "sesame"); err != nil {
		t.Fatal(err)
	}
}

// TestServerSignIn tests the address and the sign-in, then signs in: the
// password goes to the credential store alone, and signing out takes it
// out.
func TestServerSignIn(t *testing.T) {
	srv := subsonictest.New("alice", "sesame")
	defer srv.Close()
	a, keep := serverApp(t)
	acc := &Accounts{a}
	ctx := context.Background()
	check, err := acc.ServerTest(ctx, srv.URL+"/rest/", "alice", "sesame")
	if err != nil || check != (ServerCheck{Kind: ServerSubsonic, Name: "Navidrome", Version: "0.53.3 (test)", User: "alice"}) {
		t.Fatalf("ServerTest = %+v, %v", check, err)
	}
	if a.serverAccount().SignedIn {
		t.Fatal("testing signed in")
	}
	if _, err := acc.ServerTest(ctx, srv.URL, "alice", "wrong"); err == nil || ErrorWords(err) != "Navidrome refused the user name or the password" {
		t.Errorf("a wrong password: %q", ErrorWords(err))
	}
	status, err := acc.ServerLogin(ctx, srv.URL, "alice", "sesame")
	if err != nil {
		t.Fatal(err)
	}
	host := strings.TrimPrefix(srv.URL, "http://")
	if got := status.Server; !got.SignedIn || got.Name != "Navidrome" || got.User != "alice" || got.Host != host || !got.Plain {
		t.Errorf("status = %+v", got)
	}
	if kept := string(keep.kept[serverSecret]); !strings.Contains(kept, `"password":"sesame"`) {
		t.Errorf("the credential store keeps %s", kept)
	}
	if data, _ := os.ReadFile(filepath.Join(a.opts.DataDir, "..", "settings.json")); bytes.Contains(data, []byte("sesame")) {
		t.Error("settings.json holds the password")
	}
	if _, err := acc.ServerLogout(ctx); err != nil {
		t.Fatal(err)
	}
	if _, ok := keep.kept[serverSecret]; ok || a.serverAccount().SignedIn {
		t.Error("signing out kept the sign-in")
	}
}

// TestServerAddresses refuses what isn't a server's address, plain http
// outside the local network, a server that doesn't answer, and one that
// isn't a music server.
func TestServerAddresses(t *testing.T) {
	a, _ := serverApp(t)
	acc := &Accounts{a}
	ctx := context.Background()
	if _, err := acc.ServerTest(ctx, "ftp://music", "a", "b"); err == nil || !strings.HasPrefix(ErrorWords(err), "this isn't the address of a server") {
		t.Errorf("ftp: %q", ErrorWords(err))
	}
	if _, err := acc.ServerTest(ctx, "http://music.example.com", "a", "b"); err == nil || !strings.HasPrefix(ErrorWords(err), "plain http is for a server") {
		t.Errorf("plain http: %q", ErrorWords(err))
	}
	gone := subsonictest.New("alice", "sesame")
	gone.Close()
	if _, err := acc.ServerTest(ctx, gone.URL, "alice", "sesame"); err == nil || !strings.HasSuffix(ErrorWords(err), "doesn't answer: check its address, and that the server runs") {
		t.Errorf("a server that's gone: %q", ErrorWords(err))
	}
}

// TestServerCatalog opens the server's albums, artists and playlists by
// their IDs, searches it, and reads the user's library there.
func TestServerCatalog(t *testing.T) {
	srv := subsonictest.New("alice", "sesame")
	defer srv.Close()
	a, _ := serverApp(t)
	cat, col := &Catalog{a}, &Collection{a}
	ctx := context.Background()
	if _, err := cat.Album(ctx, "srv:al1"); !errors.Is(err, errSourceSignedOut) {
		t.Errorf("an album signed out: %v", err)
	}
	signIn(t, a, srv)
	if al, err := cat.Album(ctx, "srv:al1"); err != nil || len(al.Tracks) != 2 {
		t.Errorf("Album = %+v, %v", al, err)
	}
	if ar, err := cat.Artist(ctx, "srv:ar1"); err != nil || len(ar.Albums) != 2 {
		t.Errorf("Artist = %+v, %v", ar, err)
	}
	if p, err := cat.Playlist(ctx, "srv:pl-Evening"); err != nil || len(p.Tracks) != 2 {
		t.Errorf("Playlist = %+v, %v", p, err)
	}
	if res, err := cat.SourceSearch(ctx, media.SourceServer, "grey"); err != nil || len(res.Tracks) != 1 {
		t.Errorf("SourceSearch = %+v, %v", res, err)
	}
	songs, err := cat.ArtistSongs(ctx, "srv:ar1", nil)
	if err != nil || len(songs) != 3 {
		t.Errorf("ArtistSongs = %d, %v", len(songs), err)
	}
	shelves, err := col.SourceShelves(ctx, media.SourceServer)
	if err != nil || len(shelves) != 4 || shelves[0].Title == "" {
		t.Errorf("SourceShelves = %+v, %v", shelves, err)
	}
	if random, err := col.SourceShuffle(ctx, media.SourceServer); err != nil || len(random) != 3 {
		t.Errorf("SourceShuffle = %d, %v", len(random), err)
	}
}

// TestServerLikes stars a song liked in MixMusic on the server, and takes
// the star back with the like.
func TestServerLikes(t *testing.T) {
	srv := subsonictest.New("alice", "sesame")
	defer srv.Close()
	a, _ := serverApp(t)
	signIn(t, a, srv)
	col := &Collection{a}
	ctx := context.Background()
	song := media.Track{ID: "srv:s2", Source: media.SourceServer, Title: "GreySmoke", Artists: []media.Ref{{Name: "Synthetic"}}}
	if err := col.SetLiked(ctx, song, true); err != nil || !srv.Starred("s2") {
		t.Fatalf("SetLiked(true): %v, starred %v", err, srv.Starred("s2"))
	}
	if liked, err := col.SourceLiked(ctx, media.SourceServer); err != nil || len(liked) != 1 || liked[0].ID != "srv:s2" {
		t.Errorf("SourceLiked = %+v, %v", liked, err)
	}
	if err := col.SetLiked(ctx, song, false); err != nil || srv.Starred("s2") {
		t.Errorf("SetLiked(false): %v, starred %v", err, srv.Starred("s2"))
	}
}

// TestServerPlays plays a track of the server from its file, which joins
// the offline cache once it came whole, and plays from there next, also
// once the server is gone; a track the cache doesn't hold passes over.
func TestServerPlays(t *testing.T) {
	srv := subsonictest.New("alice", "sesame")
	a, _ := serverApp(t)
	signIn(t, a, srv)
	p := &Player{a}
	ctx := context.Background()
	flac := media.Track{ID: "srv:s1", Source: media.SourceServer, Title: "BrownSmoke"}
	src, err := p.Prepare(ctx, flac)
	if err != nil || src.Mode != PlaybackStream || src.Cached || !strings.Contains(src.URL, "/src/server/") || strings.Contains(src.URL, "sesame") {
		t.Fatalf("Prepare = %+v, %v", src, err)
	}
	r, err := a.openNative(ctx, src.URL, func() bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(r)
	r.Close()
	if err != nil || !bytes.Equal(data, srv.Songs[0].Data) {
		t.Fatalf("read %d bytes, %v", len(data), err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !a.sourcedOffline(flac) {
		if time.Now().After(deadline) {
			t.Fatal("the track didn't join the offline cache")
		}
		time.Sleep(10 * time.Millisecond)
	}
	srv.Close()
	src, err = p.Prepare(ctx, flac)
	if err != nil || !src.Cached {
		t.Fatalf("Prepare from the cache = %+v, %v", src, err)
	}
	r, err = a.openNative(ctx, src.URL, func() bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	data, _ = io.ReadAll(r)
	r.Close()
	if !bytes.Equal(data, srv.Songs[0].Data) {
		t.Errorf("the cache's copy is %d bytes", len(data))
	}
	_, err = p.Prepare(ctx, media.Track{ID: "srv:s2", Source: media.SourceServer})
	var down *player.SourceDown
	if !errors.As(err, &down) || down.Message != "Can't reach your music server" || down.Down(flac) ||
		!down.Down(media.Track{ID: "srv:s3", Source: media.SourceServer}) || down.Down(media.Track{ID: "yt:abcdefghijk", Source: media.SourceYouTube}) {
		t.Errorf("Prepare with the server gone = %v", err)
	}
	if info, err := p.TrackInfo(ctx, flac, nil); err != nil || info.Server == nil || info.Server.Name != "Navidrome" ||
		!info.Server.Original || info.Server.Format != "flac" || info.File == nil || info.File.Kind != FileCache {
		t.Errorf("TrackInfo = %+v, %v", info, err)
	}
}

// TestServerQuality asks for a transcode while the settings ask for a
// lower quality, and keeps it apart from the file in the cache.
func TestServerQuality(t *testing.T) {
	srv := subsonictest.New("alice", "sesame")
	defer srv.Close()
	a, _ := serverApp(t, func(s *settings.Settings) { s.ServerQuality = 128 })
	signIn(t, a, srv)
	ctx := context.Background()
	flac := media.Track{ID: "srv:s1", Source: media.SourceServer}
	src, err := (&Player{a}).Prepare(ctx, flac)
	if err != nil {
		t.Fatal(err)
	}
	r, err := a.openNative(ctx, src.URL, func() bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	io.ReadAll(r)
	r.Close()
	calls := srv.Calls()
	last := calls[len(calls)-1]
	if last.Method != "stream" || last.Params["format"][0] != "opus" || last.Params["maxBitRate"][0] != "128" {
		t.Errorf("streamed %+v", last)
	}
}

// TestServerQualityOnMetered streams a server's track, over a metered
// connection, in the quality chosen for it, and plays a copy the cache keeps in
// any quality there, which its mark tells too (#1620).
func TestServerQualityOnMetered(t *testing.T) {
	srv := subsonictest.New("alice", "sesame")
	defer srv.Close()
	a, _ := serverApp(t, func(s *settings.Settings) { s.ServerQualityOnMetered = 128 })
	a.opts.CacheDir = t.TempDir()
	a.downloads = downloads.Open(filepath.Join(t.TempDir(), "downloads"), downloads.Options{})
	t.Cleanup(a.downloads.Close)
	signIn(t, a, srv)
	ctx := context.Background()
	flac := media.Track{ID: "srv:s1", Source: media.SourceServer}
	play := func() (cached bool, asked string) {
		t.Helper()
		before := len(srv.Calls())
		src, err := (&Player{a}).Prepare(ctx, flac)
		if err != nil {
			t.Fatal(err)
		}
		a.noteCached(flac, src, nil)
		r, err := a.openNative(ctx, src.URL, func() bool { return false })
		if err != nil {
			t.Fatal(err)
		}
		io.ReadAll(r)
		r.Close()
		// Track info tells of what plays, once the connection changed too.
		now, metered := playerSource(src), a.metered.Load()
		info := infoOf(t, a, flac, &now)
		a.metered.Store(!metered)
		since := infoOf(t, a, flac, &now)
		a.metered.Store(metered)
		if (info.File != nil) != src.Cached || (since.File != nil) != src.Cached || *info.Server != *since.Server {
			t.Errorf("Track info tells of the file %+v and the server's %+v, then of %+v and %+v", info.File, info.Server, since.File, since.Server)
		}
		for _, c := range srv.Calls()[before:] {
			if c.Method == "stream" {
				asked = strings.Join(c.Params["maxBitRate"], "")
				if asked == "" {
					asked = "original"
				}
			}
		}
		return src.Cached, asked
	}
	c := a.serverConnection()
	file, small := serverCacheKey(c, "s1", sources.Original), serverCacheKey(c, "s1", sources.Low)
	// marked tells the track's mark, once the cache holds key alone.
	marked := func(key string) bool {
		t.Helper()
		snap := waitAppCache(t, &System{a}, key, func(s *stream.CacheSnapshot) bool { return s.Has(key) && s.Has(file) != s.Has(small) })
		_, looked := (&System{a}).TrackCacheKeys(flac, nil, snap, a.settings.Get())
		return snap.Has(looked)
	}
	a.metered.Store(true)
	if cached, asked := play(); cached || asked != "128" {
		t.Errorf("over a metered connection it plays from the cache %v, or asks for %q", cached, asked)
	}
	if !marked(small) {
		t.Error("its transcode doesn't mark it as kept")
	}
	a.metered.Store(false)
	if marked(small) {
		t.Error("off it, a transcode marks the track as kept")
	}
	if cached, asked := play(); cached || asked != "original" {
		t.Errorf("off it, it plays from the cache %v, or asks for %q", cached, asked)
	}
	// Both are kept now, and the list shows the track once.
	eventually(t, "both copies, recorded", func() bool {
		_, one := a.record(small)
		_, other := a.record(file)
		return one && other && a.cache.Has(small) && a.cache.Has(file)
	})
	if got := (&Downloads{a}).Cached(); len(got) != 1 || got[0].ID != flac.ID {
		t.Errorf("the cache lists %+v", got)
	}
	a.cache.Remove(small)
	a.metered.Store(true)
	if cached, asked := play(); !cached || asked != "" || !marked(file) {
		t.Errorf("with the file kept, over a metered connection it plays from the cache %v, marked %v, or asks for %q", cached, marked(file), asked)
	}
	if got := a.cachedKey(flac); got != file {
		t.Errorf("its lyrics are looked for by %q, not the copy's %q", got, file)
	}
	// Where no quality was chosen for it, it's as any connection.
	if err := a.settings.Update(func(s *settings.Settings) error { s.ServerQuality, s.ServerQualityOnMetered = 128, 0; return nil }); err != nil {
		t.Fatal(err)
	}
	if cached, asked := play(); cached || asked != "128" {
		t.Errorf("with Same as Server quality, it plays from the cache %v, or asks for %q", cached, asked)
	}
	a.cache.Remove(small)
	if marked(file) {
		t.Error("the file, which doesn't play, marks the track as kept")
	}
}

// TestServerScrobbles tells the server what plays of its tracks, and none
// of the others'.
func TestServerScrobbles(t *testing.T) {
	srv := subsonictest.New("alice", "sesame")
	defer srv.Close()
	a, _ := serverApp(t)
	signIn(t, a, srv)
	song := media.Track{ID: "srv:s1", Source: media.SourceServer, Title: "BrownSmoke", Artists: []media.Ref{{Name: "Synthetic"}}, DurationMs: 304000}
	a.scrobble(NowPlaying{Track: &song, Playing: true, PositionMs: 1000, DurationMs: 304000, Speed: 1})
	deadline := time.Now().Add(5 * time.Second)
	for {
		var now bool
		for _, c := range srv.Calls() {
			now = now || c.Method == "scrobble" && c.Params["submission"][0] == "false" && c.Params["id"][0] == "s1"
		}
		if now {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the server wasn't told what plays: %+v", srv.Calls())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestServerJellyfin finds a Jellyfin server where there is no Subsonic
// API, or an Emby one, signs in to it, keeping its token and not the
// password, opens, likes and plays its tracks, and ends the session as it
// signs out.
func TestServerJellyfin(t *testing.T) {
	t.Run("Jellyfin", func(t *testing.T) { testServerJellyfin(t, jellyfintest.New("alice", "sesame"), "Jellyfin") })
	// Emby's calls of the user's items are its own: its client is
	// Jellyfin's, told it is Emby's.
	t.Run("Emby", func(t *testing.T) { testServerJellyfin(t, jellyfintest.NewEmby("alice", "sesame"), "Emby") })
}

func testServerJellyfin(t *testing.T, srv *jellyfintest.Server, name string) {
	defer srv.Close()
	a, keep := serverApp(t)
	acc := &Accounts{a}
	ctx := context.Background()
	if _, err := acc.ServerTest(ctx, srv.URL, "", "sesame"); err == nil || ErrorWords(err) != "type your user name: "+name+" signs in with it" {
		t.Errorf("no user name: %q", ErrorWords(err))
	}
	if _, err := acc.ServerTest(ctx, srv.URL+"/web/#/home.html", "alice", "wrong"); err == nil || ErrorWords(err) != name+" refused the user name or the password" {
		t.Errorf("a wrong password: %q", ErrorWords(err))
	}
	check, err := acc.ServerTest(ctx, srv.URL, "alice", "sesame")
	if err != nil || check.Kind != ServerJellyfin || check.Name != name || check.User != "alice" {
		t.Errorf("ServerTest = %+v, %v", check, err)
	}
	status, err := acc.ServerLogin(ctx, srv.URL, "alice", "sesame")
	if err != nil {
		t.Fatal(err)
	}
	if got := status.Server; !got.SignedIn || got.Kind != ServerJellyfin || got.Name != name || got.User != "alice" {
		t.Errorf("status = %+v", got)
	}
	kept := string(keep.kept[serverSecret])
	if strings.Contains(kept, "sesame") || !strings.Contains(kept, jellyfintest.Token) || strings.Contains(kept, `"emby":true`) != srv.Emby {
		t.Errorf("the credential store keeps %s", kept)
	}
	if al, err := (&Catalog{a}).Album(ctx, "srv:al1"); err != nil || len(al.Tracks) != 2 {
		t.Errorf("Album = %+v, %v", al, err)
	}
	// After an update, Emby hears of the version MixMusic signed in with,
	// as it tells devices apart by it; Jellyfin of MixMusic's.
	a.opts.Version = "1.2.4"
	a.openServer()
	if _, err := (&Catalog{a}).Album(ctx, "srv:al1"); err != nil {
		t.Fatal(err)
	}
	calls := srv.Calls()
	version := `Version="1.2.4"`
	if srv.Emby {
		version = `Version="1.2.3"`
	}
	if got := calls[len(calls)-1].Authorization; !strings.Contains(got, version) {
		t.Errorf("after an update, the server heard %s, want %s", got, version)
	}
	song := media.Track{ID: "srv:a1", Source: media.SourceServer, Title: "BrownSmoke", Artists: []media.Ref{{Name: "Synthetic"}}}
	if err := (&Collection{a}).SetLiked(ctx, song, true); err != nil || !srv.Favorite("a1") {
		t.Errorf("SetLiked: %v, favourite %v", err, srv.Favorite("a1"))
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
	if _, err := acc.ServerLogout(ctx); err != nil {
		t.Fatal(err)
	}
	calls = srv.Calls()
	if last := calls[len(calls)-1]; last.Path != "/Sessions/Logout" {
		t.Errorf("signing out called %s last", last.Path)
	}
}
