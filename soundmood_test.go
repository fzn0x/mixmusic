package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// playInMood plays the test tracks, unless they play, in the sound mood m, the songs' speed
// set to speed, as the settings keep them, and waits for the player to
// take them: the rate heard is heard.
func playInMood(t *testing.T, s *shell, m settings.Mood, speed, heard float64) {
	t.Helper()
	s.setPref(func(st *settings.Settings) { st.SoundMood.Mood, st.SongSpeed = m, speed })
	s.save()
	if !s.p.State().Playing {
		s.p.PlayTracks(testTracks, 0)
		s.settle(t, func(st player.State) bool { return st.Playing })
	}
	// The test's player services have the default settings: the player
	// takes these in as the app has it do.
	s.p.SettingsChanged(s.svc.Preferences.Get())
	s.settle(t, func(st player.State) bool { return st.Playing && st.Mood == m && st.Speed == heard })
}

// TestSoundMoodSettings chooses the sound mood in Settings › Playback, and
// while it's 8D, how long a turn takes and which way it turns.
func TestSoundMoodSettings(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 4000)
	show(s, tt, "/settings/playback")
	for _, want := range []string{"Slowed + reverb", "Nightcore", "8D", "Songs play as they are.", "Faster and higher: 1.25×, 3.86 semitones up."} {
		if !tt.HasText(want) {
			t.Errorf("the settings don't say %q", want)
		}
	}
	if tt.HasText("8D period") {
		t.Error("8D's period shows while it isn't chosen")
	}
	click(t, s, tt, "Nightcore")
	if got := s.svc.Preferences.Get().SoundMood.Mood; got != settings.MoodNightcore {
		t.Errorf("Nightcore keeps the mood %q", got)
	}
	click(t, s, tt, "8D")
	if !tt.HasText("8D period") || !tt.HasText("One turn every 8 s.") {
		t.Fatalf("with 8D chosen, the settings show %q", tt.Texts())
	}
	click(t, s, tt, "right to left")
	if got := s.svc.Preferences.Get().SoundMood; got.Mood != settings.Mood8D || got.Direction != settings.RightToLeft {
		t.Errorf("right to left keeps %+v", got)
	}
	s.setPref(func(st *settings.Settings) { st.SoundMood.Period = 12.5 })
	s.save()
	tt.Frame()
	if !tt.HasText("One turn every 12.5 s.") {
		t.Errorf("at 12.5 s, the row shows %q", tt.Texts())
	}
}

// TestPlayerBarMood names the mood that plays after the artists, with the
// speed set only when it isn't 1×, and a click on the name turns it off.
func TestPlayerBarMood(t *testing.T) {
	s := newTestShell(t)
	playInMood(t, s, settings.MoodSlowed, 1, 0.85)
	tt := tester(t, s)
	if !tt.HasText("M83") || tt.HasText("M83 · 0.85×") || !tt.HasText("Slowed + reverb") {
		t.Errorf("in Slowed, the player bar shows %q", tt.Texts())
	}
	click(t, s, tt, "Turn off Slowed + reverb")
	if got := s.svc.Preferences.Get().SoundMood.Mood; got != settings.MoodOff {
		t.Errorf("a click on the mood's name keeps %q", got)
	}
	playInMood(t, s, settings.MoodNightcore, 1.5, 1.5*1.25)
	tt.Frame()
	if !tt.HasText("M83 · 1.5×") || !tt.HasText("Nightcore") {
		t.Errorf("in Nightcore at 1.5×, the player bar shows %q", tt.Texts())
	}
}

// TestSpeedMenuMoods chooses the sound mood in the speed button's menu,
// which closes it.
func TestSpeedMenuMoods(t *testing.T) {
	s := newTestShell(t)
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := tester(t, s)
	openSpeedMenu(t, s, tt, 1, "speed of songs")
	if !showsExactly(tt, "sound mood") || !showsExactly(tt, "Off") {
		t.Fatalf("the speed's menu shows no moods: %q", tt.Texts())
	}
	click(t, s, tt, "8D")
	if got := s.svc.Preferences.Get().SoundMood.Mood; got != settings.Mood8D {
		t.Errorf("8D in the menu keeps %q", got)
	}
	if showsExactly(tt, "speed of songs") {
		t.Error("the menu stays after a mood")
	}
}

// TestMoodCommands sets the sound mood from the command palette.
func TestMoodCommands(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	for _, c := range []struct {
		title string
		want  settings.Mood
	}{{"Sound mood: Nightcore", settings.MoodNightcore}, {"Sound mood: Off", settings.MoodOff}} {
		tt.Key(ui.Cmd, ui.KeyK)
		tt.Frame()
		tt.Type(c.title)
		tt.Frame()
		click(t, s, tt, c.title)
		if got := s.svc.Preferences.Get().SoundMood.Mood; got != c.want {
			t.Errorf("%s keeps %q", c.title, got)
		}
	}
}

// TestMoodLocked dims the moods where they can't play, and tells why: a
// live stream plays no Nightcore, and only Slowed's reverb; a podcast's
// episode plays as it is.
func TestMoodLocked(t *testing.T) {
	s := newTestShell(t)
	playInMood(t, s, settings.MoodOff, 1, 1)
	for _, m := range settings.Moods {
		if why := s.moodWhy(m); why != "" {
			t.Errorf("a song in MixMusic's player: %s is %q", m, why)
		}
	}
	s.editPlay(func(st *player.State) { st.Live = true })
	if got := s.moodLocked(settings.MoodNightcore); got != "a live stream plays as it's broadcast" {
		t.Errorf("Nightcore on a live stream: %q", got)
	}
	if got := s.moodWhy(settings.MoodSlowed); got != "only its reverb, on a live stream" || s.moodLocked(settings.MoodSlowed) != "" {
		t.Errorf("Slowed on a live stream: %q", got)
	}
	if got := s.moodWhy(settings.Mood8D); got != "" {
		t.Errorf("8D on a live stream: %q", got)
	}
	if got := s.moodLocked(settings.MoodOff); got != "" {
		t.Errorf("Off on a live stream: %q", got)
	}
}
