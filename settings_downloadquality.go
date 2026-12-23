package main

import (
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// The quality of the downloads (#550), in Settings › Playback ›
// Downloads: as playback streams, as before, or always the best, or data
// saver's. Each download keeps the quality it was added with.

func init() { addSettings(downloadRows, 20, (*shell).downloadQualityRow) }

// downloadQualities are the qualities the row offers, in its order.
var downloadQualities = []settings.DownloadQuality{settings.DownloadFollow, settings.DownloadBest, settings.DownloadSaver}

// downloadQualityRow chooses the quality new downloads are asked in. A
// phone, which plays no audio as the account (#887), doesn't tell of it.
func (s *shell) downloadQualityRow() {
	about := locales.DownloadQualityAbout()
	if onPhone {
		about = locales.DownloadQualityAboutPhone()
	}
	s.row(locales.DownloadQualityTitle(), about, func() {
		at := 0
		for i, q := range downloadQualities {
			if s.set.DownloadQuality == q {
				at = i
			}
		}
		chosen := ui.NewSignal(at)
		s.segmented("download-quality", locales.DownloadQualityTitle(), chosen, func() {
			s.set.DownloadQuality = downloadQualities[chosen.Peek()]
			s.save()
		}, locales.DownloadQualityFollow(), locales.PlaybackQualityBest(), locales.PlaybackQualitySaver())
	}, "bitrate best data saver premium")
}
