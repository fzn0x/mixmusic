package main

import (
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(speedRows, 50, (*shell).skipSilenceRow) }

// skipSilenceRow passes over the silences of a second or more in what
// MixMusic plays itself, in Settings › Playback › Speed below the speeds
// (#552), with the choice of where under its switch while it's on:
// Everywhere, as at first, or Only at the start and end. Its description
// says what keeps every sample, Spotify's own tracks too while Spotify
// plays them, as Even loudness says.
func (s *shell) skipSilenceRow(c *ui.Context) {
	desc := locales.SkipSilenceDesc()
	if mode := s.set.SpotifyPlays(); mode == settings.SpotifyPlaybackConnect || mode == settings.SpotifyPlaybackHere && spotifyPlaysHere {
		desc = locales.SkipSilenceDescSpotify()
	}
	s.row(c, locales.SkipSilenceTitle(), desc, func() {
		ui.Column(c).Gap(10).AlignItems(ui.End).Children(func() {
			if s.switchOf(c.Key("skip-silence"), &s.set.SkipSilence).Label(locales.SkipSilenceTitle()).Changed() {
				s.save()
			}
			if !s.set.SkipSilence {
				return
			}
			where := 0
			if s.set.SkipSilenceEnds {
				where = 1
			}
			if s.segmented(c, "skip-silence-where", locales.SkipSilenceTitle(), &where,
				locales.SkipSilenceEverywhere(), locales.SkipSilenceEnds()) {
				s.set.SkipSilenceEnds = where == 1
				s.save()
			}
		})
	}, "silent gaps pauses dead air quiet intro outro hidden track trim", locales.SkipSilenceEverywhere(), locales.SkipSilenceEnds())
}
