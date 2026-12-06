package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/spotify"
)

// saveTracks are tracks of every service, as the queue holds them: two
// songs of YouTube Music, a file on this computer, and a Spotify track,
// which no matcher finds there.
var saveTracks = []media.Track{
	{ID: "yt:v1", Source: media.SourceYouTube, Title: "Paper Lanterns"},
	{ID: "file:/music/slow-ferry.flac", Source: media.SourceFile, Title: "Slow Ferry"},
	{ID: "sp:s1", Source: media.SourceSpotify, Title: "Tin Roof Rain"},
	{ID: "yt:v2", Source: media.SourceYouTube, Title: "Lighthouse Keeper"},
}

// TestSaveToNewYouTubePlaylist makes a playlist on YouTube Music of the
// tracks it can hold, and tells why the others stayed out.
func TestSaveToNewYouTubePlaylist(t *testing.T) {
	a, f := signedInYouTube(t, func(string) (int, any) { return http.StatusOK, map[string]any{"playlistId": "PLnew"} })
	var finding []string
	saved, err := (&Collection{a: a}).SaveToNewYouTubePlaylist(context.Background(), " Queue, 13 November ", saveTracks,
		SaveOptions{Finding: func(done, of int) { finding = append(finding, fmt.Sprint(done, "/", of)) }})
	if err != nil {
		t.Fatal(err)
	}
	p := saved.Playlist
	if p.ID != "yt:PLnew" || p.Title != "Queue, 13 November" || p.TrackCount != 2 || p.Privacy != media.Private || !p.Mine {
		t.Errorf("made %+v", p)
	}
	if saved.Asked != 4 || saved.Added != 2 || saved.Files != 1 || saved.NotFound != 1 || len(saved.Held) != 0 {
		t.Errorf("saved %+v", saved)
	}
	if !slices.Equal(finding, []string{"1/1"}) {
		t.Errorf("told %q of the finding", finding)
	}
	asks := f.asked()
	if ids, _ := asks[0].body["videoIds"].([]any); len(asks) != 1 || len(ids) != 2 || ids[0] != "v1" || ids[1] != "v2" {
		t.Errorf("asked %+v", asks)
	}

	// Unlisted, to share it.
	if saved, err := (&Collection{a: a}).SaveToNewYouTubePlaylist(context.Background(), "Shared", saveTracks[:1], SaveOptions{Privacy: media.Unlisted}); err != nil ||
		saved.Playlist.Privacy != media.Unlisted || f.asked()[1].body["privacyStatus"] != "UNLISTED" {
		t.Errorf("unlisted: %+v, %v", saved.Playlist, err)
	}
	// Nothing it can hold makes nothing.
	if _, err := (&Collection{a: a}).SaveToNewYouTubePlaylist(context.Background(), "Files", saveTracks[1:3], SaveOptions{}); err == nil || len(f.asked()) != 2 {
		t.Errorf("of files and a track not found: %v", err)
	}
}

// TestSaveToYouTubePlaylist leaves out of a playlist of the user's the
// tracks it holds, which it reads first, and adds the rest.
func TestSaveToYouTubePlaylist(t *testing.T) {
	page, addTo := recordedYouTube(t, "playlist-collaborator"), recordedYouTube(t, "add-to-playlist")
	a, f := signedInYouTube(t, func(endpoint string) (int, any) {
		switch endpoint {
		case "playlist/get_add_to_playlist":
			return http.StatusOK, addTo
		case "browse/edit_playlist":
			return http.StatusOK, map[string]any{"status": "STATUS_SUCCEEDED"}
		}
		return http.StatusOK, page
	})
	ctx := context.Background()
	p, err := a.playlist(ctx, "yt:PLtestCollab01")
	if err != nil || len(p.Tracks) == 0 {
		t.Fatalf("the playlist: %+v, %v", p, err)
	}
	held := p.Tracks[0]
	fresh := media.Track{ID: "yt:vNew", Source: media.SourceYouTube, Title: "Gulls at Dawn"}
	saved, err := (&Collection{a: a}).SaveToYouTubePlaylist(ctx, "yt:PLtestCollab01", []media.Track{held, fresh}, SaveOptions{})
	if err != nil || saved.Added != 1 || len(saved.Held) != 1 || saved.Held[0].ID != held.ID {
		t.Fatalf("saved %+v, %v", saved, err)
	}
	var edits []any
	for _, ask := range f.asked() {
		if ask.endpoint == "browse/edit_playlist" {
			edits = append(edits, ask.body["actions"])
		}
	}
	if len(edits) != 1 || !strings.Contains(fmt.Sprint(edits[0]), "vNew") || strings.Contains(fmt.Sprint(edits[0]), strings.TrimPrefix(held.ID, "yt:")) {
		t.Errorf("edits %v", edits)
	}
}

