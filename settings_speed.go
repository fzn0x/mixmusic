package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// speedRows are the rows of Settings › Playback › Speed, one for each kind
// of track, which register from their features' files.
const speedRows = "playback › Speed"

func init() { addSettings("playback", 30, (*shell).speedSettings) }

// speedSettings sets the speed of what MixMusic plays itself, at its own
// pitch, by kind: songs, and podcasts' episodes.
func (s *shell) speedSettings() {
	s.group(locales.SpeedTitle(), func() {
		s.settingsOf(speedRows)
		// Spotify's players have no speed to set, and a live stream has
		// nothing ahead of its live edge to play faster.
		s.hint(locales.SpeedHint())
		s.hint(locales.PitchHint())
	})
}

func init() { addSettings(speedRows, 10, (*shell).songSpeedRow) }

// songSpeedRow sets the speed of songs.
func (s *shell) songSpeedRow() {
	s.speedRow("song-speed", locales.SpeedSongs(), locales.SpeedOfSongs(), &s.set.SongSpeed, "music")
}

// speedRow sets a speed, from settings.MinSpeed to settings.MaxSpeed by
// settings.SpeedStep, and offers the tracks' own while another is set. The
// search of the settings finds it by the words of a speed, at any, and by
// words, its own.
func (s *shell) speedRow(key, title, label string, v *float64, words string) {
	desc := locales.SpeedOwn()
	switch {
	case *v != 1 && v == &s.set.SongSpeed && !s.set.KeepPitch && !s.set.SoundMood.Mood.On():
		// Its pitch follows it (#652).
		desc = locales.SpeedAtPitched(speedLabel(*v))
	case *v != 1:
		desc = locales.SpeedAt(speedLabel(*v))
	}
	s.row(title, desc, func() {
		ui.Row().Style(style.Gap(16), style.Align(style.Center)).Children(func() {
			// Left of the slider, which stays where it is as it comes.
			if *v != 1 && s.link(key+"-normal", locales.SpeedNormal()) {
				*v = 1
				s.save()
			}
			x := *v
			// TODO(mygo 1.0): ui.Slider takes a signal in 1.0, not a pointer: keep x in a *ui.Signal and pass it
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if ui.Slider(&x, settings.MinSpeed, settings.MaxSpeed).Key(key).Step(settings.SpeedStep).Style(style.Width(200)).Label(label).Changed() {
				*v = settings.CleanSpeed(x)
				s.save()
			}
		})
	}, "faster slower tempo rate pitch", words)
}
