package main

import (
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

// Hide music videos and Hide YouTube Shorts playlists, in Settings ›
// Playback › Music videos (#650): reasons of the filter of what the
// settings hide (explicit.go). Turning one off brings back what it hid at
// once, as the lists are filtered as they show.

func init() { addSettings(videoRows, 20, (*shell).hideVideosRow) }

// hideVideosRow leaves music videos out of the lists the services make,
// and has the queue pass over them.
func (s *shell) hideVideosRow(c *ui.Context) {
	s.row(c, locales.VideosHideTitle(), locales.VideosHideDesc(), func() {
		if s.switchOf(c.Key("hide-music-videos"), &s.set.HideMusicVideos).Label(locales.VideosHideTitle()).Changed() {
			s.save()
		}
	}, "songs only", "no videos", "audio only", "official video", "uploads")
}

func init() { addSettings(videoRows, 30, (*shell).hideShortsRow) }

// hideShortsRow leaves YouTube Music's playlists of Shorts out of Home and
// the search.
func (s *shell) hideShortsRow(c *ui.Context) {
	s.row(c, locales.VideosHideShortsTitle(), locales.VideosHideShortsDesc(), func() {
		if s.switchOf(c.Key("hide-shorts-playlists"), &s.set.HideShortsPlaylists).Label(locales.VideosHideShortsTitle()).Changed() {
			s.save()
		}
	}, "shorts", "tiktok", "reels")
}
