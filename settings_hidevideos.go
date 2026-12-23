package main

import (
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
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.HideMusicVideos).Label(locales.VideosHideTitle()).Changed() {
			s.save()
		}
	}, "songs only", "no videos", "audio only", "official video", "uploads")
}

func init() { addSettings(videoRows, 30, (*shell).hideShortsRow) }

// hideShortsRow leaves YouTube Music's playlists of Shorts out of Home and
// the search.
func (s *shell) hideShortsRow() {
	s.row(locales.VideosHideShortsTitle(), locales.VideosHideShortsDesc(), func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.HideShortsPlaylists).Label(locales.VideosHideShortsTitle()).Changed() {
			s.save()
		}
	}, "shorts", "tiktok", "reels")
}
