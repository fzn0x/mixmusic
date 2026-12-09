package settings

import "testing"

// TestPlaysExclusive takes the output device to itself only while
// Exclusive mode is on and a device is chosen, where the system can: not
// on the system's default device, and not at first.
func TestPlaysExclusive(t *testing.T) {
	s := Default()
	if s.ExclusiveMode || s.PlaysExclusive() {
		t.Fatal("a new install plays exclusively")
	}
	s.ExclusiveMode = true
	if s.PlaysExclusive() {
		t.Error("exclusive on the system's default device")
	}
	s.OutputDevice = OutputDevice{ID: "{0.0.0.00000000}.{dac}", Name: "USB DAC"}
	if s.PlaysExclusive() != ExclusiveModes {
		t.Errorf("on a device chosen, plays exclusively %v, where the system can %v", s.PlaysExclusive(), ExclusiveModes)
	}
}

// TestSetAside sets aside every setting that changes the samples while
// the player plays exclusively, and keeps the others, and the settings
// themselves; it leaves settings that don't play exclusively as they are.
func TestSetAside(t *testing.T) {
	s := Default()
	p := &s.Playback
	p.SetCrossfade(6.5)
	p.Automix, p.Normalize, p.Loudness = true, true, true
	p.SongSpeed, p.PodcastSpeed = 1.25, 1.5
	p.Pitch, p.KeepPitch = 3, false
	p.SkipSilence = true
	p.SoundMood.Mood = Mood8D
	p.Surround, p.Volume = true, 0.4
	q := &p.Equalizer
	q.Enabled, q.Effects, q.Balance, q.Mono, q.Crossfeed, q.Width = true, true, 20, true, 30, 140
	q.Headphones = Headphones{ID: "oratory1990/over-ear/HD 650", Name: "HD 650"}
	q.Reverb.On, q.Echo.On = true, true
	s.ExclusiveMode = true
	if got := s.SetAside(); got.Crossfade != 6 || !got.Equalizer.Enabled {
		t.Fatalf("on the system's default device, set aside: %+v", got.Playback)
	}
	s.OutputDevice = OutputDevice{ID: "dac", Name: "USB DAC"}
	got := s.SetAside()
	if !ExclusiveModes {
		if got.Crossfade != 6 {
			t.Errorf("where the system can't play exclusively, set aside: %+v", got.Playback)
		}
		return
	}
	g, e := got.Playback, got.Equalizer
	if g.Crossfade != 0 || g.Fade() != 0 || g.Automix || g.SkipSilence || g.Normalize || g.Loudness || g.SongSpeed != 1 || g.PodcastSpeed != 1 || g.Pitch != 0 || !g.KeepPitch ||
		g.SoundMood.Mood != MoodOff || e.Enabled || e.Effects || e.Balance != 0 || e.Mono || e.Crossfeed != 0 ||
		e.Width != 100 || e.Headphones.ID != "" || e.Reverb.On || e.Echo.On {
		t.Errorf("set aside: %+v", g)
	}
	if !g.Surround || g.Volume != 0.4 || g.OutputDevice.ID != "dac" {
		t.Errorf("set aside what doesn't change the samples: %+v", g)
	}
	if s.Crossfade != 6 || s.Pitch != 3 || s.KeepPitch || !s.SkipSilence || !s.Equalizer.Enabled || s.Equalizer.Headphones.ID == "" {
		t.Errorf("the settings themselves changed: %+v", s.Playback)
	}
}
