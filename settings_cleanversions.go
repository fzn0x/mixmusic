package main

import (
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings("playback", 45, (*shell).explicitContentSettings) }

// explicitRows are the rows of Settings › Playback › Explicit content,
// which register from their features' files.
const explicitRows = "playback › Explicit content"

// explicitContentSettings show the rows of explicit content: the version
// an album that comes explicit and clean shows, and whether explicit
// content shows at all.
func (s *shell) explicitContentSettings() {
	s.group(locales.CleanVersionsGroup(), func() { s.settingsOf(explicitRows) })
}

func init() { addSettings(explicitRows, 10, (*shell).cleanVersionsRow) }

// cleanVersionsRow chooses the version an album that comes explicit and
// clean shows and opens on (versions.go): the clean one, and no other,
// while explicit content is hidden (explicit.go).
func (s *shell) cleanVersionsRow() {
	description := locales.CleanVersionsDesc()
	on, fixed := s.set.PrefersClean(), s.set.HideExplicit
	if fixed {
		description = locales.CleanVersionsFixed()
	}
	s.row(locales.CleanVersionsPrefer(), description, func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&on).Label(locales.CleanVersionsPrefer()).Disabled(fixed).Changed() && !fixed {
			s.set.CleanVersions = on
			s.save()
		}
	})
}
