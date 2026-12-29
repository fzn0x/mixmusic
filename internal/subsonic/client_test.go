package subsonic

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	_ "image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/sources"
	"github.com/fzn0x/mixmusic/internal/subsonic/subsonictest"
)

// signed reports whether an address carries a sign-in.
func signed(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return true
	}
	q := u.Query()
	return strings.Contains(rawURL, "sesame") || q.Has("u") || q.Has("t") || q.Has("s") || q.Has("p") || q.Has("apiKey")
}

func client(srv *subsonictest.Server, user, password string) *Client {
	return New(Credentials{Server: srv.URL, User: user, Password: password}, srv.Client())
}

// TestCheckWithToken signs in with a salted token, never the password,
// and tells the server's name and versions.
func TestCheckWithToken(t *testing.T) {
	srv := subsonictest.New("alice", "sesame")
	defer srv.Close()
	info, err := client(srv, "alice", "sesame").Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := Info{Name: "Navidrome", Version: "0.53.3 (test)", API: "1.16.1", OpenSubsonic: true, User: "alice"}
	if info != want {
		t.Errorf("Check = %+v, want %+v", info, want)
	}
	for _, c := range srv.Calls() {
		if c.Plain {
			t.Errorf("%s sent the password", c.Method)
		}
	}
}

// TestPasswordOnceTokensRefused sends the password, hex-encoded, once the
// server refuses tokens (error 41), and from then on.
func TestPasswordOnceTokensRefused(t *testing.T) {
	srv := subsonictest.New("alice", "sesame")
	srv.NoTokens = true
	defer srv.Close()
	c := client(srv, "alice", "sesame")
	if _, err := c.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Liked(context.Background()); err != nil {
		t.Fatal(err)
	}
	var plain []bool
	for _, call := range srv.Calls() {
		plain = append(plain, call.Plain)
	}
	if !slices.Equal(plain, []bool{false, true, true}) {
		t.Errorf("the calls sent the password: %v, want [false true true]", plain)
	}
}

// TestRefusals tells a wrong password, a server that takes no API keys,
// and an address that isn't a Subsonic server's.
func TestRefusals(t *testing.T) {
	srv := subsonictest.New("alice", "sesame")
	defer srv.Close()
	_, err := client(srv, "alice", "wrong").Check(context.Background())
	var e *Error
	if !errors.As(err, &e) || e.Code != 40 || !Refused(err) {
		t.Errorf("a wrong password: %v", err)
	}
	_, err = New(Credentials{Server: srv.URL, APIKey: "k"}, srv.Client()).Check(context.Background())
	if !errors.Is(err, ErrNoAPIKeys) || !Refused(err) {
		t.Errorf("an API key on a server that takes none: %v", err)
	}
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("<!doctype html><title>Router</title>"))
	}))
	defer web.Close()
	if _, err := New(Credentials{Server: web.URL, User: "a", Password: "b"}, nil).Check(context.Background()); !errors.Is(err, ErrNotServer) {
		t.Errorf("a web page: %v", err)
	}
}

// TestAPIKey signs in with an API key alone, without the user's name, and
// tells whose key it is.
func TestAPIKey(t *testing.T) {
	srv := subsonictest.New("alice", "sesame")
	srv.APIKey = "key-1"
	defer srv.Close()
	info, err := New(Credentials{Server: srv.URL, APIKey: "key-1"}, srv.Client()).Check(context.Background())
	if err != nil || info.User != "alice" {
		t.Fatalf("Check = %+v, %v", info, err)
	}
	if _, err := New(Credentials{Server: srv.URL, APIKey: "key-2"}, srv.Client()).Check(context.Background()); !Refused(err) {
		t.Errorf("a wrong key: %v", err)
	}
}

