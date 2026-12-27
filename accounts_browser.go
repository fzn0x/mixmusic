package main

// The sign-in to YouTube Music through a browser of the user's, opened
// with a profile of its own, made for the sign-in alone (#472): where
// Google refuses the sign-in window, a browser of the user's is one it
// knows.

import (
	"context"
	"errors"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

// youtubeBrowserSignIn is the state of the sign-in through a browser: the
// browsers found, once looked for, and their names; the one chosen; while
// a sign-in waits, the browser's name and what cancels it; and why the
// last try failed.
type youtubeBrowserSignIn struct {
	looked   bool
	browsers []app.YouTubeBrowser
	names    []string
	chosen   string
	waiting  string
	cancel   context.CancelFunc
	problem  string
}

// youtubeBrowserSignIn offers to sign in to YouTube Music in a browser of
// the user's, of those found; busy is set while a sign-in of YouTube Music
// waits. While this one waits, it can be cancelled.
func (s *shell) youtubeBrowserSignIn(busy bool) {
	yb := &s.youtubeBrowser
	if !yb.looked {
		yb.looked = true
		yb.browsers = s.svc.Accounts.YouTubeSignInBrowsers()
		for _, b := range yb.browsers {
			yb.names = append(yb.names, b.Name)
		}
		if len(yb.names) > 0 {
			yb.chosen = yb.names[0]
		}
	}
	if !s.findable(locales.YoutubeBrowserTitle(), locales.YoutubeBrowserForm(secretWhere()), yb.problem) {
		return
	}
	s.show(func() {
		if yb.problem != "" {
			s.alertMet(locales.YoutubeBrowserDidntSignIn(), yb.problem, nil).Style(style.Margin(12, 0))
		}
		if len(yb.names) == 0 {
			s.row(locales.YoutubeBrowserTitle(), locales.YoutubeBrowserNone(), func() {})
			return
		}
		s.row(locales.YoutubeBrowserTitle(), locales.YoutubeBrowserAbout(), func() {
			chosen := ui.NewSignal(yb.chosen)
			s.selectOf(chosen, yb.names).Key("youtube-sign-in-browser").Style(s.lk.wideField(200)).Label(locales.YoutubeBrowserChoose()).OnChange(func() {
				yb.chosen = chosen.Peek()
				// The sign-in button names it.
				s.touch()
			})
		})
		ui.Row().Style(style.Gap(8), style.Padding(12, 0)).Children(func() {
			waiting := s.signingIn == "youtube-browser"
			label := locales.YoutubeBrowserSignInWith(yb.chosen)
			if waiting {
				label = locales.YoutubeBrowserWaiting(yb.waiting)
			}
			s.button("youtube-browser-in", label, false).Disabled(busy).OnClick(func() {
				s.signInWithBrowser()
			})
			if waiting && yb.cancel != nil {
				s.button("youtube-browser-cancel", locales.LibraryCancel(), false).OnClick(func() {
					if yb.cancel != nil {
						yb.cancel()
					}
				})
			}
		})
		s.hint(locales.YoutubeBrowserHint(secretWhere()))
	})
}

// signInWithBrowser signs in to YouTube Music in the browser chosen,
// beside the main thread. A sign-in that fails says why above the way,
// until the next try, but one the user cancelled; one that works asks for
// the account and channel, when the session has more than one.
func (s *shell) signInWithBrowser() {
	yb := &s.youtubeBrowser
	i := slices.Index(yb.names, yb.chosen)
	if i < 0 {
		return
	}
	b := yb.browsers[i]
	ctx, cancel := context.WithCancel(context.Background())
	s.signingIn = "youtube-browser"
	yb.waiting, yb.cancel, yb.problem = b.Name, cancel, ""
	s.youtubeCookies.problem, s.youtubePick = "", false
	s.tell(notice(locales.YoutubeBrowserSignInNotice(b.Name)))
	s.touch()
	go func() {
		defer cancel()
		_, err := s.svc.Accounts.YouTubeBrowserLogin(ctx, b.ID)
		s.update(func() {
			if s.signingIn == "youtube-browser" {
				s.signingIn = ""
			}
			yb.cancel = nil
			s.touch()
			switch {
			case errors.Is(err, context.Canceled):
				// The user cancelled, which tells itself.
			case err != nil:
				msg := app.ErrorWords(err)
				if msg != "" {
					msg = upperFirst(msg)
				}
				yb.problem = msg
				s.forget("accounts")
			default:
				s.youtubePick = true
				s.tell(notice(locales.YoutubeBrowserSignedIn()))
				s.forgetLoads()
			}
		})
	}()
}

// spotifyBrowserSignIn offers to sign in to Spotify in a browser of the user's
// with an isolated profile to capture the sp_dc web session cookie.
func (s *shell) spotifyBrowserSignIn(busy bool) {
	sb := &s.spotifyBrowser
	if !sb.looked {
		sb.looked = true
		sb.browsers = s.svc.Accounts.YouTubeSignInBrowsers()
		for _, b := range sb.browsers {
			sb.names = append(sb.names, b.Name)
		}
		if len(sb.names) > 0 {
			sb.chosen = sb.names[0]
		}
	}
	if !s.findable(locales.AccountSettingsSpotifyBrowserTitle(), locales.AccountSettingsSpotifyBrowserForm(), sb.problem) {
		return
	}
	s.show(func() {
		if sb.problem != "" {
			s.alertMet(locales.AccountSettingsSpotifyDidntSignIn(), sb.problem, nil).Style(style.Margin(12, 0))
		}
		if len(sb.names) == 0 {
			s.row(locales.AccountSettingsSpotifyBrowserTitle(), locales.YoutubeBrowserNone(), func() {})
			return
		}
		s.row(locales.AccountSettingsSpotifyBrowserTitle(), locales.AccountSettingsSpotifyBrowserAbout(), func() {
			chosen := ui.NewSignal(sb.chosen)
			s.selectOf(chosen, sb.names).Key("spotify-sign-in-browser").Style(s.lk.wideField(200)).Label(locales.YoutubeBrowserChoose()).OnChange(func() {
				sb.chosen = chosen.Peek()
				// The sign-in button names it.
				s.touch()
			})
		})
		ui.Row().Style(style.Gap(8), style.Padding(12, 0)).Children(func() {
			waiting := s.signingIn == "spotify-browser"
			label := locales.AccountSettingsSpotifyBrowserWith(sb.chosen)
			if waiting {
				label = locales.YoutubeBrowserWaiting(sb.waiting)
			}
			s.button("spotify-browser-in", label, false).Disabled(busy).OnClick(func() {
				s.signInSpotifyWithBrowser()
			})
			if waiting && sb.cancel != nil {
				s.button("spotify-browser-cancel", locales.LibraryCancel(), false).OnClick(func() {
					if sb.cancel != nil {
						sb.cancel()
					}
				})
			}
		})
		s.hint(locales.YoutubeBrowserHint(secretWhere()))
	})
}

func (s *shell) signInSpotifyWithBrowser() {
	sb := &s.spotifyBrowser
	i := slices.Index(sb.names, sb.chosen)
	if i < 0 {
		return
	}
	b := sb.browsers[i]
	ctx, cancel := context.WithCancel(context.Background())
	s.signingIn = "spotify-browser"
	sb.waiting, sb.cancel, sb.problem = b.Name, cancel, ""
	s.spotifyCookies.problem, s.spotifyWebProblem = "", ""
	s.tell(notice(locales.AccountSettingsSpotifyBrowserNotice(b.Name)))
	s.touch()
	go func() {
		defer cancel()
		_, err := s.svc.Accounts.SpotifyBrowserLogin(ctx, b.ID)
		s.update(func() {
			if s.signingIn == "spotify-browser" {
				s.signingIn = ""
			}
			sb.cancel = nil
			s.touch()
			switch {
			case errors.Is(err, context.Canceled):
			case err != nil:
				msg := app.ErrorWords(err)
				if msg != "" {
					msg = upperFirst(msg)
				}
				sb.problem = msg
				s.forget("accounts")
			default:
				s.tell(notice(locales.AccountSettingsSignedInSpotify()))
				s.forgetLoads()
			}
		})
	}()
}
