package main

import (
	"slices"

	"github.com/egoist/mygo/style"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// How an export lays its copies out (#550), in Settings › Playback ›
// Downloads: in the folder chosen, as before, or in folders by artist, by
// artist and album, as Jellyfin reads them, or by playlist.

func init() { addSettings(downloadRows, 30, (*shell).exportLayoutRow) }

// exportLayoutLabel names a layout, as the row offers it.
func exportLayoutLabel(l settings.ExportLayout) string {
	switch l {
	case settings.ExportByArtist:
		return locales.ExportLayoutArtist()
	case settings.ExportByAlbum:
		return locales.ExportLayoutAlbum()
	case settings.ExportByPlaylist:
		return locales.ExportLayoutPlaylist()
	}
	return locales.ExportLayoutOne()
}

// exportLayoutRow chooses how an export lays its copies out. A phone, a
// tablet or a TV has no row: its export has the system's picker save each
// copy, which makes no folders, under the name one folder gives it
// (#1379).
func (s *shell) exportLayoutRow() {
	if onPhone {
		return
	}
	s.row(locales.ExportLayoutTitle(), locales.ExportLayoutAbout(), func() {
		labels := make([]string, len(settings.ExportLayouts))
		for i, l := range settings.ExportLayouts {
			labels[i] = exportLayoutLabel(l)
		}
		chosen := exportLayoutLabel(s.set.ExportLayout)
		// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.selectOf(&chosen, labels).Style(style.Width(200)).Label(locales.ExportLayoutTitle()).Changed() {
			if i := slices.Index(labels, chosen); i >= 0 {
				s.set.ExportLayout = settings.ExportLayouts[i]
				s.save()
			}
		}
	}, "folders artist album playlist jellyfin")
}