// spotifySaves is a fake Spotify that makes playlists, holds the playlist
// p1 with the track t1, takes adds, and records the requests.
func spotifySaves(t *testing.T) (*App, func() []string) {
	t.Helper()
	var (
		mu  sync.Mutex
		got []string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		var body struct {
			URIs []string `json:"uris"`
		}
		json.Unmarshal(data, &body)
		mu.Lock()
		got = append(got, strings.TrimSpace(r.Method+" "+r.URL.Path+" "+strings.Join(body.URIs, " ")))
		mu.Unlock()
		switch {
		case r.URL.Path == "/me" && r.Method == http.MethodGet:
			fmt.Fprint(w, `{"id": "u1", "display_name": "Ada"}`)
		case r.URL.Path == "/me/playlists" && r.Method == http.MethodPost:
			fmt.Fprint(w, `{"id": "pNew", "external_urls": {"spotify": "https://open.spotify.com/playlist/pNew"}}`)
		case r.URL.Path == "/playlists/p1" && r.Method == http.MethodGet:
			fmt.Fprint(w, `{"id": "p1", "name": "Road trip", "owner": {"id": "u1"}, "items": {"total": 1, "items": [{"item":
				{"id": "t1", "type": "track", "name": "Paper Lanterns", "duration_ms": 1000, "artists": [{"id": "a1", "name": "Ola Brine"}]}}]}}`)
		default:
			fmt.Fprint(w, `{"snapshot_id": "s1"}`)
		}
	}))
	t.Cleanup(srv.Close)
	client := spotify.NewClient(spotify.NewAuth("client"))
	client.BaseURL = srv.URL
	client.SetToken(spotify.Token{AccessToken: "ACCESS", Expiry: time.Now().Add(time.Hour)})
	return &App{spotify: client}, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(got)
	}
}

// TestSaveToSpotify makes a private playlist on Spotify of the Spotify
// tracks alone, and adds to one of the user's those it doesn't hold.
func TestSaveToSpotify(t *testing.T) {
	a, got := spotifySaves(t)
	c := &Collection{a: a}
	ctx := context.Background()
	tracks := []media.Track{
		{ID: "sp:t1", Source: media.SourceSpotify, Title: "Paper Lanterns"},
		{ID: "yt:v1", Source: media.SourceYouTube, Title: "Slow Ferry"},
		{ID: "file:/music/a.flac", Source: media.SourceFile, Title: "Tin Roof Rain"},
		{ID: "sp:t2", Source: media.SourceSpotify, Title: "Gulls at Dawn"},
	}
	saved, err := c.SaveToNewSpotifyPlaylist(ctx, "Queue, 13 November", tracks, SaveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if p := saved.Playlist; p.ID != "sp:pNew" || p.URL != "https://open.spotify.com/playlist/pNew" || p.TrackCount != 2 || p.Privacy != media.Private {
		t.Errorf("made %+v", p)
	}
	if saved.Asked != 4 || saved.Added != 2 || saved.Others != 1 || saved.Files != 1 {
		t.Errorf("saved %+v", saved)
	}
	if want := []string{"POST /me/playlists", "POST /playlists/pNew/items spotify:track:t1 spotify:track:t2"}; !slices.Equal(got(), want) {
		t.Errorf("asked %q, want %q", got(), want)
	}

	before := len(got())
	saved, err = c.SaveToSpotifyPlaylist(ctx, "sp:p1", tracks, SaveOptions{})
	if err != nil || saved.Added != 1 || len(saved.Held) != 1 || saved.Held[0].ID != "sp:t1" {
		t.Fatalf("saved %+v, %v", saved, err)
	}
	if asked := got()[before:]; asked[len(asked)-1] != "POST /playlists/p1/items spotify:track:t2" {
		t.Errorf("asked %q", asked)
	}
	before = len(got())
	if saved, err := c.SaveToSpotifyPlaylist(ctx, "sp:p1", tracks, SaveOptions{Anyway: true}); err != nil || saved.Added != 2 ||
		!slices.Equal(got()[before:], []string{"POST /playlists/p1/items spotify:track:t1 spotify:track:t2"}) {
		t.Errorf("anyway: %+v, %v, asked %q", saved, err, got()[before:])
	}

	// Of no Spotify track, no playlist is made.
	if _, err := c.SaveToNewSpotifyPlaylist(ctx, "Files", tracks[1:3], SaveOptions{}); !errors.Is(err, errSpotifyOnly) {
		t.Errorf("of no Spotify track: %v", err)
	}
}