// TestCatalog reads the library as MixMusic shows it: IDs of the server's
// source, artists, albums with their songs, covers whose addresses carry
// no sign-in, which Authorize adds.
func TestCatalog(t *testing.T) {
	srv := subsonictest.New("alice", "sesame")
	defer srv.Close()
	c := client(srv, "alice", "sesame")
	ctx := context.Background()

	res, err := c.Search(ctx, "smoke")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Tracks) != 2 || res.Tracks[0].ID != "srv:s1" || res.Tracks[0].Source != media.SourceServer ||
		res.Tracks[0].Album == nil || res.Tracks[0].Album.ID != "srv:al1" || res.Tracks[0].Artists[0] != (media.Ref{ID: "srv:ar1", Name: "Synthetic"}) ||
		res.Tracks[0].DurationMs != 304000 || res.Tracks[0].TrackNumber != 1 {
		t.Errorf("Search tracks = %+v", res.Tracks)
	}
	if len(res.Albums) != 1 || res.Albums[0].Title != "Colorsmoke EP" || len(res.Artists) != 1 {
		t.Errorf("Search albums %+v, artists %+v", res.Albums, res.Artists)
	}

	al, err := c.Album(ctx, "al1")
	if err != nil || al.TrackCount != 2 || len(al.Tracks) != 2 || al.Year != "2007" {
		t.Fatalf("Album = %+v, %v", al, err)
	}
	if len(al.Artwork) == 0 || al.Artwork[0].Width < 600 {
		t.Fatalf("Album artwork = %+v", al.Artwork)
	}
	cover := al.Artwork[0].URL
	if signed(cover) {
		t.Errorf("the cover's address %q carries the sign-in", cover)
	}
	req, _ := http.NewRequest(http.MethodGet, cover, nil)
	if !c.Authorize(req) {
		t.Fatal("Authorize took the cover's address for another's")
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := image.Decode(resp.Body); err != nil {
		t.Errorf("the cover isn't an image: %v", err)
	}
	resp.Body.Close()
	other, _ := http.NewRequest(http.MethodGet, "https://example.org/cover.png", nil)
	if c.Authorize(other) || other.URL.RawQuery != "" {
		t.Error("Authorize signed a request of another host")
	}

	ar, err := c.Artist(ctx, "ar1")
	if err != nil || ar.Name != "Synthetic" || len(ar.Albums) != 2 {
		t.Errorf("Artist = %+v, %v", ar, err)
	}
	if _, err := c.Album(ctx, "nope"); !NotFound(err) {
		t.Errorf("an album the server hasn't: %v", err)
	}

	ps, err := c.Playlists(ctx)
	if err != nil || len(ps) != 1 || ps[0].ID != "srv:pl-Evening" || !ps[0].Mine || ps[0].TrackCount != 2 {
		t.Fatalf("Playlists = %+v, %v", ps, err)
	}
	p, err := c.Playlist(ctx, "pl-Evening")
	if err != nil || len(p.Tracks) != 2 || p.Tracks[0].ID != "srv:s2" {
		t.Errorf("Playlist = %+v, %v", p, err)
	}
	albums, err := c.Albums(ctx)
	if err != nil || len(albums) != 2 {
		t.Errorf("Albums = %d, %v", len(albums), err)
	}
	artists, err := c.Artists(ctx)
	if err != nil || len(artists) != 1 || artists[0].ID != "srv:ar1" {
		t.Errorf("Artists = %+v, %v", artists, err)
	}
	shelves, err := c.Shelves(ctx)
	if err != nil || len(shelves) != 4 || shelves[0].Key != sources.ShelfNewest || shelves[0].Items[0].Album == nil {
		t.Errorf("Shelves = %+v, %v", shelves, err)
	}
	random, err := c.Shuffle(ctx, 50)
	if err != nil || len(random) != 3 {
		t.Errorf("Shuffle = %d, %v", len(random), err)
	}
}

// TestLikes stars and unstars songs, and reads those starred, here or
// elsewhere.
func TestLikes(t *testing.T) {
	srv := subsonictest.New("alice", "sesame")
	defer srv.Close()
	c := client(srv, "alice", "sesame")
	ctx := context.Background()
	if err := c.SetLiked(ctx, "s2", true); err != nil || !srv.Starred("s2") {
		t.Fatalf("SetLiked(true): %v", err)
	}
	srv.Star("s1")
	liked, err := c.Liked(ctx)
	if err != nil || len(liked) != 2 {
		t.Fatalf("Liked = %+v, %v", liked, err)
	}
	if err := c.SetLiked(ctx, "s2", false); err != nil || srv.Starred("s2") {
		t.Errorf("SetLiked(false): %v", err)
	}
}

