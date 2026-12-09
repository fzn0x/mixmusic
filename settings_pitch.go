package main

import (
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
func (s *shell) pitchRow(c *ui.Context) {
	why := s.pitchMoodWhy()
	desc := pitchDescription(s.set.Pitch)
	if why != "" {
		desc = why
	}
	s.row(c, locales.PitchTitle(), desc, func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			// Left of the controls, which stay where they are as it comes.
			if s.set.Pitch != 0 && why == "" && s.link(c, "pitch-normal", locales.PitchNormal()) {
				s.setPitch(0)
			}
			s.pitchStep(c, "pitch-down", -1, why != "")
			s.pitchSlider(c, "pitch", locales.PitchOfSongs(), why != "").Width(200)
			s.pitchStep(c, "pitch-up", 1, why != "")
		})
	}, "pitch key transpose semitone semitones tone tune higher lower", locales.PitchOfSongs())
}

func init() { addSettings(speedRows, 16, (*shell).keepPitchRow) }

// keepPitchRow keeps songs at their own pitch at any speed, under the
// pitch: off, a song's speed moves its pitch too, as a record's does.
func (s *shell) keepPitchRow(c *ui.Context) {
	why := s.pitchMoodWhy()
	desc := locales.KeepPitchDesc()
	if why != "" {
		desc = why
	}
	s.row(c, locales.KeepPitchTitle(), desc, func() {
		on := s.set.KeepPitch
		if s.switchOf(c.Key("keep-pitch"), &on).Label(locales.KeepPitchTitle()).Disabled(why != "").Changed() && why == "" {
			s.set.KeepPitch = on
			s.save()
		}
	}, "pitch speed record vinyl varispeed tape", locales.PitchOfSongs())
}
