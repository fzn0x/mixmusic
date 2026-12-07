package main

import (
	"github.com/egoist/mygo/ui"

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
