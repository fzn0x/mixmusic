package main

import (
	"runtime"

	"github.com/fzn0x/mixmusic/internal/audio/output"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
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
		on := s.set.OtherApps.Pause
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&on).Label(locales.OtherAppsPauseTitle()).Changed() {
			s.set.OtherApps.Pause = on
			if !on {
				s.set.OtherApps.Resume = false
			}
			s.save()
		}
	}, "pause", "duck", "lower", "call", "video", "game", "another app", "other app")
}

// otherAppsActionRow chooses between pausing the music and lowering it,
// under the switch, while it is on.
func (s *shell) otherAppsActionRow() {
	if !otherAppsShown() || !s.set.OtherApps.Pause {
		return
	}
	s.row(locales.OtherAppsActionTitle(), locales.OtherAppsActionDescription(), func() {
		at := 0
		if s.set.OtherApps.Action == settings.OtherAppsLower {
			at = 1
		}
		if s.segmented("other-apps-action", locales.OtherAppsActionTitle(), &at,
			locales.OtherAppsActionPause(), locales.OtherAppsActionLower()) {
			s.set.OtherApps.Action = settings.OtherAppsPause
			if at == 1 {
				s.set.OtherApps.Action = settings.OtherAppsLower
			}
			s.save()
		}
	}, "pause", "lower", "duck", "quieter")
}

// otherAppsResumeRow plays the music again when the other app goes quiet.
func (s *shell) otherAppsResumeRow() {
	if !otherAppsShown() {
		return
	}
	s.row(locales.OtherAppsResumeTitle(), locales.OtherAppsResumeDescription(), func() {
		off := !s.set.OtherApps.Pause
		on := s.set.OtherApps.Resume
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&on).Label(locales.OtherAppsResumeTitle()).Disabled(off).Changed() && !off {
			s.set.OtherApps.Resume = on
			s.save()
		}
	}, "resume", "play again", "quiet")
}
