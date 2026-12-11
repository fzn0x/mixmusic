package app

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/fzn0x/mixmusic/internal/spotify"
)

// TestEditPlaylistDetailsOnYouTube sends a rename and a description to
// YouTube Music as the actions of one edit.
func TestEditPlaylistDetailsOnYouTube(t *testing.T) {
	a, f := signedInYouTube(t, func(endpoint string) (int, any) {
		return http.StatusOK, signedInAnswer(map[string]any{"status": "STATUS_SUCCEEDED"})
	})
	c := &Collection{a: a}
	name, about := "Night walk", "Slow songs"
	if err := c.EditPlaylistDetails(context.Background(), "yt:PLmine", &name, &about); err != nil {
		t.Fatal(err)
	}
	got := editActions(f)
	if len(got) != 2 || got[0] != "ACTION_SET_PLAYLIST_NAME" || got[1] != "ACTION_SET_PLAYLIST_DESCRIPTION" {
		t.Errorf("YouTube was asked %v", got)
	}
	for _, id := range []string{"mx:1"} {
		if err := c.EditPlaylistDetails(context.Background(), id, &name, nil); err == nil {
			t.Errorf("%s was sent to YouTube Music", id)
		}
	}
}

// TestEditPlaylistDetailsOnSpotify renames a Spotify playlist and deletes
// one by unfollowing it; signed out, or of a mix, nothing is asked.
func TestEditPlaylistDetailsOnSpotify(t *testing.T) {
	a, got := signedInSpotify(t, http.StatusOK)
	c := &Collection{a: a}
	ctx := context.Background()
	name, about := "Night walk", ""
	if err := c.EditPlaylistDetails(ctx, "sp:p1", &name, &about); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteSpotifyPlaylist(ctx, "sp:p1"); err != nil {
		t.Fatal(err)
	}
	asked := got()
	if len(asked) != 2 || asked[0].method+" "+asked[0].path != "PUT /playlists/p1" || asked[0].body["name"] != "Night walk" || asked[0].body["description"] != "" {
		t.Fatalf("asked %+v", asked)
	}
	if asked[1].method != http.MethodDelete || asked[1].path != "/me/library" {
		t.Errorf("the delete asked %s %s", asked[1].method, asked[1].path)
	}
	if err := c.DeleteSpotifyPlaylist(ctx, "yt:PLmine"); !errors.Is(err, errNotSpotify) {
		t.Errorf("a playlist of YouTube Music: %v", err)
	}
	if err := c.EditPlaylistDetails(ctx, "mx:1", &name, nil); !errors.Is(err, errNoDetails) {
		t.Errorf("a mix: %v", err)
	}
	signedOut := &Collection{a: &App{spotify: spotify.NewClient(spotify.NewAuth("client")), youtube: a.youtube}}
	if err := signedOut.EditPlaylistDetails(ctx, "sp:p1", &name, nil); !errors.Is(err, errSignInToCollaborate) {
		t.Errorf("signed out: %v", err)
	}
	if err := signedOut.DeleteSpotifyPlaylist(ctx, "sp:p1"); !errors.Is(err, errSignInToCollaborate) {
		t.Errorf("signed out: %v", err)
	}
	if n := len(got()); n != 2 {
		t.Errorf("asked Spotify %d times more", n-2)
	}
}