// TestStream plays a file of a kind the engine plays as it is, and
// another as a transcode, as a lower quality asks.
func TestStream(t *testing.T) {
	srv := subsonictest.New("alice", "sesame")
	defer srv.Close()
	c := client(srv, "alice", "sesame")
	ctx := context.Background()
	for _, tc := range []struct {
		id       string
		q        sources.Quality
		original bool
		format   string
	}{
		{"s1", sources.Original, true, "flac"},
		{"s1", sources.Low, false, "opus"},
		{"s2", sources.High, true, "mp3"},
		{"s2", sources.Medium, false, "opus"},
		{"s3", sources.Original, false, "mp3"},
	} {
		s, err := c.Stream(ctx, tc.id, tc.q)
		if err != nil {
			t.Fatal(err)
		}
		if s.Original != tc.original || s.Format != tc.format || signed(s.URL) {
			t.Errorf("Stream(%s, %d) = %+v", tc.id, tc.q, s)
		}
	}
	// An MP3 of any song, which asks the server nothing.
	before := len(srv.Calls())
	for q, kbps := range map[sources.Quality]string{sources.Original: "320", sources.High: "320", sources.Low: "128"} {
		if s := c.MP3("s1", q); s.Original || s.Format != "mp3" || signed(s.URL) ||
			!strings.Contains(s.URL, "format=mp3") || !strings.Contains(s.URL, "maxBitRate="+kbps) || strconv.Itoa(s.Bitrate) != kbps {
			t.Errorf("MP3(s1, %d) = %+v", q, s)
		}
	}
	if n := len(srv.Calls()); n != before {
		t.Errorf("an MP3's address took %d calls", n-before)
	}
	s, _ := c.Stream(ctx, "s1", sources.Original)
	if s.SampleRate != 44100 || s.BitDepth != 16 {
		t.Errorf("the file is of %d Hz and %d bits", s.SampleRate, s.BitDepth)
	}
	r, err := sources.Open(ctx, srv.Client(), s, sources.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	data, err := io.ReadAll(r)
	if err != nil || string(data[:4]) != "fLaC" || len(data) != len(srv.Songs[0].Data) {
		t.Errorf("the stream = %d bytes, %v", len(data), err)
	}
}

// TestScrobbles tells the server what starts, then the plays that counted,
// each with its time, in one call.
func TestScrobbles(t *testing.T) {
	srv := subsonictest.New("alice", "sesame")
	defer srv.Close()
	c := client(srv, "alice", "sesame")
	ctx := context.Background()
	if err := c.NowPlaying(ctx, "s1"); err != nil {
		t.Fatal(err)
	}
	at := time.UnixMilli(1700000000000)
	if err := c.Played(ctx, []sources.Play{{ID: "s1", Start: at}, {ID: "s2", Start: at.Add(time.Minute)}}); err != nil {
		t.Fatal(err)
	}
	calls := srv.Calls()
	now, played := calls[len(calls)-2], calls[len(calls)-1]
	if now.Method != "scrobble" || now.Params["submission"][0] != "false" || now.Params["id"][0] != "s1" {
		t.Errorf("now playing = %+v", now)
	}
	if !slices.Equal(played.Params["id"], []string{"s1", "s2"}) || !slices.Equal(played.Params["time"], []string{"1700000000000", "1700000060000"}) ||
		played.Params["submission"][0] != "true" {
		t.Errorf("played = %+v", played)
	}
}

// TestOlderAnswers reads the JSON older servers make of their XML: a list
// of one item as the item, IDs and numbers of the other kind.
func TestOlderAnswers(t *testing.T) {
	var out struct {
		Song list[child] `json:"song"`
	}
	in := `{"song": {"id": 42, "title": "One", "duration": "61", "track": 3}}`
	if err := json.Unmarshal([]byte(in), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Song) != 1 || out.Song[0].ID != "42" || out.Song[0].Duration != 61 || out.Song[0].Track != 3 {
		t.Errorf("read %+v", out.Song)
	}
}
