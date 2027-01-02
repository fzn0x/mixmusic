package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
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
func (s *shell) skipSilenceRow() {
	desc := locales.SkipSilenceDesc()
	if mode := s.spotifyPlays(); mode == settings.SpotifyPlaybackConnect || mode == settings.SpotifyPlaybackHere && spotifyPlaysHere ||
		mode == settings.SpotifyPlaybackSoloist && app.SoloistRunsHere() {
		desc = locales.SkipSilenceDescSpotify()
	}
	s.row(locales.SkipSilenceTitle(), desc, func() {
		ui.Column().Style(style.Gap(10), style.Align(style.End)).Children(func() {
			s.toggle(func(st *settings.Settings) *bool { return &st.SkipSilence }, locales.SkipSilenceTitle()).Key("skip-silence")
			if !s.set.SkipSilence {
				return
			}
			first := 0
			if s.set.SkipSilenceEnds {
				first = 1
			}
			where := ui.NewSignal(first)
			s.segmented("skip-silence-where", locales.SkipSilenceTitle(), where, func() {
				s.set.SkipSilenceEnds = where.Peek() == 1
				s.save()
			}, locales.SkipSilenceEverywhere(), locales.SkipSilenceEnds())

		})
	}, "silent gaps pauses dead air quiet intro outro hidden track trim", locales.SkipSilenceEverywhere(), locales.SkipSilenceEnds())
}
