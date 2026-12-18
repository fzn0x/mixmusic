package main

import (
	"slices"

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
func (s *shell) exportLayoutRow(c *ui.Context) {
	if onPhone {
		return
	}
	s.row(c, locales.ExportLayoutTitle(), locales.ExportLayoutAbout(), func() {
		labels := make([]string, len(settings.ExportLayouts))
		for i, l := range settings.ExportLayouts {
			labels[i] = exportLayoutLabel(l)
		}
		chosen := exportLayoutLabel(s.set.ExportLayout)
		if s.selectOf(c.Key("export-layout"), &chosen, labels).Width(200).Label(locales.ExportLayoutTitle()).Changed() {
			if i := slices.Index(labels, chosen); i >= 0 {
				s.set.ExportLayout = settings.ExportLayouts[i]
				s.save()
			}
		}
	}, "folders artist album playlist jellyfin")
}
