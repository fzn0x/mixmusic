package main

import (
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// Hide music videos and Hide YouTube Shorts playlists, in Settings ›
// Playback › Music videos (#650): reasons of the filter of what the
// settings hide (explicit.go). Turning one off brings back what it hid at
// once, as the lists are filtered as they show.

func init() { addSettings(videoRows, 20, (*shell).hideVideosRow) }

// hideVideosRow leaves music videos out of the lists the services make,
// and has the queue pass over them.
func (s *shell) hideVideosRow() {
	s.row(locales.VideosHideTitle(), locales.VideosHideDesc(), func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.HideMusicVideos }, locales.VideosHideTitle()).Key("hide-music-videos")
	}, "songs only", "no videos", "audio only", "official video", "uploads")
}

func init() { addSettings(videoRows, 30, (*shell).hideShortsRow) }

// hideShortsRow leaves YouTube Music's playlists of Shorts out of Home and
// the search.
func (s *shell) hideShortsRow() {
	s.row(locales.VideosHideShortsTitle(), locales.VideosHideShortsDesc(), func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.HideShortsPlaylists }, locales.VideosHideShortsTitle()).Key("hide-shorts-playlists")
	}, "shorts", "tiktok", "reels")
}
