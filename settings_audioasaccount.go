package main

import (
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(qualityRows, 30, (*shell).audioAsAccountRow) }

// audioAsAccountTitle names the choice of when MixMusic asks for YouTube
// Music's audio as the user's account: for Premium's higher bitrate
// (#471), or for the tracks YouTube plays only to signed-in viewers
// (#644).
func audioAsAccountTitle() string { return locales.AudioAsAccountTitle() }

// audioAsAccountDescription tells what the choices bring and what they
// risk, in Settings › Playback › Audio quality.
func audioAsAccountDescription() string { return locales.AudioAsAccountDesc() }

// audioAsAccountChoices are the choices of Play audio as your account, in
// turn: Off, as at first, Only when YouTube asks to sign in, and Every
// track.
func audioAsAccountChoices() []string {
	return []string{locales.AudioAsAccountOff(), locales.AudioAsAccountWhenAsked(), locales.AudioAsAccountEvery()}
}

// audioAsAccountChoice is the index, in audioAsAccountChoices, of the
// choice set makes: Every track outranks the one between.
func audioAsAccountChoice(set settings.Settings) int {
	switch {
	case set.AudioAsAccount:
		return 2
	case set.AudioAsAccountWhenAsked:
		return 1
	}
	return 0
}

// audioAsAccountRow chooses when MixMusic asks for the audio of YouTube
// Music's tracks as the user's account, in Settings › Playback › Audio
// quality, which High takes, while YouTube Music is on. Phones have no such row:
// asking as the account takes yt-dlp, which they don't run (#887).
func (s *shell) audioAsAccountRow() {
	if !s.set.YouTubeMusicOn || onPhone {
		return
	}
	description := audioAsAccountDescription()
	switch yt := s.accounts().YouTube; {
	case !yt.SignedIn:
		description = locales.AudioAsAccountSignIn()
	case yt.AuthUser != 0:
		// yt-dlp can't be told which Google account to ask as: it asks as
		// the first, so the tracks are asked for signed out (#643).
		description += " " + locales.AudioAsAccountNotFirst()
	case s.set.AudioAsAccount && !s.choosesHigh():
		// Less than High gains nothing from the account (#1604).
		description += " " + locales.AudioAsAccountNotHigh()
	}
	choices := audioAsAccountChoices()
	chosen := ui.NewSignal(choices[audioAsAccountChoice(s.set)])
	s.row(audioAsAccountTitle(), description, func() {
		s.selectOf(chosen, choices).Style(style.Width(260)).Key("audio-as-account").Label(audioAsAccountTitle()).OnChange(func() {
			i := slices.Index(choices, chosen.Peek())
			s.set.AudioAsAccount, s.set.AudioAsAccountWhenAsked = i == 2, i == 1
			// Who chose here needs no offer, as Off would bring (audioAsAccountOffer).
			s.set.AudioAsAccountOffered = true
			s.save()
		})
	}, "premium", "bitrate", "signed in", "sign in", "youtube music")
}
