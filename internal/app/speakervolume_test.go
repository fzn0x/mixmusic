package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/spotify"
)

// onSpeaker are services whose tracks play on Spotify Connect.
type onSpeaker struct{ offlineServices }

func (onSpeaker) Prepare(_ context.Context, t media.Track) (player.Source, error) {
	return player.Source{Mode: player.ModeConnect, Track: t}, nil
}

// TestSpeakerAtFirst sets a Spotify Connect speaker from a phone at full
// volume no louder than a computer sets it at first, 80%, until the user
// sets the volume; a computer at full volume sets it to 100% (#1811).
func TestSpeakerAtFirst(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, c := range []struct {
		phone bool
		want  string
	}{{true, "80"}, {false, "100"}} {
		onPhone = c.phone
		asked := make(chan string, 16)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/me/player/volume" {
				asked <- r.URL.Query().Get("volume_percent")
			}
			w.WriteHeader(http.StatusNoContent)
		}))
		defer srv.Close()
		a := newQuietApp(t, nil)
		a.spotify.BaseURL = srv.URL
		a.spotify.SetToken(spotify.Token{AccessToken: "ACCESS", Expiry: time.Now().Add(time.Hour)})
		st := a.settings.Get()
		st.Volume = 1
		if err := a.settings.Set(st); err != nil {
			t.Fatal(err)
		}
		stream := &quietStream{}
		p := player.New(onSpeaker{offlineServices{playerServices{a}}}, stream, connectDevice{a}, player.Saved{})
		stream.p.Store(p)
		t.Cleanup(func() { p.Close(); p.Flush() })
		a.speakerAtFirst(p)
		p.PlayTracks([]media.Track{{ID: "sp:t1", Source: media.SourceSpotify, Title: "Song", DurationMs: 200000}}, 0)
		waitPlayer(t, p, "the speaker playing", func(s player.State) bool { return s.Playing })
		next := func(what, want string) {
			t.Helper()
			for {
				select {
				case got := <-asked:
					if got == "0" && want != "0" {
						continue
					}
					if got != want {
						t.Errorf("on a phone %v, %s: the speaker was set to %s%%, want %s%%", c.phone, what, got, want)
					}
					return
				case <-time.After(5 * time.Second):
					t.Fatalf("on a phone %v, %s: the speaker's volume wasn't set", c.phone, what)
				}
			}
		}
		p.ToggleMute()
		next("muted", "0")
		p.ToggleMute()
		next("heard again", c.want)
		p.SetVolume(1)
		next("set by the user", "100")
	}
}
