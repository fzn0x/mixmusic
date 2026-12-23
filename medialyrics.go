package main

// The line sung now in the system's media controls (#557): its switch in
// Settings › Desktop, below Media keys, and the choice of what it takes the
// place of. A phone has no Desktop section: its switch is Settings ›
// Playback › Lyrics, worded for the lock screen (#1306).

import (
	"slices"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// mediaLyricsChoices are what the line sung takes the place of, in the
// order the row shows them.
var mediaLyricsChoices = []string{settings.MediaLyricsArtist, settings.MediaLyricsTitle}

func init() { addSettings(lyricsRows, 35, (*shell).phoneMediaLyricsRows) }

// phoneMediaLyricsRows are the rows of the line sung on a phone's lock
// screen, notification and headphones' screens: the same setting as
// Desktop's, which a phone doesn't show.
func (s *shell) phoneMediaLyricsRows() {
	if onPhone {
		s.mediaLyricsRows()
	}
}

// mediaLyricsRows are the rows of Show lyrics in media controls, and, while
// it is on, In place of.
func (s *shell) mediaLyricsRows() {
	title, about := locales.DesktopSettingsLyricsControlsTitle(), locales.DesktopSettingsLyricsControlsAbout()
	if onPhone {
		title, about = locales.LyricsOnLockScreenTitle(), locales.LyricsOnLockScreenAbout()
	}
	s.row(title, about, func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.MediaLyrics).Label(title).Changed() {
			s.save()
		}
	}, "lyrics media controls now playing flyout car bluetooth headset lock screen")
	if !s.set.MediaLyrics {
		return
	}
	in := locales.DesktopSettingsLyricsControlsIn()
	s.row(in, "", func() {
		chosen := max(slices.Index(mediaLyricsChoices, s.set.MediaLyricsIn), 0)
		if s.segmented("media-lyrics-in", in, &chosen, locales.LyricsSearchArtist(), locales.LyricsSearchSongTitle()) && chosen >= 0 {
			s.set.MediaLyricsIn = mediaLyricsChoices[chosen]
			s.save()
		}
	})
}
