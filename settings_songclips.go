package main

import (
	"slices"
	"strings"

	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(movingRows, 20, (*shell).songClipsRow) }

// songClipsRow lets the plugins that give songs' own clips, as Spotify's
// Canvas, and albums' (#927), loop them in place of the cover, in Settings
// › Playback › Moving covers (#635). It names those plugins and what they're given, or
// why MixMusic stopped asking one, and shows only while a plugin gives
// clips; greyed while moving covers don't show.
func (s *shell) songClipsRow() {
	sources := s.plugins.ClipSources()
	if len(sources) == 0 {
		return
	}
	// The plugins in order of their names: they start in no order.
	var names []string
	for _, src := range sources {
		if !slices.Contains(names, src.Name) {
			names = append(names, src.Name)
		}
	}
	slices.Sort(names)
	desc := locales.SongClipsDesc(strings.Join(names, ", "))
	for _, src := range sources {
		if f := src.Failed(); f != "" {
			desc = locales.SongClipsFailed(desc, src.Name, f)
			break
		}
	}
	s.row(locales.SongClipsShow(), desc, func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.SongClips).Label(locales.SongClipsShow()).Disabled(!s.set.MovingCovers).Changed() {
			s.save()
		}
	}, "canvas clips video loop animated")
}
