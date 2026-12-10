package main

// The line sung now in the system's media controls (#557): its switch in
// Settings › Desktop, below Media keys, and the choice of what it takes the
// place of.

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// mediaLyricsChoices are what the line sung takes the place of, in the
// order the row shows them.
var mediaLyricsChoices = []string{settings.MediaLyricsArtist, settings.MediaLyricsTitle}

// mediaLyricsRows are the rows of Show lyrics in media controls, and, while
// it is on, In place of.
func (s *shell) mediaLyricsRows(c *ui.Context) {
	title := locales.DesktopSettingsLyricsControlsTitle()
	s.row(c, title, locales.DesktopSettingsLyricsControlsAbout(), func() {
		if s.switchOf(c.Key("media-lyrics"), &s.set.MediaLyrics).Label(title).Changed() {
			s.save()
		}
	}, "lyrics media controls now playing flyout car bluetooth headset lock screen")
	if !s.set.MediaLyrics {
		return
	}
	in := locales.DesktopSettingsLyricsControlsIn()
	s.row(c, in, "", func() {
		chosen := max(slices.Index(mediaLyricsChoices, s.set.MediaLyricsIn), 0)
		if s.segmented(c, "media-lyrics-in", in, &chosen, locales.LyricsSearchArtist(), locales.LyricsSearchSongTitle()) && chosen >= 0 {
			s.set.MediaLyricsIn = mediaLyricsChoices[chosen]
			s.save()
		}
	})
}
