package player

import (
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// moodNames name the engine's moods in the fake stream's calls.
var moodNames = map[audio.Mood]string{{}: "none", audio.Slowed: "slowed", audio.Nightcore: "nightcore"}

func (s *fakeStream) SetMood(m audio.Mood) {
	name, ok := moodNames[m]
	if !ok {
		name = "other"
	}
	s.record("set mood %s", name)
}

// inMood has the songs of the fake services play in mood m.
func inMood(m settings.Mood) func(*fakeServices) {
	return func(f *fakeServices) { f.settings.SoundMood.Mood = m }
}

// setMood sets the mood in the settings, which the player takes in, as
// the app has it do.
func (h *harness) setMood(m settings.Mood) {
	h.svc.with(func(f *fakeServices) { f.settings.SoundMood.Mood = m })
	h.p.SettingsChanged(h.svc.Settings())
}

// paced reports whether the current track plays in mood m, as the engine
// plays engine, at speed, heard.
func paced(m settings.Mood, engine audio.Mood, speed float64) func(*Player) bool {
	return func(p *Player) bool { return p.s.Mood == m && p.mood == engine && p.s.Speed == speed }
}

// TestMoodPlays plays a song in the settings' mood: the engine loads it
// in Slowed at its speed, and the state tells the mood, and the rate
// heard, which the app hears of.
func TestMoodPlays(t *testing.T) {
	h := newHarness(t, Saved{}, inMood(settings.MoodSlowed))
	h.p.PlayTracks(tracks("a", "b"), 0)
	h.wait("a playing", playing("a"))
	h.wait("a in Slowed", paced(settings.MoodSlowed, audio.Slowed, 0.85))
	if got := h.stream.lastLoad(); got != "load url:yt:a 0s true" {
		t.Errorf("loaded %q", got)
	}
	h.wait("the cue in Slowed", func(p *Player) bool { c := p.cue(0, true); return c.Mood == audio.Slowed && c.Speed == 1 })
	if s := h.p.State(); s.Shift != 0.85 || s.Tempo() != 1 {
		t.Errorf("the state's shift %v, tempo %v", s.Shift, s.Tempo())
	}
	if now := h.lastReport(); now.Speed != 0.85 {
		t.Errorf("reported a speed of %v", now.Speed)
	}
}

// TestMoodTimesTheSpeed plays the speed set on the mood's tape: the rate
// heard is both, no faster than 3×, and the engine takes the speed under
// the tape, at the track's own pitch.
func TestMoodTimesTheSpeed(t *testing.T) {
	h := newHarness(t, Saved{}, inMood(settings.MoodSlowed), atSpeedOf(2))
	h.p.PlayTracks(tracks("a"), 0)
	h.wait("a at 1.7×", paced(settings.MoodSlowed, audio.Slowed, 2*0.85))
	if got := h.stream.lastLoad(); got != "load url:yt:a 0s true speed 2" {
		t.Errorf("loaded %q", got)
	}
	h.setMood(settings.MoodNightcore)
	h.setSpeed(3)
	h.wait("a at 3×", paced(settings.MoodNightcore, audio.Nightcore, audio.MaxSpeed))
	h.wait("the engine at 2.4×", func(*Player) bool { return h.stream.has("set speed 2.4") })
}

// TestMoodChangeApplies has the track that plays take a new mood at once,
// and give it up as the mood goes Off.
func TestMoodChangeApplies(t *testing.T) {
	h := newHarness(t, Saved{})
	h.p.PlayTracks(tracks("a"), 0)
	h.wait("a playing", playing("a"))
	h.setMood(settings.MoodNightcore)
	h.wait("a in Nightcore", paced(settings.MoodNightcore, audio.Nightcore, 1.25))
	h.wait("the engine in Nightcore", func(*Player) bool { return h.stream.has("set mood nightcore") })
	h.setMood(settings.MoodOff)
	h.wait("a as it is", paced(settings.MoodOff, audio.Mood{}, 1))
	h.wait("the engine with no mood", func(*Player) bool { return h.stream.has("set mood none") })
}

// TestMoodSpares plays podcasts' episodes, and the songs a cast device
// plays, as they are: the device takes the speed set.
func TestMoodSpares(t *testing.T) {
	h := newHarness(t, Saved{}, inMood(settings.MoodNightcore), atSpeedOf(1.5))
	h.p.PlayTracks([]media.Track{episode("ep")}, 0)
	h.wait("the episode as it is", func(p *Player) bool {
		cur, ok := p.s.Current()
		return ok && cur.Track.ID == "yt:ep" && p.s.Playing && p.s.Mood == settings.MoodOff && p.mood == audio.Mood{}
	})
	h.p.PlayTracks(tracks("a"), 0)
	h.wait("a playing", playing("a"))
	h.wait("a in Nightcore", paced(settings.MoodNightcore, audio.Nightcore, 1.5*1.25))
	cast := newCastStream(h)
	h.p.SetOutput(Output{Stream: cast, Volume: 0.3})
	h.wait("a as it is on the device", paced(settings.MoodOff, audio.Mood{}, 1.5))
	h.wait("a loaded on the device", func(*Player) bool { return strings.HasSuffix(cast.lastLoad(), " true speed 1.5") })
	h.p.SetOutput(Output{})
	h.wait("a in Nightcore again", paced(settings.MoodNightcore, audio.Nightcore, 1.5*1.25))
}

// inStepServices are the fake services, which play in step with others,
// as a listening room's.
type inStepServices struct{ *fakeServices }

func (inStepServices) InStep() bool { return true }

// TestMoodInStep plays only Slowed's reverb, and no Nightcore, on a live
// stream and in a listening room, whose tracks play as they come; 8D
// plays.
func TestMoodInStep(t *testing.T) {
	for _, c := range []struct {
		name string
		h    func(setup ...func(*fakeServices)) *harness
		id   string
	}{
		{"live", func(setup ...func(*fakeServices)) *harness { return newLiveHarness(t, setup...) }, "liveRadio01"},
		{"in a room", func(setup ...func(*fakeServices)) *harness {
			return newHarnessWith(t, Saved{}, func(f *fakeServices) Services { return inStepServices{f} }, setup...)
		}, "a"},
	} {
		h := c.h(inMood(settings.MoodSlowed))
		tr := track(c.id, "A")
		if c.id != "a" {
			tr = liveTrack(c.id)
		}
		h.p.PlayTracks([]media.Track{tr}, 0)
		reverb := audio.Slowed
		reverb.Shift = 0
		h.wait(c.name+": Slowed's reverb", paced(settings.MoodSlowed, reverb, 1))
		h.setMood(settings.MoodNightcore)
		h.wait(c.name+": no Nightcore", paced(settings.MoodOff, audio.Mood{}, 1))
		h.setMood(settings.Mood8D)
		h.wait(c.name+": 8D", func(p *Player) bool { return p.s.Mood == settings.Mood8D && p.mood.Orbit.On })
	}
}

// TestAudioMood plays 8D at the settings' period and direction.
func TestAudioMood(t *testing.T) {
	m := AudioMood(settings.SoundMood{Mood: settings.Mood8D, Period: 12.5, Direction: settings.RightToLeft})
	if m.Orbit != (audio.Orbit{On: true, Period: 12500 * time.Millisecond, Reverse: true}) || m.Reverb != audio.EightD.Reverb || m.Shift != 0 {
		t.Errorf("8D plays as %+v", m)
	}
	if m := AudioMood(settings.SoundMood{Mood: settings.MoodOff}); m != (audio.Mood{}) {
		t.Errorf("Off plays as %+v", m)
	}
}

// TestMoodFollows arms the next song to follow in the settings' mood.
func TestMoodFollows(t *testing.T) {
	h := newHarness(t, Saved{}, inMood(settings.MoodSlowed))
	h.p.PlayTracks(tracks("a", "b"), 0)
	h.wait("a playing", playing("a"))
	h.wait("b to follow in Slowed", func(p *Player) bool {
		next, ok := p.s.UpNext()
		return ok && p.nextMood(next.Track) == audio.Slowed
	})
}
