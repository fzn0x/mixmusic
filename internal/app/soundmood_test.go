package app

import (
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/nowplaying"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// TestControlsRateInMood keeps the rate the system's controls ask over the
// shift of the mood that plays as the songs' speed: 1.7× heard in Slowed +
// reverb is a speed of 2.
func TestControlsRateInMood(t *testing.T) {
	a := newQuietApp(t, nil)
	st := a.settings.Get()
	st.SoundMood.Mood = settings.MoodSlowed
	if err := a.settings.Set(st); err != nil {
		t.Fatal(err)
	}
	p := a.GoPlayer()
	song := media.Track{ID: "yt:a", Source: media.SourceYouTube, Title: "A"}
	p.PlayTracks([]media.Track{song}, 0)
	waitPlayer(t, p, "A in Slowed", func(s player.State) bool { return trackPlays("yt:a")(s) && s.Shift == 0.85 })
	a.controls.np = NowPlaying{Track: &song, Playing: true, Speed: 0.85}
	a.controlsAsked(nowplaying.Request{Command: nowplaying.SetRate, Rate: 1.7})
	if got := a.settings.Get().SongSpeed; got != 2 {
		t.Errorf("a rate of 1.7 in Slowed keeps the speed %v, want 2", got)
	}
}

// TestInStep plays in step with others while this computer hosts a room
// or follows one's host.
func TestInStep(t *testing.T) {
	a := newQuietApp(t, nil)
	svc := playerServices{a}
	if svc.InStep() {
		t.Error("in step with no room")
	}
	a.room.following.Store(true)
	defer a.room.following.Store(false)
	if !svc.InStep() {
		t.Error("not in step while following a host")
	}
}
