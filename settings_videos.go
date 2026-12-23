package main

import (
	"slices"

	"github.com/egoist/mygo/style"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings("playback", 40, (*shell).musicVideoSettings) }

// videoRows are the rows of Settings › Playback › Music videos, which
// register from their features' files.
const videoRows = "playback › Music videos"

// musicVideoSettings show the rows of music videos, in Settings ›
// Playback: their picture, and whether they show at all (#650).
func (s *shell) musicVideoSettings() {
	s.group(locales.VideosGroup(), func() { s.settingsOf(videoRows) })
}

func init() { addSettings(videoRows, 10, (*shell).showVideoRow) }

// showVideoRow shows the picture of music videos on the now playing page.
func (s *shell) showVideoRow() {
	desc := locales.VideosDesc()
	problem := s.videoProblem()
	if problem != "" {
		desc = problem
	}
	s.row(locales.VideosShow(), desc, func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.MusicVideos).Label(locales.VideosShow()).Disabled(problem != "").Changed() {
			s.save()
		}
	})
}

func init() { addSettings(videoRows, 12, (*shell).songVideoRow) }

// songVideoRow shows the music video of songs over their own sound (#686),
// off at first.
func (s *shell) songVideoRow() {
	desc := locales.VideosSongsDesc()
	problem := s.videoProblem()
	if problem != "" {
		desc = problem
	}
	s.row(locales.VideosSongs(), desc, func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.SongVideos).Label(locales.VideosSongs()).Disabled(problem != "").Changed() {
			s.save()
		}
	}, "song", "picture")
}

func init() { addSettings(videoRows, 15, (*shell).videoQualitySetting) }

// videoQualitySetting is the row of the pictures' quality, under the
// switch that shows them, which it follows.
func (s *shell) videoQualitySetting() { s.videoQualityRow(s.videoProblem() != "") }

// videoQualityRow chooses the height of the pictures of music videos
// (#602): Auto, or one of settings.VideoQualities, which the quality menu
// beside the video button chooses too.
func (s *shell) videoQualityRow(disabled bool) {
	labels := []string{locales.VideosQualityAuto()}
	chosen := labels[0]
	for _, n := range settings.VideoQualities {
		labels = append(labels, heightLabel(n))
		if n == s.set.MusicVideoQuality {
			chosen = heightLabel(n)
		}
	}
	s.row(locales.VideosQuality(), locales.VideosQualityDesc(), func() {
		// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.selectOf(&chosen, labels).Style(style.Width(160)).Label(locales.VideosQuality()).Disabled(disabled).Changed() {
			lines := 0
			if i := slices.Index(labels, chosen); i > 0 {
				lines = settings.VideoQualities[i-1]
			}
			s.setVideoQuality(lines)
		}
	}, "resolution", "1080p", "4k")
}
