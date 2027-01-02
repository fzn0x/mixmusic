package jellyfin

import (
	"context"
	"errors"
	"image"
	_ "image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/jellyfin/jellyfintest"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/sources"
)

// eachServer runs test on a Jellyfin server, and on an Emby one.
func eachServer(t *testing.T, test func(t *testing.T, start func(user, password string) *jellyfintest.Server)) {
	t.Run("Jellyfin", func(t *testing.T) { test(t, jellyfintest.New) })
	t.Run("Emby", func(t *testing.T) { test(t, jellyfintest.NewEmby) })
}

// signedIn is a client of srv, signed in as alice.
func signedIn(t *testing.T, srv *jellyfintest.Server) *Client {
	t.Helper()
	c := New(Credentials{Server: srv.URL, DeviceID: "device-1", Version: "1.2.3", Emby: srv.Emby}, srv.Client())
	if _, err := c.SignIn(context.Background(), "alice", "sesame"); err != nil {
		t.Fatal(err)
	}
	return c
}

// TestSignIn finds a Jellyfin server, or an Emby one, and signs in with
// the user's name and password, which go in the body alone: the token
// comes back, and goes with each call in the MediaBrowser Authorization
// header.
func TestSignIn(t *testing.T) { eachServer(t, testSignIn) }

func testSignIn(t *testing.T, start func(user, password string) *jellyfintest.Server) {
	srv := start("alice", "sesame")
	defer srv.Close()
	ctx := context.Background()
	info, err := New(Credentials{Server: srv.URL + "/", DeviceID: "device-1", Version: "1.2.3"}, srv.Client()).PublicInfo(ctx)
	product, version := "Jellyfin Server", "10.11.0"
	if srv.Emby {
		product, version = "Emby Server", "4.9.1.21"
	}
	if err != nil || info.Product != product || info.Version != version || info.Emby != srv.Emby || info.Name != "living-room" {
		t.Fatalf("PublicInfo = %+v, %v", info, err)
	}
	c := New(Credentials{Server: srv.URL + "/", DeviceID: "device-1", Version: "1.2.3", Emby: info.Emby}, srv.Client())
	if _, err := c.SignIn(ctx, "alice", "wrong"); !errors.Is(err, ErrRefused) {
		t.Errorf("a wrong password: %v", err)
	}
	session, err := c.SignIn(ctx, "alice", "sesame")
	if err != nil || session.Token != jellyfintest.Token || session.UserID != jellyfintest.UserID || session.User != "alice" {
		t.Fatalf("SignIn = %+v, %v", session, err)
	}
	if _, err := c.Liked(ctx); err != nil {
		t.Fatal(err)
	}
	calls := srv.Calls()
	last := calls[len(calls)-1]
	want := `MediaBrowser Client="MixMusic", Device="` + device() + `", DeviceId="device-1", Version="1.2.3", Token="` + jellyfintest.Token + `"`
	if last.Authorization != want {
		t.Errorf("Authorization = %q, want %q", last.Authorization, want)
	}
	for _, call := range calls {
		if strings.Contains(call.Path+strings.Join(call.Query["api_key"], "")+strings.Join(call.Query["ApiKey"], ""), jellyfintest.Token) {
			t.Errorf("the token went in an address: %+v", call)
		}
	}
}

