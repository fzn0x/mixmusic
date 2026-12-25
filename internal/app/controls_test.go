package app

import (
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/nowplaying"
)

func TestControlsInfo(t *testing.T) {
	at := time.Unix(1000, 0)
	np := NowPlaying{
		Track: &media.Track{
			ID:         "yt:1",
			Title:      "Song",
			Artists:    []media.Ref{{Name: "Ann"}, {Name: "Bo"}},
			Album:      &media.Ref{Name: "Album"},
			DurationMs: 180000,
			Artwork:    []media.Image{{URL: "https://i/60", Width: 60}, {URL: "https://i/544", Width: 544}},
		},
		Playing:    true,
		PositionMs: 5000,
		Volume:     0.4,
	}
	info := controlsInfo(np, at)
	if info.ID != "yt:1" || info.Title != "Song" || info.Album != "Album" || len(info.Artists) != 2 || info.Artists[1] != "Bo" {
		t.Errorf("the track: %+v", info)
	}
	if info.Artwork != "https://i/544" {
		t.Errorf("artwork %q", info.Artwork)
	}
	if info.Duration != 180*time.Second || info.Position != 5*time.Second || !info.At.Equal(at) || !info.Playing || info.Volume != 0.4 {
		t.Errorf("the playback: %+v", info)
	}
	// The player's duration, once it knows it, over the catalog's.
	np.DurationMs = 181500
	if info := controlsInfo(np, at); info.Duration != 181500*time.Millisecond {
		t.Errorf("duration %v", info.Duration)
	}
	// A track that waits for the network, which a phone stays in the
	// foreground for, doesn't play.
	np.Playing, np.Waiting = false, true
	if info := controlsInfo(np, at); info.Playing || !info.Waiting {
		t.Errorf("a track that waits for the network: %+v", info)
	}
	np.Playing, np.Waiting = true, false
	np.Track.Album = nil
	if info := controlsInfo(np, at); info.Album != "" {
		t.Errorf("album %q", info.Album)
	}
	// A live stream has no length, whatever the catalog says: the controls
	// have no seeking.
	np.DurationMs, np.Live, np.PositionMs = 0, true, 3_600_000
	if info := controlsInfo(np, at); info.Duration != 0 || info.Position != time.Hour {
		t.Errorf("a live stream of %v, at %v", info.Duration, info.Position)
	}
}

// TestControlsShowWhatWaits shows a track that waits for the network in a
// phone's controls before the engine ever had one, and as it then loads,
// as they keep MixMusic running in the background (#1590), but not one a
// Spotify device then plays. A computer's show the engine's track alone.
func TestControlsShowWhatWaits(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	track := &media.Track{ID: "yt:1", Title: "Song"}
	waiting, loading, playing := NowPlaying{Track: track, Waiting: true}, NowPlaying{Track: track, Loading: true}, NowPlaying{Track: track, Playing: true}
	for _, onPhone = range []bool{true, false} {
		var c controls
		for _, step := range []struct {
			what   string
			np     NowPlaying
			native bool
			phone  bool
			pc     bool
		}{
			{"loading", loading, false, false, false},
			{"waiting", waiting, false, true, false},
			{"loading after it waited", loading, false, true, false},
			{"on a Spotify device", playing, false, false, false},
			{"loading the next", loading, false, false, false},
			{"on the engine", playing, true, true, true},
		} {
			c.native = step.native
			c.take(step.np, time.Now())
			want := step.pc
			if onPhone {
				want = step.phone
			}
			if got := c.shown() != nil; got != want {
				t.Errorf("on a phone: %v, %s: shown %v", onPhone, step.what, got)
			}
		}
	}
}

func TestControlCommands(t *testing.T) {
	// Raise, Seek and SetVolume have a case of their own.
	for _, c := range []nowplaying.Command{nowplaying.Play, nowplaying.Pause, nowplaying.Toggle, nowplaying.Next, nowplaying.Previous} {
		if _, ok := controlCommands[c]; !ok {
			t.Errorf("no player command for %v", c)
		}
	}
}
