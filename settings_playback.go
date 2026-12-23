package main

import (
	"context"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// The groups of Settings › Playback: the Spotify tracks and the sound
// here, the others in their features' files.

// spotifyPlaysHere tells whether MixMusic plays Spotify itself: on Windows
// and macOS, whose webviews decrypt Spotify's audio.
var spotifyPlaysHere = app.SpotifyPlaysHere()

func init() { addSettings("playback", 10, (*shell).spotifyTrackSettings) }

// spotifyTrackSettings choose how Spotify tracks play, and where, while
// Spotify is on: off, they play from YouTube Music.
func (s *shell) spotifyTrackSettings() {
	if !s.set.SpotifyOn {
		return
	}
	k := &s.lk
	sp := s.accounts().Spotify
	signedIn := sp.SignedIn
	s.group(locales.PlaybackSpotifyTracks(), func() {
		here := locales.PlaybackSpotifyHere()
		if !spotifyPlaysHere {
			here = locales.PlaybackSpotifyNoWebKit()
		}
		modes := []settings.SpotifyPlayback{settings.SpotifyPlaybackHere, settings.SpotifyPlaybackConnect, settings.SpotifyPlaybackMatch}
		choices := []choice{
			{k.words(locales.PlaybackFromSpotify()), here, !spotifyPlaysHere},
			{k.words(locales.PlaybackOnConnect()), locales.PlaybackOnConnectDesc(), false},
			{k.words(locales.PlaybackFromYouTube()), locales.PlaybackFromYouTubeDesc(), false},
		}
		if onPhone {
			// A phone plays Spotify in the Spotify app or on a Spotify Connect
			// device (#899), never itself: a computer's reason, its webview,
			// isn't a phone's, and named WebKitGTK on Android (#1048).
			modes, choices = modes[1:], choices[1:]
		}
		mode := slices.Index(modes, app.EffectiveSpotifyPlayback(s.set.SpotifyPlayback))
		if s.choices("spotify-mode", locales.PlaybackHowSpotifyPlays(), &mode, choices) {
			s.set.SpotifyPlayback = modes[mode]
			s.save()
		}
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case !signedIn:
			s.found("", locales.PlaybackSignInSpotify(locales.SettingsTabAccounts()), func() {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.RichText(func() {
					inlineMessage(locales.PlaybackSignInSpotify(mark(0, locales.SettingsTabAccounts())), func(text string) {
						s.linkOf(text, "/settings/accounts")
					})
				}).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Padding(12, 0))
			})
		case s.set.SpotifyPlayback == settings.SpotifyPlaybackHere && spotifyPlaysHere && !sp.Streaming:
			if sp.WebSession {
				s.found("", locales.PlaybackSpotifyWebSessionHint(), func() {
					s.hint(locales.PlaybackSpotifyWebSessionHint())
				})
				break
			}
			busy := s.signingIn == "spotify"
			label := locales.PlaybackSignInAgain()
			if busy {
				label = locales.PlaybackWaitingBrowser()
			}
			title, again := locales.PlaybackSignInAgainTitle(), locales.PlaybackSignInAgainBody()
			s.found(title, again, func() {
				s.alert(title, again, func() {
					// TODO(mygo 1.0): this handler changes s.notes, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					s.button("spotify-again", label, true).Disabled(busy).OnClick(func() {
						s.notes = append(s.notes, notice(locales.PlaybackFinishSignIn()))
						s.account("spotify", locales.PlaybackSignedInSpotify(), func(ctx context.Context) error {
							_, err := s.svc.Accounts.SpotifyLogin(ctx)
							return err
						})
					})
				}).Style(style.Margin(12, 0))
			})
		case s.set.SpotifyPlayback == settings.SpotifyPlaybackConnect:
			s.deviceRow()
		}
		s.hint(spotifyLossless(s.set.SpotifyPlayback))
	})
}

// spotifyLossless tells how Spotify's lossless audio plays with the way
// Spotify tracks play, mode: Spotify streams it to its own apps and some
// Connect devices alone, so only On Spotify Connect plays it.
func spotifyLossless(mode settings.SpotifyPlayback) string {
	if mode == settings.SpotifyPlaybackConnect {
		return locales.PlaybackLosslessConnect()
	}
	return locales.PlaybackLosslessOther()
}

// deviceRow chooses the Spotify Connect device that plays Spotify tracks.
func (s *shell) deviceRow() {
	s.row(locales.PlaybackDevice(), locales.PlaybackDeviceDesc(), func() {
		devices := fetch(s, "devices", s.svc.Player.Devices)
		labels, ids := []string{locales.PlaybackActiveDevice()}, []string{""}
		for _, d := range devices.value {
			labels, ids = append(labels, d.Name), append(ids, d.ID)
		}
		chosen := locales.PlaybackDeviceMissing()
		if i := slices.Index(ids, s.set.SpotifyDevice); i >= 0 {
			chosen = labels[i]
		}
		// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.selectOf(&chosen, labels).Style(style.Width(220)).Label(locales.PlaybackDevice()).Changed() {
			if i := slices.Index(labels, chosen); i >= 0 {
				s.setDevice(ids[i])
			}
		}
		s.iconButton("devices-again", "refresh", locales.PlaybackLookAgain(), false, 16).OnClick(func() {
			s.forget("devices")
		})
	})
}

// soundRows are the rows of Settings › Playback › Sound, which register
// from their features' files.
const soundRows = "playback › Sound"

func init() { addSettings("playback", 20, (*shell).soundSettings) }

// soundSettings show the rows of the sound.
func (s *shell) soundSettings() {
	s.group(locales.PlaybackSound(), func() { s.settingsOf(soundRows) })
}

func init() { addSettings(soundRows, 10, (*shell).qualityRow) }

// qualityRow chooses between the best audio and smaller streams.
func (s *shell) qualityRow() {
	s.row(locales.PlaybackQuality(), locales.PlaybackQualityDesc(), func() {
		saver := 0
		if s.set.Quality == settings.QualitySaver {
			saver = 1
		}
		if s.segmented("quality", locales.PlaybackQuality(), &saver, locales.PlaybackQualityBest(), locales.PlaybackQualitySaver()) {
			s.set.Quality = settings.QualityBest
			if saver == 1 {
				s.set.Quality = settings.QualitySaver
			}
			s.save()
		}
	}, "best bitrate")
}

func init() { addSettings(soundRows, 12, (*shell).saverOnMobileRow) }

// saverOnMobileRow, on a phone or a tablet, streams at data saver's
// quality over mobile data (#914), as the user asks: a computer's Quality
// alone says.
func (s *shell) saverOnMobileRow() {
	if !onPhone {
		return
	}
	s.row(locales.PlaybackSaverOnMobile(), locales.PlaybackSaverOnMobileDesc(), func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.SaverOnMetered).Label(locales.PlaybackSaverOnMobile()).Changed() {
			s.save()
		}
	}, "cellular metered")
}

func init() { addSettings(soundRows, 60, (*shell).autoplayRow) }

// autoplayRow carries on with a radio as the queue runs out.
func (s *shell) autoplayRow() {
	s.row(locales.PlaybackAutoplay(), locales.PlaybackAutoplayDesc(), func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.Autoplay).Label(locales.PlaybackAutoplay()).Changed() {
			s.save()
		}
	})
}
