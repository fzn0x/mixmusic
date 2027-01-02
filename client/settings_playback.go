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

// spotifyPlays is how the player plays Spotify tracks, the choice that
// applies with the sign-in (app.PlayerSpotifyPlays), not the one stored:
// signed out, or with a web session that can't stream, In MixMusic plays
// them from YouTube Music, in MixMusic's engine, and so does On Spotify
// Connect with such a web session (#1518). It changes with the settings
// and the sign-in alone (#1516).
func (s *shell) spotifyPlays() settings.SpotifyPlayback { return s.spotifyPlaysOf(s.set) }

// spotifyPlaysOf is spotifyPlays of the settings set: a binding gives it
// s.prefs.Get(), and follows the choice and the sign-in (the accounts'
// load) both.
func (s *shell) spotifyPlaysOf(set settings.Settings) settings.SpotifyPlayback {
	return app.PlayerSpotifyPlays(set.SpotifyPlays(), s.accounts().Spotify)
}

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
		// Through Spotify Soloist, where Spotify has it (#1629).
		if app.SoloistRunsHere() {
			modes = slices.Insert(modes, 1, settings.SpotifyPlaybackSoloist)
			choices = slices.Insert(choices, 1, choice{k.words(locales.PlaybackThroughSoloist()), locales.PlaybackThroughSoloistDesc(), false})
		}
		if onPhone {
			// A phone plays Spotify in the Spotify app or on a Spotify Connect
			// device (#899), never itself: a computer's reason, its webview,
			// isn't a phone's, and named WebKitGTK on Android (#1048).
			modes, choices = modes[1:], choices[1:]
		}
		mode := ui.NewSignal(slices.Index(modes, app.EffectiveSpotifyPlayback(s.set.SpotifyPlayback)))
		s.choices("spotify-mode", locales.PlaybackHowSpotifyPlays(), mode, choices, func() {
			s.set.SpotifyPlayback = modes[mode.Peek()]
			s.save()
			s.touch()
		})
		soloistReady := func() bool { st := soloistStatus(s); return st.Installed && st.Key }
		// Its guide, under the choice, set up or not: its last step is
		// lossless (#1630).
		if s.set.SpotifyPlayback == settings.SpotifyPlaybackSoloist && app.SoloistRunsHere() {
			s.found("", locales.SoloistGuideTitle(), func() {
				ui.Row().Style(style.Margin(4, 0)).Children(func() { s.soloistGuideButton("soloist-guide-playback") })
			})
		}
		switch {
		case s.set.SpotifyPlayback == settings.SpotifyPlaybackSoloist && app.SoloistRunsHere() && !soloistReady():
			s.found("", locales.SoloistSetUpHint(), func() {
				s.hint(locales.SoloistSetUpHint())
			})
		case !signedIn:
			s.found("", locales.PlaybackSignInSpotify(locales.SettingsTabAccounts()), func() {
				s.linkedText(func() {
					inlineMessage(locales.PlaybackSignInSpotify(mark(0, locales.SettingsTabAccounts())), func(text string) {
						s.linkOf(text, "/settings/accounts")
					})
				}).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Padding(12, 0))
			})
		case s.set.SpotifyPlayback == settings.SpotifyPlaybackHere && spotifyPlaysHere && !sp.Streaming,
			s.set.SpotifyPlayback == settings.SpotifyPlaybackConnect && sp.WebSession && !sp.Streaming:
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
					s.button("spotify-again", label, true).Disabled(busy).OnClick(func() {
						s.tell(notice(locales.PlaybackFinishSignIn()))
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
		// A web session plays no lossless audio: Spotify plays nothing to it.
		// Soloist plays it, with steps of its own (#1630).
		if (!sp.WebSession || sp.Streaming) && s.set.SpotifyPlayback != settings.SpotifyPlaybackSoloist {
			s.hint(spotifyLossless(s.set.SpotifyPlayback, app.SoloistRunsHere()))
		}
	})
}

// spotifyLossless tells how Spotify's lossless audio plays with the way
// Spotify tracks play, mode: Spotify streams it to its own apps, Soloist
// and some Connect devices alone, so only On Spotify Connect plays it, and
// In MixMusic through Soloist where it runs, soloist (#1951).
func spotifyLossless(mode settings.SpotifyPlayback, soloist bool) string {
	switch {
	case mode == settings.SpotifyPlaybackConnect:
		return locales.PlaybackLosslessConnect()
	case soloist:
		return locales.PlaybackLosslessSoloist()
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
		first := locales.PlaybackDeviceMissing()
		if i := slices.Index(ids, s.set.SpotifyDevice); i >= 0 {
			first = labels[i]
		}
		chosen := ui.NewSignal(first)
		s.selectOf(chosen, labels).Key("device").Style(s.lk.wideField(220)).Label(locales.PlaybackDevice()).OnChange(func() {
			if i := slices.Index(labels, chosen.Peek()); i >= 0 {
				s.setDevice(ids[i])
			}
		})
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

func init() { addSettings(soundRows, 60, (*shell).autoplayRow) }

// autoplayRow carries on with a radio as the queue runs out.
func (s *shell) autoplayRow() {
	s.row(locales.PlaybackAutoplay(), locales.PlaybackAutoplayDesc(), func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.Autoplay }, locales.PlaybackAutoplay()).Key("autoplay")

	})
}
