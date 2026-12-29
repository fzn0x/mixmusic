package main

// The line sung now in the system's media controls (#557): its switch in
// Settings › Desktop, below Media keys, and the choice of what it takes the
// place of. A phone has no Desktop section: its switch, a setting of its
// own that is on at first (#1814), is in Settings › Playback › Lyrics, worded
// for the notification and the lock screen (#1306).

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// mediaLyricsChoices are what the line sung takes the place of, in the
// order the row shows them.
var mediaLyricsChoices = []string{settings.MediaLyricsArtist, settings.MediaLyricsTitle}

func init() { addSettings(lyricsRows, 35, (*shell).phoneMediaLyricsRows) }

// phoneMediaLyricsRows are the rows of the line sung in a phone's
// notification and on its lock screen, and, but on Android, on headphones'
// screens.
func (s *shell) phoneMediaLyricsRows() {
	if onPhone {
		s.mediaLyricsRows()
	}
}

// mediaLyricsRows are the rows of Show lyrics in media controls, or of a
// phone's switch, and, while it is on, In place of, but on Android, which has
// a place of its own for the line.
func (s *shell) mediaLyricsRows() {
	title, about := locales.DesktopSettingsLyricsControlsTitle(), locales.DesktopSettingsLyricsControlsAbout()
	field := func(st *settings.Settings) *bool { return &st.MediaLyrics }
	if onPhone {
		title, about = locales.LyricsInNotificationTitle(), locales.LyricsInNotificationAbout()
		field = func(st *settings.Settings) *bool { return &st.NotificationLyrics }
	}
	if deviceOS == "android" {
		about = locales.LyricsInNotificationAboutAndroid()
	}
	s.row(title, about, func() {
		s.toggle(field, title).Key("media-lyrics")
	}, "lyrics media controls now playing flyout car bluetooth headset lock screen notification")
	if !*field(&s.set) || deviceOS == "android" {
		return
	}
	in := locales.DesktopSettingsLyricsControlsIn()
	s.row(in, "", func() {
		chosen := ui.NewSignal(max(slices.Index(mediaLyricsChoices, s.set.MediaLyricsIn), 0))
		s.segmented("media-lyrics-in", in, chosen, func() {
			if i := chosen.Peek(); i >= 0 && i < len(mediaLyricsChoices) {
				s.set.MediaLyricsIn = mediaLyricsChoices[i]
				s.save()
			}
		}, locales.LyricsSearchArtist(), locales.LyricsSearchSongTitle())
	})
}
