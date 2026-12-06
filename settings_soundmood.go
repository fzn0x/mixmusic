package main

import (
	"slices"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// The sound mood, in Settings › Playback beside the speed (#547): its
// choices, and how 8D turns while it's chosen.

func init() { addSettings("playback", 32, (*shell).soundMoodSettings) }

// moodChoices are the sound moods, in the order of settings.Moods, each
// with how it sounds.
func moodChoices() []choice {
	return []choice{
		{locales.MoodOff(), locales.MoodOffDesc(), false},
		{locales.MoodSlowed(), locales.MoodSlowedDesc(), false},
		{locales.MoodNightcore(), locales.MoodNightcoreDesc(), false},
		{locales.Mood8D(), locales.Mood8DDesc(), false},
	}
}

// soundMoodSettings choose the sound mood songs play in: Off, Slowed +
// reverb, Nightcore or 8D, and while 8D is chosen, how long its turn takes
// and which way it turns.
func (s *shell) soundMoodSettings(c *ui.Context) {
	m := &s.set.SoundMood
	s.group(c, locales.MoodTitle(), func() {
		chosen := max(slices.Index(settings.Moods, m.Mood), 0)
		if s.choices(c, "sound-mood", locales.MoodTitle(), &chosen, moodChoices()) {
			m.Mood = settings.Moods[chosen]
			s.save()
		}
		if m.Mood == settings.Mood8D {
			s.eightDRows(c, m)
		}
		s.hint(c, locales.MoodHint())
	})
}

// eightDRows set how 8D turns: its period, from settings.MinEightDPeriod
// to settings.MaxEightDPeriod seconds by settings.EightDPeriodStep, and
// its direction.
func (s *shell) eightDRows(c *ui.Context, m *settings.SoundMood) {
	seconds := i18n.FormatNumber(i18n.Locale(), m.Period, i18n.NumberOptions{MaxFractionDigits: 1})
	s.row(c, locales.MoodPeriod(), locales.MoodPeriodAt(seconds), func() {
		v := m.Period
		if ui.Slider(c.Key("mood-period"), &v, settings.MinEightDPeriod, settings.MaxEightDPeriod).Step(settings.EightDPeriodStep).
			Width(200).Label(locales.MoodPeriod()).Changed() {
			m.Period = settings.CleanEightDPeriod(v)
			s.save()
		}
	}, "8d orbit turn spin")
	s.row(c, locales.MoodDirection(), locales.MoodDirectionDesc(), func() {
		ways := []string{settings.LeftToRight, settings.RightToLeft}
		way := max(slices.Index(ways, m.Direction), 0)
		if s.segmented(c, "mood-direction", locales.MoodDirection(), &way, locales.MoodLeftToRight(), locales.MoodRightToLeft()) {
			m.Direction = ways[way]
			s.save()
		}
	}, locales.MoodLeftToRight(), locales.MoodRightToLeft())
}
