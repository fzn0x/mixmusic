package main

import (
	"runtime"

	"github.com/fzn0x/mixmusic/internal/audio/output"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"

	"github.com/egoist/mygo/ui"
)

// Pausing or lowering the music while another app plays sound, in Settings
// › Playback › Sound (#670): its switch, what the music does, and the
// switch that plays it again when the other app goes quiet, which turns on
// only while the first is on. They show only where MixMusic can tell that
// another app plays sound: not on macOS before 14.2, or on Linux with ALSA
// alone (#671), which output.OtherSoundAvailable tells.

func init() {
	addSettings(soundRows, 90, (*shell).otherAppsRow)
	addSettings(soundRows, 91, (*shell).otherAppsActionRow)
	addSettings(soundRows, 92, (*shell).otherAppsResumeRow)
}

// otherAppsShown reports whether the rows show: on a computer whose system
// tells that another app plays sound.
func otherAppsShown() bool {
	return settings.OtherAppsSupported && !onPhone && output.OtherSoundAvailable()
}

// otherAppsDescription says what the switch watches for, on the system:
// sound that plays, on Windows, which hears how loud an app is; and a
// sound stream an app opens, on macOS and Linux, which can't tell, so a
// silent stream counts too.
func otherAppsDescription(goos string) string {
	if goos == "darwin" || goos == "linux" {
		return locales.OtherAppsPauseDescriptionStreams()
	}
	return locales.OtherAppsPauseDescription()
}

// otherAppsRow is the switch that has the music give way.
func (s *shell) otherAppsRow() {
	if !otherAppsShown() {
		return
	}
	s.row(locales.OtherAppsPauseTitle(), otherAppsDescription(runtime.GOOS), func() {
		on := ui.NewSignal(s.set.OtherApps.Pause)
		s.switchOf(on, locales.OtherAppsPauseTitle()).Key("other-apps").OnChange(func() {
			s.set.OtherApps.Pause = on.Peek()
			if !on.Peek() {
				s.set.OtherApps.Resume = false
			}
			s.save()
			s.touch()
		})
	}, "pause", "duck", "lower", "call", "video", "game", "another app", "other app")
}

// otherAppsActionRow chooses between pausing the music and lowering it,
// under the switch, while it is on.
func (s *shell) otherAppsActionRow() {
	if !otherAppsShown() || !s.set.OtherApps.Pause {
		return
	}
	s.row(locales.OtherAppsActionTitle(), locales.OtherAppsActionDescription(), func() {
		first := 0
		if s.set.OtherApps.Action == settings.OtherAppsLower {
			first = 1
		}
		at := ui.NewSignal(first)
		s.segmented("other-apps-action", locales.OtherAppsActionTitle(), at, func() {
			s.set.OtherApps.Action = settings.OtherAppsPause
			if at.Peek() == 1 {
				s.set.OtherApps.Action = settings.OtherAppsLower
			}
			s.save()
		}, locales.OtherAppsActionPause(), locales.OtherAppsActionLower())
	}, "pause", "lower", "duck", "quieter")
}

// otherAppsResumeRow plays the music again when the other app goes quiet.
func (s *shell) otherAppsResumeRow() {
	if !otherAppsShown() {
		return
	}
	s.row(locales.OtherAppsResumeTitle(), locales.OtherAppsResumeDescription(), func() {
		off := !s.set.OtherApps.Pause
		on := ui.NewSignal(s.set.OtherApps.Resume)
		s.switchOf(on, locales.OtherAppsResumeTitle()).Key("other-apps-resume").Disabled(off).OnChange(func() {
			if !off {
				s.set.OtherApps.Resume = on.Peek()
				s.save()
			}
		})

	}, "resume", "play again", "quiet")
}
