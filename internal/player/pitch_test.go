package player

import (
	"math"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// atPitch has the songs of the fake services play n semitones up, keeping
// their pitch at any speed when keep.
func atPitch(n float64, keep bool) func(*fakeServices) {
	return func(f *fakeServices) { f.settings.Pitch, f.settings.KeepPitch = n, keep }
}

// setPitch sets the songs' pitch in the settings, which the player takes
// in, as the app has it do.
func (h *harness) setPitch(n float64, keep bool) {
	h.svc.with(atPitch(n, keep))
	h.p.SettingsChanged(h.svc.Settings())
}

// pitchedAt reports whether the current track plays as the engine plays
// key, its pitch alone, at speed, heard, the state telling n semitones,
// following the speed when follows.
func pitchedAt(key, speed, n float64, follows bool) func(*Player) bool {
	return func(p *Player) bool {
		return math.Abs(p.mood.Pitch-key) < 1e-12 && p.mood.Shift == 0 && p.s.Speed == speed &&
			p.s.Pitch == n && p.s.PitchFollows == follows && p.s.Mood == settings.MoodOff
	}
}

// TestPitchPlays plays a song at the settings' pitch, at its speed: the
// engine loads it at the pitch, at the speed set, the state tells both,
// and a pitch set while it plays applies at once.
func TestPitchPlays(t *testing.T) {
	h := newHarness(t, Saved{}, atPitch(2, true), atSpeedOf(1.5))
	h.p.PlayTracks(tracks("a", "b"), 0)
	h.wait("a playing", playing("a"))
	h.wait("a 2 semitones up", pitchedAt(semitoneRatio(2), 1.5, 2, false))
	if got := h.stream.lastLoad(); got != "load url:yt:a 0s true speed 1.5" {
		t.Errorf("loaded %q", got)
	}
	h.wait("the cue at the pitch", func(p *Player) bool {
		c := p.cue(0, true)
		return c.Mood.Pitch == semitoneRatio(2) && c.Speed == 1.5
	})
	h.wait("b to follow at the pitch", func(p *Player) bool {
		next, ok := p.s.UpNext()
		return ok && p.nextMood(next.Track).Pitch == semitoneRatio(2)
	})
	h.setPitch(-7, true)
	h.wait("a 7 semitones down", pitchedAt(semitoneRatio(-7), 1.5, -7, false))
	h.wait("the engine told", func(*Player) bool { return h.stream.count("set mood other") >= 1 })
	h.setPitch(0, true)
	h.wait("a at its own pitch", pitchedAt(0, 1.5, 0, false))
	h.wait("the engine at no pitch", func(*Player) bool { return h.stream.has("set mood none") })
}

// TestPitchFollowsTheSpeed plays a song's speed on its pitch too while
// Keep the pitch is off, the pitch set on that: the engine plays the
// speed set, the tape the speed and the pitch.
func TestPitchFollowsTheSpeed(t *testing.T) {
	h := newHarness(t, Saved{}, atPitch(0, false), atSpeedOf(0.8))
	h.p.PlayTracks(tracks("a"), 0)
	h.wait("a at 0.8× and lower", pitchedAt(0.8, 0.8, 0, true))
	if got := h.stream.lastLoad(); got != "load url:yt:a 0s true speed 0.8" {
		t.Errorf("loaded %q", got)
	}
	h.setPitch(3, false)
	h.wait("3 semitones on 0.8×", pitchedAt(0.8*semitoneRatio(3), 0.8, 3, true))
	h.setSpeed(1.25)
	h.wait("3 semitones on 1.25×", pitchedAt(1.25*semitoneRatio(3), 1.25, 3, true))
	if s := h.p.State(); math.Abs(s.PitchHeard()-(3+12*math.Log2(1.25))) > 0.01 {
		t.Errorf("heard %v semitones up", s.PitchHeard())
	}
	h.setPitch(3, true)
	h.wait("3 semitones, kept at 1.25×", pitchedAt(semitoneRatio(3), 1.25, 3, false))
}

// TestPitchSpares plays podcasts' episodes at their own pitch, as the
// songs a cast device plays, and a sound mood's pitch in place of the one
// set.
func TestPitchSpares(t *testing.T) {
	h := newHarness(t, Saved{}, atPitch(5, false), atSpeedOf(1.5))
	h.p.PlayTracks([]media.Track{episode("ep")}, 0)
	h.wait("the episode as it is", func(p *Player) bool {
		cur, ok := p.s.Current()
		return ok && cur.Track.ID == "yt:ep" && p.s.Playing && p.mood == audio.Mood{} && p.s.Pitch == 0 && !p.s.PitchFollows
	})
	h.p.PlayTracks(tracks("a"), 0)
	h.wait("a 5 semitones up on 1.5×", pitchedAt(1.5*semitoneRatio(5), 1.5, 5, true))
	cast := newCastStream(h)
	h.p.SetOutput(Output{Stream: cast, Volume: 0.3})
	h.wait("a as it is on the device", func(p *Player) bool { return p.mood == audio.Mood{} && p.s.Pitch == 0 && p.s.Speed == 1.5 })
	h.wait("a loaded on the device", func(*Player) bool { return strings.HasSuffix(cast.lastLoad(), " true speed 1.5") })
	h.p.SetOutput(Output{})
	h.wait("a at its pitch again", pitchedAt(1.5*semitoneRatio(5), 1.5, 5, true))
	h.setMood(settings.MoodSlowed)
	h.wait("a in Slowed, at its pitch", func(p *Player) bool {
		return p.mood == audio.Slowed && p.s.Pitch == 0 && !p.s.PitchFollows && p.s.Mood == settings.MoodSlowed
	})
	if s := h.p.State(); math.Abs(s.PitchHeard()-12*math.Log2(0.85)) > 0.01 {
		t.Errorf("in Slowed, heard %v semitones up", s.PitchHeard())
	}
}

// TestPitchLive plays a live stream at the pitch set, at its own speed:
// its speed, held at 1, moves nothing of it.
func TestPitchLive(t *testing.T) {
	h := newLiveHarness(t, atPitch(-3, false), atSpeedOf(2))
	h.p.PlayTracks([]media.Track{liveTrack("liveRadio01")}, 0)
	h.wait("the live stream 3 semitones down", pitchedAt(semitoneRatio(-3), 1, -3, false))
}
