package app

import (
	"context"
	"net/http"
	"testing"

	"github.com/fzn0x/mixmusic/internal/settings"
)

// TestServicesOff asks a service that's off nothing (#951): search, its
// suggestions and Home leave YouTube Music out, and Spotify acts signed
// out, while both keep their sign-ins for when they're on again.
func TestServicesOff(t *testing.T) {
	var yt, sp requestLog
	a := dislikeApp(t, func(w http.ResponseWriter, r *http.Request) {
		yt.note(r)
		w.Write([]byte(`{"responseContext":{}}`))
	}, func(w http.ResponseWriter, r *http.Request) {
		sp.note(r)
		w.Write([]byte(`{}`))
	})
	off := func(spotify, youtube bool) {
		t.Helper()
		if err := a.settings.Update(func(s *settings.Settings) error {
			s.SpotifyOn, s.YouTubeMusicOn = !spotify, !youtube
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		// As apply does.
		a.spotify.SetOff(spotify)
		a.youtube.SetOff(youtube)
	}
	c := &Catalog{a}
	ctx := context.Background()

	off(true, true)
	res, err := c.search(ctx, "song")
	if err != nil || res.SpotifySignedIn {
		t.Errorf("both off, search = %+v, %v", res, err)
	}
	if s, err := c.Suggestions(ctx, "son"); err != nil || len(s.Searches)+len(s.Items) != 0 {
		t.Errorf("both off, suggestions = %+v, %v", s, err)
	}
	if shelves, err := c.YouTubeHome(ctx); err != nil || len(shelves) != 0 {
		t.Errorf("both off, YouTube Music's home = %v, %v", shelves, err)
	}
	if shelves, err := c.SpotifyHome(ctx); err != nil || len(shelves) != 0 {
		t.Errorf("both off, Spotify's home = %v, %v", shelves, err)
	}
	if r, err := c.SearchYouTube(ctx, "song"); err != nil || len(r.Videos) != 0 {
		t.Errorf("both off, YouTube's search = %+v, %v", r, err)
	}
	if got := yt.take(); len(got) != 0 {
		t.Errorf("YouTube Music, off, was asked %q", got)
	}
	if got := sp.take(); len(got) != 0 {
		t.Errorf("Spotify, off, was asked %q", got)
	}
	if a.settings.Get().SpotifyPlays() != settings.SpotifyPlaybackMatch {
		t.Error("Spotify, off, plays otherwise than from YouTube Music")
	}

	off(false, false)
	if !a.spotify.SignedIn() || !a.youtube.SignedIn() {
		t.Error("on again, a sign-in is gone")
	}
	if res, _ := c.search(ctx, "song"); !res.SpotifySignedIn {
		t.Error("on again, Spotify isn't searched")
	}
	if got := yt.take(); len(got) == 0 {
		t.Error("on again, YouTube Music isn't searched")
	}
}
