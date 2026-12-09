package main

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings("playback", 40, (*shell).musicVideoSettings) }

// videoRows are the rows of Settings › Playback › Music videos, which
// register from their features' files.
const videoRows = "playback › Music videos"

// musicVideoSettings show the rows of music videos, in Settings ›
// Playback: their picture, and whether they show at all (#650).
func (s *shell) musicVideoSettings(c *ui.Context) {
	s.group(c, locales.VideosGroup(), func() { s.settingsOf(c, videoRows) })
}

func init() { addSettings(videoRows, 10, (*shell).showVideoRow) }

// showVideoRow shows the picture of music videos on the now playing page.
func (s *shell) showVideoRow(c *ui.Context) {
	desc := locales.VideosDesc()
	problem := s.videoProblem()
	if problem != "" {
		desc = problem
	}
	s.row(c, locales.VideosShow(), desc, func() {
		if s.switchOf(c.Key("music-videos"), &s.set.MusicVideos).Label(locales.VideosShow()).Disabled(problem != "").Changed() {
			s.save()
		}
	})
}

func init() { addSettings(videoRows, 12, (*shell).songVideoRow) }

// songVideoRow shows the music video of songs over their own sound (#686),
// off at first.
func (s *shell) songVideoRow(c *ui.Context) {
	desc := locales.VideosSongsDesc()
	problem := s.videoProblem()
	if problem != "" {
		desc = problem
	}
	s.row(c, locales.VideosSongs(), desc, func() {
		if s.switchOf(c.Key("song-videos"), &s.set.SongVideos).Label(locales.VideosSongs()).Disabled(problem != "").Changed() {
			s.save()
		}
	}, "song", "picture")
}

func init() { addSettings(videoRows, 15, (*shell).videoQualitySetting) }

// videoQualitySetting is the row of the pictures' quality, under the
// switch that shows them, which it follows.
func (s *shell) videoQualitySetting(c *ui.Context) { s.videoQualityRow(c, s.videoProblem() != "") }

// videoQualityRow chooses the height of the pictures of music videos
// (#602): Auto, or one of settings.VideoQualities, which the quality menu
// beside the video button chooses too.
func (s *shell) videoQualityRow(c *ui.Context, disabled bool) {
	labels := []string{locales.VideosQualityAuto()}
	chosen := labels[0]
	for _, n := range settings.VideoQualities {
		labels = append(labels, heightLabel(n))
		if n == s.set.MusicVideoQuality {
			chosen = heightLabel(n)
		}
	}
	s.row(c, locales.VideosQuality(), locales.VideosQualityDesc(), func() {
		if s.selectOf(c.Key("video-quality"), &chosen, labels).Width(160).Label(locales.VideosQuality()).Disabled(disabled).Changed() {
			lines := 0
			if i := slices.Index(labels, chosen); i > 0 {
				lines = settings.VideoQualities[i-1]
			}
			s.setVideoQuality(lines)
		}
	}, "resolution", "1080p", "4k")
}
