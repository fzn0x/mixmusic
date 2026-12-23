package main

import (
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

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
		chosen := ui.NewSignal(exportLayoutLabel(s.set.ExportLayout))
		s.selectOf(chosen, labels).Style(style.Width(200)).Key("export-layout").Label(locales.ExportLayoutTitle()).OnChange(func() {
			if i := slices.Index(labels, chosen.Peek()); i >= 0 {
				s.set.ExportLayout = settings.ExportLayouts[i]
				s.save()
			}
		})
	}, "folders artist album playlist jellyfin")
}
