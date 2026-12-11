package app

import (
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/nowplaying"
	"github.com/fzn0x/mixmusic/internal/player"
)

// TestGlobalSkip moves within an episode by its skips, 30 seconds ahead
// and 15 back at first, from the global shortcuts Forward and Back, and
// within a song by 10 seconds; the system's controls skip as they ask
// (#647).
func TestGlobalSkip(t *testing.T) {
	a := newQuietApp(t, nil)
	p := a.GoPlayer()
	episode := song("ep", "A long talk", "A Show")
	episode.DurationMs = 3600000
	episode.Episode = &media.Episode{Show: media.Ref{Name: "A Show"}}
	p.PlayTracks([]media.Track{episode, song("b", "Second Wind", "Made Up")}, 0)
	waitPlayer(t, p, "the episode playing", func(s player.State) bool { return s.Playing })
	p.Seek(100 * time.Second)
	waitPlayer(t, p, "100 seconds in", positionNear(100*time.Second))
	a.globalCommand("player.forward")
	waitPlayer(t, p, "30 seconds ahead", positionNear(130*time.Second))
	a.globalCommand("player.back")
	waitPlayer(t, p, "15 seconds back", positionNear(115*time.Second))
	a.controlsAsked(nowplaying.Request{Command: nowplaying.Skip, By: -45 * time.Second})
	waitPlayer(t, p, "45 seconds back", positionNear(70*time.Second))
	a.controlsAsked(nowplaying.Request{Command: nowplaying.Skip, By: -2 * time.Minute})
	waitPlayer(t, p, "back to the start", positionNear(0))

	// The song is current as it starts to load, while Playing still holds
	// from the episode. Seek doesn't move a track that loads, so the skip
	// waits for the song to sound.
	p.Next()
	waitPlayer(t, p, "the song playing", func(s player.State) bool {
		cur, ok := s.Current()
		return ok && cur.Track.ID == "yt:b" && s.Playing && !s.Loading
	})
	a.globalCommand("player.forward")
	waitPlayer(t, p, "10 seconds ahead", positionNear(10*time.Second))
	found := 0
	for _, gc := range GlobalCommands {
		if gc.ID == "player.forward" || gc.ID == "player.back" {
			found++
		}
	}
	if found != 2 {
		t.Errorf("Settings › Shortcuts lists %d of Forward and Back", found)
	}
}

// positionNear reports a state whose position is want, or a little past it, as
// the quiet player plays on.
func positionNear(want time.Duration) func(player.State) bool {
	return func(s player.State) bool { return s.Position >= want && s.Position < want+2*time.Second }
}

// TestControlsSkip offers the skips of an episode to the system's
// controls, by the settings, and none for a song or a live stream.
func TestControlsSkip(t *testing.T) {
	a := newQuietApp(t, nil)
	st := a.settings.Get()
	st.PodcastSkip.Back, st.PodcastSkip.Forward = 10, 60
	episode := media.Track{ID: "yt:e1", Title: "Episode", Episode: &media.Episode{Show: media.Ref{Name: "Show"}}}
	if back, forward := controlsSkip(st, NowPlaying{Track: &episode}); back != 10*time.Second || forward != time.Minute {
		t.Errorf("an episode skips %v back and %v ahead", back, forward)
	}
	song := media.Track{ID: "yt:1", Title: "Song"}
	for _, np := range []NowPlaying{{Track: &song}, {Track: &episode, Live: true}, {}} {
		if back, forward := controlsSkip(st, np); back != 0 || forward != 0 {
			t.Errorf("%+v skips %v back and %v ahead", np, back, forward)
		}
	}
}
