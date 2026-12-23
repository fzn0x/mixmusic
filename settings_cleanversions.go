package main

import (
	"github.com/egoist/mygo/ui"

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
		on := ui.NewSignal(on)
		s.switchOf(on, locales.CleanVersionsPrefer()).Key("clean-versions").Disabled(fixed).OnChange(func() {
			if !fixed {
				s.set.CleanVersions = on.Peek()
				s.save()
			}
		})
	})
}
