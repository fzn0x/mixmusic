package main

import (
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// The quality of the downloads (#550), in Settings › Playback ›
// Downloads: as playback streams, as before, or one of its own (#1618). Each
// download keeps the quality it came in until the user downloads it again
// (downloadagain.go).

func init() { addSettings(downloadRows, 20, (*shell).downloadQualityRow) }

// downloadQualities are the qualities the row offers, in its order: High only
// where MixMusic can ask for it.
func (s *shell) downloadQualities() []settings.DownloadQuality {
	all := []settings.DownloadQuality{settings.DownloadFollow, settings.DownloadSaver, settings.DownloadNormal, settings.DownloadBest}
	if !s.asksForHigh() {
		return all[:3]
	}
	return all
}

// downloadQualityName names a quality of the downloads as the streams' are.
func downloadQualityName(q settings.DownloadQuality) string {
	switch q {
	case settings.DownloadSaver:
		return qualityName(settings.QualitySaver)
	case settings.DownloadNormal:
		return qualityName(settings.QualityNormal)
	case settings.DownloadBest:
		return qualityName(settings.QualityBest)
	}
	return qualityName("")
}

// downloadQualityRow chooses the quality new downloads are asked in, and tells
// what High waits for.
func (s *shell) downloadQualityRow() {
	title, qualities := locales.DownloadQualityTitle(), s.downloadQualities()
	words := []string{"bitrate", "best", "premium"}
	names := make([]string, len(qualities))
	for i, q := range qualities {
		names[i] = downloadQualityName(q)
	}
	s.row(title, locales.DownloadQualityAbout(), func() {
		// High is Normal by another name where MixMusic can't ask for it.
		at := slices.Index(qualities, s.set.DownloadQuality)
		if at < 0 {
			at = slices.Index(qualities, settings.DownloadNormal)
		}
		chosen := ui.NewSignal(names[at])
		s.selectOf(chosen, names).Style(style.Width(260)).Key("download-quality").Label(title).OnChange(func() {
			s.set.DownloadQuality = qualities[slices.Index(names, chosen.Peek())]
			s.save()
		})
	}, append(words, names...)...)
	if s.set.DownloadQuality == settings.DownloadBest && s.asksForHigh() && !s.givesHigh() {
		s.hint(locales.QualitySheetHighWaits(audioAsAccountTitle(), locales.AudioAsAccountEvery()))
	}
}
