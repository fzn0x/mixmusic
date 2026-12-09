package app

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/scrobble"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// nowPlayingAPI counts the now-playing updates it hears.
type nowPlayingAPI struct {
	mu  sync.Mutex
	now int
}

func (f *nowPlayingAPI) NowPlaying(context.Context, string, scrobble.Track) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.now++
	return nil
}

func (f *nowPlayingAPI) Scrobble(context.Context, string, []scrobble.Play) error { return nil }

func (f *nowPlayingAPI) heard() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now
}

// TestLastfmNowPlayingSwitch sends the now-playing update while Show what
// plays now on Last.fm is on, and none while it is off, with Scrobble to
// Last.fm on (#682).
func TestLastfmNowPlayingSwitch(t *testing.T) {
	song := &media.Track{ID: "yt:s", Source: media.SourceYouTube, Title: "Song", Artists: []media.Ref{{Name: "Ann"}}, DurationMs: 180000}
	for _, on := range []bool{true, false} {
		up := true
		api := &nowPlayingAPI{}
		a := connectedLastfm(t, api, &up)
		a.settings = testSettings(t, func(s *settings.Settings) { s.Scrobbling, s.LastfmNowPlaying = true, on })
		a.scrobble(NowPlaying{Track: song, Playing: true})
		if on {
			eventually(t, "the song announced", func() bool { return api.heard() == 1 })
			continue
		}
		time.Sleep(50 * time.Millisecond)
		if n := api.heard(); n != 0 {
			t.Errorf("off: %d updates", n)
		}
	}
}
