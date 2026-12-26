package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

// The pitch of songs and Keep the pitch, in Settings › Playback › Speed,
// under the songs' speed (#652). While a sound mood plays, it sets the
// pitch: both are dimmed until it's off.

func init() { addSettings(speedRows, 13, (*shell).pitchRow) }

// pitchMoodWhy tells why the pitch's rows are dimmed, or "" when they
// aren't: a sound mood sets the pitch while it plays.
func (s *shell) pitchMoodWhy() string {
	if m := s.set.SoundMood.Mood; m.On() {
		return locales.PitchByMood(moodTitle(m))
	}
	return ""
}

// pitchRow sets the pitch of songs, from settings.MinPitch to
// settings.MaxPitch semitones by settings.PitchStep: its slider, a
// semitone down and up beside it, and their own pitch while another is
// set. The search of the settings finds it by the words of a pitch.
func (s *shell) pitchRow() {
	why := s.pitchMoodWhy()
	desc := pitchDescription(s.set.Pitch)
	if why != "" {
		desc = why
	}
	s.row(locales.PitchTitle(), desc, func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			// Left of the controls, which stay where they are as it comes.
			// It shows in a place of its own, so that the controls keep theirs, and
			// the keyboard, as it comes.
			own := s.set.Pitch != 0 && why == ""
			ui.Show(func() bool { return own }, func() {
				s.link("pitch-normal", locales.PitchNormal(), func() { s.setPitch(0); s.touch() })
			})
			s.pitchStep("pitch-down", -1, why != "")
			s.pitchSlider("pitch", locales.PitchOfSongs(), s.slidPitch(), why != "").Style(style.Width(200))
			s.pitchStep("pitch-up", 1, why != "")
		})
	}, "pitch key transpose semitone semitones tone tune higher lower", locales.PitchOfSongs())
}

func init() { addSettings(speedRows, 16, (*shell).keepPitchRow) }

// keepPitchRow keeps songs at their own pitch at any speed, under the
// pitch: off, a song's speed moves its pitch too, as a record's does.
func (s *shell) keepPitchRow() {
	why := s.pitchMoodWhy()
	desc := locales.KeepPitchDesc()
	if why != "" {
		desc = why
	}
	s.row(locales.KeepPitchTitle(), desc, func() {
		on := ui.NewSignal(s.set.KeepPitch)
		s.switchOf(on, locales.KeepPitchTitle()).Key("keep-pitch").Disabled(why != "").OnChange(func() {
			if why == "" {
				s.set.KeepPitch = on.Peek()
				s.save()
			}
		})

	}, "pitch speed record vinyl varispeed tape", locales.PitchOfSongs())
}
