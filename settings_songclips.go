package main

import (
	"slices"
	"strings"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(movingRows, 20, (*shell).songClipsRow) }

// songClipsRow lets the plugins that give songs' own clips, as Spotify's
// Canvas, and albums' (#927), loop them in place of the cover, in Settings
// › Playback › Moving covers (#635). It names those plugins and what they're given, or
// why MixMusic stopped asking one, and shows only while a plugin gives
// clips; greyed while moving covers don't show.
func (s *shell) songClipsRow() {
	// Made again as a plugin that gives clips comes, goes or fails for good.
	s.followPlugins(func() string {
		var b strings.Builder
		for _, src := range s.plugins.ClipSources() {
			b.WriteString(src.Name + "\n" + src.Failed() + "\n")
		}
		return b.String()
	})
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
		s.toggle(func(st *settings.Settings) *bool { return &st.SongClips }, locales.SongClipsShow()).Key("song-clips").Disabled(!s.set.MovingCovers)
	}, "canvas clips video loop animated")
}