// TestNotJellyfin tells an address that answers, but not as Jellyfin.
func TestNotJellyfin(t *testing.T) {
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("<!doctype html><title>Router</title>"))
	}))
	defer web.Close()
	if _, err := New(Credentials{Server: web.URL}, nil).PublicInfo(context.Background()); !errors.Is(err, ErrNotServer) {
		t.Errorf("a web page: %v", err)
	}
	notFound := httptest.NewServer(http.NotFoundHandler())
	defer notFound.Close()
	if _, err := New(Credentials{Server: notFound.URL}, nil).PublicInfo(context.Background()); !errors.Is(err, ErrNotServer) {
		t.Errorf("a 404: %v", err)
	}
	// Emby's answer, where it names its product.
	named := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"ServerName":"nas","Version":"4.9.1.21","Id":"x1","ProductName":"Emby Server"}`))
	}))
	defer named.Close()
	if info, err := New(Credentials{Server: named.URL}, nil).PublicInfo(context.Background()); err != nil || !info.Emby {
		t.Errorf("Emby, named: %+v, %v", info, err)
	}
	// JSON of the same shape, of another server, or of none.
	for _, answer := range []string{
		`{"ServerName":"nas","Version":"1.40.0","Id":"x1","ProductName":"Plex Media Server"}`,
		`{"ServerName":"nas","Id":"x1"}`,
		`{"ServerName":"nas","Version":"4.9.1.21"}`,
	} {
		other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(answer))
		}))
		if info, err := New(Credentials{Server: other.URL}, nil).PublicInfo(context.Background()); !errors.Is(err, ErrNotServer) {
			t.Errorf("%s: %+v, %v", answer, info, err)
		}
		other.Close()
	}
}

// TestCatalog reads the library as MixMusic shows it: IDs of the server's
// source, lengths of Jellyfin's ticks, covers by their tags whose
// addresses carry no token.
func TestCatalog(t *testing.T) { eachServer(t, testCatalog) }

func testCatalog(t *testing.T, start func(user, password string) *jellyfintest.Server) {
	srv := start("alice", "sesame")
	defer srv.Close()
	c := signedIn(t, srv)
	ctx := context.Background()
	res, err := c.Search(ctx, "smoke")
	if err != nil || len(res.Tracks) != 2 || len(res.Albums) != 1 || len(res.Artists) != 1 {
		t.Fatalf("Search = %+v, %v", res, err)
	}
	tr := res.Tracks[0]
	if tr.ID != "srv:a1" || tr.Source != media.SourceServer || tr.DurationMs != 304000 || tr.Album == nil || tr.Album.ID != "srv:al1" ||
		len(tr.Artists) != 1 || tr.Artists[0] != (media.Ref{ID: "srv:ar1", Name: "Synthetic"}) || len(tr.Artwork) == 0 {
		t.Errorf("a track = %+v", tr)
	}
	if strings.Contains(tr.Artwork[0].URL, jellyfintest.Token) {
		t.Errorf("a cover's address carries the token: %s", tr.Artwork[0].URL)
	}
	width := "fillWidth="
	if srv.Emby {
		// Emby documents no fill.
		width = "maxWidth="
	}
	if !strings.Contains(tr.Artwork[0].URL, width) {
		t.Errorf("a cover's address asks no %s: %s", width, tr.Artwork[0].URL)
	}
	req, _ := http.NewRequest(http.MethodGet, tr.Artwork[0].URL, nil)
	if !c.Authorize(req) {
		t.Error("Authorize took a cover for another host's")
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := image.Decode(resp.Body); err != nil {
		t.Errorf("the cover isn't an image: %v", err)
	}
	resp.Body.Close()

	al, err := c.Album(ctx, "al1")
	if err != nil || al.Title != "Colorsmoke EP" || len(al.Tracks) != 2 || al.Year != "2007" {
		t.Errorf("Album = %+v, %v", al, err)
	}
	if _, err := c.Album(ctx, "nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("an album the server hasn't: %v", err)
	}
	ar, err := c.Artist(ctx, "ar1")
	if err != nil || ar.Name != "Synthetic" || len(ar.Albums) != 2 {
		t.Errorf("Artist = %+v, %v", ar, err)
	}
	by := "albumArtistIds"
	if srv.Emby {
		// Emby's filter of an artist's albums, of those the artist made;
		// it ignores Jellyfin's.
		by = "ArtistIds"
	}
	if calls := srv.Calls(); !slices.ContainsFunc(calls, func(c jellyfintest.Call) bool { return slices.Equal(c.Query[by], []string{"ar1"}) }) {
		t.Errorf("the artist's albums weren't asked by %s", by)
	}
	p, err := c.Playlist(ctx, "pl1")
	if err != nil || p.Title != "Evening" || len(p.Tracks) != 2 || p.Tracks[0].ID != "srv:a2" {
		t.Errorf("Playlist = %+v, %v", p, err)
	}
	ps, err := c.Playlists(ctx)
	if err != nil || len(ps) != 1 || ps[0].ID != "srv:pl1" {
		t.Errorf("Playlists = %+v, %v", ps, err)
	}
	albums, err := c.Albums(ctx)
	if err != nil || len(albums) != 2 {
		t.Errorf("Albums = %d, %v", len(albums), err)
	}
	artists, err := c.Artists(ctx)
	if err != nil || len(artists) != 1 {
		t.Errorf("Artists = %+v, %v", artists, err)
	}
	shelves, err := c.Shelves(ctx)
	if err != nil || len(shelves) != 2 || shelves[0].Key != sources.ShelfNewest {
		t.Errorf("Shelves = %+v, %v", shelves, err)
	}
	if random, err := c.Shuffle(ctx, 50); err != nil || len(random) != 3 {
		t.Errorf("Shuffle = %d, %v", len(random), err)
	}
}

// TestFavorites marks songs liked in MixMusic as favourites, and reads
// them.
func TestFavorites(t *testing.T) { eachServer(t, testFavorites) }

func testFavorites(t *testing.T, start func(user, password string) *jellyfintest.Server) {
	srv := start("alice", "sesame")
	defer srv.Close()
	c := signedIn(t, srv)
	ctx := context.Background()
	if err := c.SetLiked(ctx, "a2", true); err != nil || !srv.Favorite("a2") {
		t.Fatalf("SetLiked(true): %v", err)
	}
	if liked, err := c.Liked(ctx); err != nil || len(liked) != 1 || liked[0].ID != "srv:a2" {
		t.Errorf("Liked = %+v, %v", liked, err)
	}
	if err := c.SetLiked(ctx, "a2", false); err != nil || srv.Favorite("a2") {
		t.Errorf("SetLiked(false): %v", err)
	}
}

// TestStream plays a file the engine plays as it is (static), a song in
// Apple Lossless as a transcode, and a lower quality as Opus.
func TestStream(t *testing.T) { eachServer(t, testStream) }

func testStream(t *testing.T, start func(user, password string) *jellyfintest.Server) {
	srv := start("alice", "sesame")
	defer srv.Close()
	c := signedIn(t, srv)
	ctx := context.Background()
	for _, tc := range []struct {
		id       string
		q        sources.Quality
		original bool
		format   string
	}{
		{"a1", sources.Original, true, "flac"},
		{"a1", sources.Low, false, "opus"},
		{"a2", sources.High, true, "mp3"},
		{"a3", sources.Original, false, "mp3"},
	} {
		s, err := c.Stream(ctx, tc.id, tc.q)
		if err != nil {
			t.Fatal(err)
		}
		if s.Original != tc.original || s.Format != tc.format || strings.Contains(s.URL, jellyfintest.Token) {
			t.Errorf("Stream(%s, %d) = %+v", tc.id, tc.q, s)
		}
	}
	// An MP3 of any song, which asks the server nothing.
	before := len(srv.Calls())
	for q, kbps := range map[sources.Quality]int{sources.Original: 320, sources.High: 320, sources.Low: 128} {
		if s := c.MP3("a1", q); s.Original || s.Format != "mp3" || s.Bitrate != kbps || strings.Contains(s.URL, jellyfintest.Token) ||
			!strings.Contains(s.URL, "audioCodec=mp3") || !strings.Contains(s.URL, "audioBitRate="+strconv.Itoa(kbps*1000)) {
			t.Errorf("MP3(a1, %d) = %+v", q, s)
		}
	}
	if n := len(srv.Calls()); n != before {
		t.Errorf("an MP3's address took %d calls", n-before)
	}
	s, _ := c.Stream(ctx, "a1", sources.Original)
	if s.SampleRate != 44100 || s.BitDepth != 16 {
		t.Errorf("the file is of %d Hz and %d bits", s.SampleRate, s.BitDepth)
	}
	r, err := sources.Open(ctx, srv.Client(), s, sources.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	data, err := io.ReadAll(r)
	if err != nil || string(data[:4]) != "fLaC" {
		t.Errorf("the stream = %d bytes, %v", len(data), err)
	}
	low, _ := c.Stream(ctx, "a1", sources.Low)
	if !strings.Contains(low.URL, "audioBitRate=128000") || !strings.Contains(low.URL, "audioCodec=opus") || !strings.Contains(low.URL, "container=ogg") {
		t.Errorf("a transcode at 128 kbit/s asks %s", low.URL)
	}
}

// TestPlays reports what starts, and marks the plays that counted played,
// at their time: in UTC, as each server reads it.
func TestPlays(t *testing.T) { eachServer(t, testPlays) }

func testPlays(t *testing.T, start func(user, password string) *jellyfintest.Server) {
	srv := start("alice", "sesame")
	defer srv.Close()
	c := signedIn(t, srv)
	ctx := context.Background()
	if err := c.NowPlaying(ctx, "a1"); err != nil {
		t.Fatal(err)
	}
	calls := srv.Calls()
	if last := calls[len(calls)-1]; last.Path != "/Sessions/Playing" || last.Body["ItemId"] != "a1" {
		t.Errorf("now playing = %+v", last)
	}
	at := time.Date(2026, 12, 6, 17, 0, 0, 0, time.FixedZone("WIB", 7*60*60))
	if err := c.Played(ctx, []sources.Play{{ID: "a1", Start: at}, {ID: "gone", Start: at}}); err != nil {
		t.Fatal(err)
	}
	want := "2026-12-06T10:00:00Z"
	if srv.Emby {
		want = "20261206100000"
	}
	if got := srv.Played("a1"); got != want {
		t.Errorf("played at %q, want %q", got, want)
	}
}
