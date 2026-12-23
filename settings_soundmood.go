package main

import (
	"slices"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/style"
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
func (s *shell) soundMoodSettings() {
	m := &s.set.SoundMood
	s.group(locales.MoodTitle(), func() {
		chosen := max(slices.Index(settings.Moods, m.Mood), 0)
		if s.choices("sound-mood", locales.MoodTitle(), &chosen, moodChoices()) {
			m.Mood = settings.Moods[chosen]
			s.save()
		}
		if m.Mood == settings.Mood8D {
			s.eightDRows(m)
		}
		s.hint(locales.MoodHint())
	})
}

// eightDRows set how 8D turns: its period, from settings.MinEightDPeriod
// to settings.MaxEightDPeriod seconds by settings.EightDPeriodStep, and
// its direction.
func (s *shell) eightDRows(m *settings.SoundMood) {
	seconds := i18n.FormatNumber(i18n.Locale(), m.Period, i18n.NumberOptions{MaxFractionDigits: 1})
	s.row(locales.MoodPeriod(), locales.MoodPeriodAt(seconds), func() {
		v := m.Period
		// TODO(mygo 1.0): ui.Slider takes a signal in 1.0, not a pointer: keep v in a *ui.Signal and pass it
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if ui.Slider(&v, settings.MinEightDPeriod, settings.MaxEightDPeriod).Key("mood-period").Step(settings.EightDPeriodStep).
			Style(style.Width(200)).Label(locales.MoodPeriod()).Changed() {
			m.Period = settings.CleanEightDPeriod(v)
			s.save()
		}
	}, "8d orbit turn spin")
	s.row(locales.MoodDirection(), locales.MoodDirectionDesc(), func() {
		ways := []string{settings.LeftToRight, settings.RightToLeft}
		way := max(slices.Index(ways, m.Direction), 0)
		if s.segmented("mood-direction", locales.MoodDirection(), &way, locales.MoodLeftToRight(), locales.MoodRightToLeft()) {
			m.Direction = ways[way]
			s.save()
		}
	}, locales.MoodLeftToRight(), locales.MoodRightToLeft())
}
