package main

import (
	"slices"

	"github.com/egoist/mygo/style"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(soundRows, 15, (*shell).audioAsAccountRow) }

// audioAsAccountTitle names the choice of when MixMusic asks for YouTube
// Music's audio as the user's account: for Premium's higher bitrate
// (#471), or for the tracks YouTube plays only to signed-in viewers
// (#644).
func audioAsAccountTitle() string { return locales.AudioAsAccountTitle() }

// audioAsAccountDescription tells what the choices bring and what they
// risk, in Settings › Playback › Sound.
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
// Music's tracks as the user's account, in Settings › Playback › Sound,
// beside Quality, while YouTube Music is on. Phones have no such row:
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
	}
	choices := audioAsAccountChoices()
	chosen := choices[audioAsAccountChoice(s.set)]
	s.row(audioAsAccountTitle(), description, func() {
		// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.selectOf(&chosen, choices).Style(style.Width(260)).Label(audioAsAccountTitle()).Changed() {
			i := slices.Index(choices, chosen)
			s.set.AudioAsAccount, s.set.AudioAsAccountWhenAsked = i == 2, i == 1
			s.save()
		}
	}, "premium", "bitrate", "signed in", "sign in", "youtube music")
}
