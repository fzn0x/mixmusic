package main

import (
	"context"
	"errors"

	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings("accounts", 10, (*shell).accountSettings) }

// accountSettings sign in and out of Spotify, YouTube Music, the user's
// music server (settings_server.go) and Last.fm: of the music services
// shown (services.go).
func (s *shell) accountSettings() {
	st := s.accounts()
	if s.set.SpotifyOn {
		s.spotifyAccount(st.Spotify)
	}
	if s.set.YouTubeMusicOn {
		s.youtubeAccount(st.YouTube)
	}
	s.serverAccount(st.Server)
	s.lastfmAccount(st.Lastfm)
}

type cookieSignInForm struct {
	browsers         []app.YouTubeBrowser
	names            []string
	words            string
	browser, profile string
	pasted, problem  string
}

func (s *shell) spotifyAccount(sp app.SpotifyAccount) {
	c := ui.Current()
	k := &s.lk
	s.group("Spotify", func() {
		if sp.SignedIn && sp.Error == "" {
			who := locales.AccountSettingsSignedIn()
			if sp.Profile != nil {
				who = locales.AccountSettingsSignedInAs(sp.Profile.Name)
			}
			desc := locales.AccountSettingsSpotifyDesc()
			if sp.WebSession {
				desc = locales.AccountSettingsSpotifyWebSignedInDesc()
			}
			s.row(who, desc, func() {
				s.button("spotify-out", locales.AccountSettingsSignOut(), false).OnClick(func() {
					s.signOutOfSpotify()
				})
			}, "sign out, log out")
			method, methodDesc := locales.AccountSettingsSpotifyMethodClientID(), locales.AccountSettingsSpotifyMethodClientIDDesc()
			if sp.WebSession {
				method, methodDesc = locales.AccountSettingsSpotifyMethodWeb(), locales.AccountSettingsSpotifyMethodWebDesc()
			}
			s.row(locales.AccountSettingsSpotifyMethodTitle(), methodDesc, func() {
				// TODO(mygo 1.0): .Background(k.surface2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(k.round(24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Background(k.surface2), style.Radius(k.round(24)), style.Padding(4, 12)).Children(func() {
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(method).Style(style.FontSize(k.smallSize()), style.TextColor(k.text), style.NoWrap(true))
				})
			}, locales.AccountSettingsSpotifyMethodWords())
			return
		}
		if sp.Error != "" {
			why := faultText(sp.Fault, sp.Error)
			s.found(locales.AccountSettingsSpotifyRefused(), why, func() {
				s.alert(locales.AccountSettingsSpotifyRefused(), why, nil).Style(style.Margin(12, 0))
			})
		}
		if !s.spotifyMethodPicked {
			if (sp.Error != "" && !sp.WebSession) || s.set.SpotifyClientID != "" {
				s.spotifyMethod = 1
			} else {
				s.spotifyMethod = 0
			}
		}
		methodDesc := locales.AccountSettingsSpotifyMethodWebDesc()
		if s.spotifyMethod == 1 {
			methodDesc = locales.AccountSettingsSpotifyMethodClientIDDesc()
		}
		s.row(locales.AccountSettingsSpotifyMethodTitle(), methodDesc, func() {
			if s.segmented("spotify-method", locales.AccountSettingsSpotifyMethodTitle(), &s.spotifyMethod,
				locales.AccountSettingsSpotifyMethodWeb(), locales.AccountSettingsSpotifyMethodClientID()) {
				s.spotifyMethodPicked = true
			}
		}, locales.AccountSettingsSpotifyMethodWords())
		busy := strings.HasPrefix(s.signingIn, "spotify")
		if s.spotifyMethod == 0 || s.find.on() {
			// A phone, a tablet or a TV signs in on a page of MixMusic, not in
			// a window (#1401).
			webTitle := deviceWords(locales.AccountSettingsSpotifyWebSignInTitle, locales.AccountSettingsSpotifyWindowTitle)
			s.found(webTitle, locales.AccountSettingsSpotifyWebForm()+" "+s.spotifyWebProblem, func() {
				if s.spotifyWebProblem != "" {
					s.alert(locales.AccountSettingsSpotifyDidntSignIn(), s.spotifyWebProblem, nil).Style(style.Margin(12, 0))
				}
				s.rowOf(webTitle, locales.AccountSettingsSpotifyWebHint(), func() {
					label := locales.AccountSettingsSpotifyWebButton()
					if s.signingIn == "spotify-web" {
						label = deviceWords(locales.AccountSettingsWaitingWindow, locales.AccountSettingsWaitingWindowDevice)
					}
					// TODO(mygo 1.0): this handler changes s.spotifyCookies.problem, s.spotifyWebProblem, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					s.button("spotify-web-in", label, true).Disabled(busy).OnClick(func() {
						s.spotifyCookies.problem, s.spotifyWebProblem = "", ""
						s.spotifySignIn("spotify-web", &s.spotifyWebProblem, func(ctx context.Context) error {
							_, err := s.svc.Accounts.SpotifyWebLogin(ctx)
							return err
						})
					})
					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
					if sp.SignedIn && s.button("spotify-web-out", locales.AccountSettingsSignOut(), false).Disabled(busy).Clicked() {
						s.signOutOfSpotify()
					}
				})
			})
			if onPhone {
				// A phone, a tablet or a TV has no browser to sign in through
				// or import from, nor can its browser copy an sp_dc to paste:
				// a computer's web session comes in their place (#1041). Its
				// window's cookies MixMusic reads itself (#1251).
				s.spotifyComputerSignIn(busy)
			} else {
				s.spotifyBrowserSignIn(busy)
				s.spotifyCookieSignIn(busy)
			}
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if s.spotifyMethod == 1 || s.find.on() {
			// The form shows whole, as its button needs its field.
			s.found(locales.AccountSettingsSpotifySignIn(), locales.AccountSettingsSpotifyForm(), func() {
				if sp.RedirectURI == "" {
					sp.RedirectURI = s.svc.System.Info().RedirectURI
				}
				s.steps(
					func() {
						inlineMessage(locales.AccountSettingsSpotifyStep1(mark(0, locales.AccountSettingsSpotifyDashboard())), func(text string) {
							s.linkOf(text, "https://developer.spotify.com/dashboard")
						})
					},
					func() {
						inlineMessage(locales.AccountSettingsSpotifyRedirect(mark(0, sp.RedirectURI), mark(1, locales.AccountSettingsCopy())),
							func(text string) { ui.Text(text).Style(style.Font(monospace())) },
							func(text string) {
								// TODO(mygo 1.0): this handler changes s.notes, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
								s.linkOf(text, "").OnClick(func() {
									c.WriteClipboard(sp.RedirectURI)
									s.notes = append(s.notes, notice(locales.AccountSettingsCopiedRedirect()))
								})
							})
					},
					func() {
						ui.Text(locales.AccountSettingsSpotifyUsers())
					},
					func() { ui.Text(locales.AccountSettingsSpotifyPaste()) },
				)
				var clientID *draft
				s.row(locales.AccountsClientID(), "", func() {
					var in ui.Element
					in, clientID = s.settingInput("client-id", s.set.SpotifyClientID, func(id string) {
						s.set.SpotifyClientID = id
						s.save()
					})
					// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
					in.Placeholder(locales.AccountSettingsCharsPlaceholder()).Width(260).Label(locales.AccountsClientID())
				})
				label := locales.AccountSettingsSignInSpotify()
				if s.signingIn == "spotify" {
					label = deviceWords(locales.AccountSettingsWaitingBrowser, locales.AccountSettingsWaitingWindowDevice)
				}
				ui.Row().Style(style.Gap(8), style.Padding(12, 0)).Children(func() {
					// The Client ID's draft, which its row's control made, unless
					// the search of the settings left the row out.
					id := s.set.SpotifyClientID
					if clientID == nil {
						clientID = s.drafts["client-id"]
					}
					if clientID != nil {
						id = strings.TrimSpace(clientID.text)
					}
					// TODO(mygo 1.0): this handler changes s.set.SpotifyClientID, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					s.button("spotify-in", label, true).Disabled(busy || id == "").OnClick(func() {
						if id != s.set.SpotifyClientID {
							s.set.SpotifyClientID = id
							s.save()
						}
						if !onPhone {
							// A phone's page of MixMusic is already in front.
							s.notes = append(s.notes, notice(locales.AccountSettingsFinishSpotify()))
						}
						s.account("spotify", locales.AccountSettingsSignedInSpotify(), func(ctx context.Context) error {
							_, err := s.svc.Accounts.SpotifyLogin(ctx)
							return err
						})
					})
					// A sign-in Spotify refused stays until the user drops it: every
					// request of Spotify fails meanwhile.
					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
					if sp.SignedIn && s.button("spotify-out", locales.AccountSettingsSignOut(), false).Disabled(busy).Clicked() {
						s.signOutOfSpotify()
					}
				})
				s.hint(locales.AccountSettingsSpotifyHint())
			})
		}
	})
}

func (s *shell) spotifyCookieSignIn(busy bool) {
	k, sc := &s.lk, &s.spotifyCookies
	// A computer's alone: a phone reads no browser's cookies (#1210), nor
	// can its browser copy an sp_dc to paste (#1217).
	if sc.browsers == nil {
		sc.browsers = s.svc.Accounts.YouTubeBrowsers()
		for _, b := range sc.browsers {
			sc.names = append(sc.names, b.Name)
		}
		if len(sc.names) > 0 {
			sc.browser = sc.names[0]
		}
		sc.words = strings.Join(sc.names, " ")
	}
	if !s.findable(locales.AccountSettingsSpotifyCookieTitle(), locales.AccountSettingsSpotifyCookieForm(), sc.words, sc.problem) {
		return
	}
	s.show(func() {
		if sc.problem != "" {
			s.alert(locales.AccountSettingsSpotifyDidntSignIn(), sc.problem, nil).Style(style.Margin(12, 0))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(sc.names) > 0 {
			s.row(locales.AccountSettingsSpotifyImportTitle(), locales.AccountSettingsSpotifyImportDesc(), func() {
				// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
				s.selectOf(&sc.browser, sc.names).Style(style.Width(200)).Label(locales.AccountSettingsYouTubeBrowser())
			})
			s.row(locales.AccountSettingsYouTubeProfileTitle(), locales.AccountSettingsYouTubeProfileDesc(), func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep sc.profile in a *ui.Signal and pass it
				keyboard(ui.TextInput(&sc.profile).Key("spotify-profile"), fieldCode).Placeholder(k.sentence(locales.AccountSettingsYouTubeProfilePlaceholder())).Style(style.Width(260)).Label(locales.AccountSettingsYouTubeProfileTitle())
			})
			ui.Row().Style(style.Padding(12, 0)).Children(func() {
				label := locales.AccountSettingsSpotifyImportButton()
				if s.signingIn == "spotify-import" {
					label = locales.AccountSettingsYouTubeImporting()
				}
				s.button("spotify-import", label, false).Disabled(busy).OnClick(func() {
					browserID, profile := "", sc.profile
					if i := slices.Index(sc.names, sc.browser); i >= 0 {
						browserID = sc.browsers[i].ID
					}
					s.spotifySignIn("spotify-import", &sc.problem, func(ctx context.Context) error {
						_, err := s.svc.Accounts.SpotifyImportCookies(ctx, browserID, profile)
						return err
					})
				})
			})
			s.hint(locales.AccountSettingsSpotifyImportHint())
		}
		ui.Column().Style(style.Gap(8), style.Padding(14, 0)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.AccountSettingsSpotifyPasteSPDCTitle()).Style(style.FontSize(k.bodySize()))
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.AccountSettingsSpotifyPasteSPDCDesc()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(720))
			// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep sc.pasted in a *ui.Signal and pass it
			// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
			keyboard(ui.TextArea(&sc.pasted).Key("spotify-spdc"), fieldCode).Placeholder("sp_dc=…").Style(style.Height(88), style.MaxWidth(720)).Label(locales.AccountSettingsSpotifyPasteSPDCLabel()).
				HandleInput(s.scrollsInside)
			label := locales.AccountSettingsSpotifyPasteSPDCButton()
			if s.signingIn == "spotify-spdc" {
				label = locales.AccountSettingsYouTubeSigningIn()
			}
			// TODO(mygo 1.0): this handler changes sc.pasted, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			s.button("spotify-spdc-in", label, false).Disabled(busy || strings.TrimSpace(sc.pasted) == "").OnClick(func() {
				pasted := sc.pasted
				sc.pasted = ""
				s.spotifySignIn("spotify-spdc", &sc.problem, func(ctx context.Context) error {
					_, err := s.svc.Accounts.SpotifyPasteSPDC(ctx, pasted)
					return err
				})
			})
		})
	})
}

func (s *shell) spotifySignIn(kind string, problem *string, do func(ctx context.Context) error) {
	s.signingIn = kind
	*problem = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		err := do(ctx)
		s.update(func() {
			if s.signingIn == kind {
				s.signingIn = ""
			}
			if err != nil {
				msg := app.ErrorWords(err)
				if msg != "" && !strings.HasPrefix(msg, "yt-dlp") {
					msg = upperFirst(msg)
				}
				*problem = msg
				s.forget("accounts")
				return
			}
			s.spotifyWebProblem = ""
			s.spotifyCookies.problem = ""
			s.spotifyBrowser.problem = ""
			s.notes = append(s.notes, notice(locales.AccountSettingsSignedInSpotify()))
			clear(s.loads)
		})
	}()
}

// signOutOfSpotify asks, then has MixMusic forget the Spotify sign-in.
func (s *shell) signOutOfSpotify() {
	s.ask(locales.AccountSettingsSpotifySignOutTitle(), locales.AccountSettingsSpotifySignOutBody(), locales.AccountSettingsSignOut(), func() {
		s.account("", "", func(context.Context) error { return s.svc.Accounts.SpotifyLogout() })
	})
}

func (s *shell) youtubeAccount(yt app.YouTubeAccount) {
	s.group("YouTube Music", func() {
		// The country of its content ends the group, signed in or out,
		// whichever way the rows of the sign-in end.
		defer s.youtubeCountryRow()
		if !yt.SignedIn {
			s.youtubeAdd = youtubeAdding{}
			s.youtubeSignInWays()
			return
		}
		if yt.Error != "" {
			again := locales.AccountSettingsYouTubeAgain(faultText(yt.Fault, yt.Error))
			s.found(locales.AccountSettingsYouTubeRefused(), again, func() {
				s.alert(locales.AccountSettingsYouTubeRefused(), again, nil).Style(style.Margin(12, 0))
			})
		}
		s.youtubeSessions(yt)
		s.youtubeChannels()
		s.row(locales.AccountSettingsYouTubeHistoryTitle(), locales.AccountSettingsYouTubeHistoryDesc(), func() {
			// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.switchOf(&s.set.YouTubeHistory).Label(locales.AccountSettingsYouTubeHistoryLabel()).Changed() {
				s.save()
			}
		})
	})
}

// youtubeSignInWays are the ways to sign in to YouTube Music: signed out,
// and once add account was chosen, signed in (#684).
func (s *shell) youtubeSignInWays() {
	// One sign-in at a time, of the three ways.
	busy := strings.HasPrefix(s.signingIn, "youtube")
	s.found(locales.AccountSettingsYouTubeSignInTitle(), locales.AccountSettingsYouTubeForm(secretWhere()), func() {
		// The hint tells of yt-dlp, which a phone has none of.
		if !onPhone {
			s.hint(locales.AccountSettingsYouTubeHint())
		}
		label := locales.AccountSettingsYouTubeSignInButton()
		if s.signingIn == "youtube" {
			label = deviceWords(locales.AccountSettingsWaitingWindow, locales.AccountSettingsWaitingWindowDevice)
		}
		// TODO(mygo 1.0): this handler changes s.youtubeCookies.problem, s.youtubePick, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.button("youtube-in", label, true).Disabled(busy).OnClick(func() {
			s.youtubeCookies.problem, s.youtubePick = "", false
			s.account("youtube", locales.AccountSettingsYouTubeSignedIn(), func(ctx context.Context) error {
				_, err := s.svc.Accounts.YouTubeLogin(ctx)
				return err
			})
		})
		s.hint(deviceWords(func() string { return locales.AccountSettingsYouTubeSession(secretWhere()) },
			func() string { return locales.AccountSettingsYouTubeSessionDevice(secretWhere()) }))
	})
	if onPhone {
		// A phone reads no browser's session, and its browser can't copy a
		// Cookie header to paste: a computer's sign-in comes in their place
		// (#901). Its window's cookies MixMusic reads itself (#1398).
		s.youtubeComputerSignIn(busy)
		return
	}
	s.youtubeBrowserSignIn(busy)
	s.youtubeCookieSignIn(busy)
}

// youtubeCookieSignIn signs in to YouTube Music with the session of a
// browser the user signed in with, or with a Cookie header they paste:
// where the sign-in window can't open, or Google refuses it. busy is set
// while a sign-in waits. The search of the settings shows the two ways
// whole, with why the last try failed: the buttons need the fields. A
// computer's alone: a phone has neither (#1216).
func (s *shell) youtubeCookieSignIn(busy bool) {
	k, yc := &s.lk, &s.youtubeCookies
	if yc.browsers == nil {
		yc.browsers = s.svc.Accounts.YouTubeBrowsers()
		for _, b := range yc.browsers {
			yc.names = append(yc.names, b.Name)
		}
		yc.browser = yc.names[0]
		yc.words = strings.Join(yc.names, " ")
	}
	if !s.findable(locales.AccountSettingsYouTubeCookieTitle(), locales.AccountSettingsYouTubeCookieForm(secretWhere()), yc.words, yc.problem) {
		return
	}
	s.show(func() {
		if yc.problem != "" {
			s.alert(locales.AccountSettingsYouTubeDidntSignIn(), yc.problem, nil).Style(style.Margin(12, 0))
		}
		s.row(locales.AccountSettingsYouTubeImportTitle(), locales.AccountSettingsYouTubeImportDesc(), func() {
			// Wide enough for "Chromium (Flatpak)".
			// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
			s.selectOf(&yc.browser, yc.names).Style(style.Width(200)).Label(locales.AccountSettingsYouTubeBrowser())
		})
		s.row(locales.AccountSettingsYouTubeProfileTitle(), locales.AccountSettingsYouTubeProfileDesc(), func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep yc.profile in a *ui.Signal and pass it
			keyboard(ui.TextInput(&yc.profile).Key("youtube-profile"), fieldCode).Placeholder(k.sentence(locales.AccountSettingsYouTubeProfilePlaceholder())).Style(style.Width(260)).Label(locales.AccountSettingsYouTubeProfileTitle())
		})
		ui.Row().Style(style.Padding(12, 0)).Children(func() {
			label := locales.AccountSettingsYouTubeImportButton()
			if s.signingIn == "youtube-import" {
				label = locales.AccountSettingsYouTubeImporting()
			}
			s.button("youtube-import", label, false).Disabled(busy).OnClick(func() {
				browser, profile := "", yc.profile
				if i := slices.Index(yc.names, yc.browser); i >= 0 {
					browser = yc.browsers[i].ID
				}
				s.youtubeSignIn("youtube-import", func(ctx context.Context) error {
					_, err := s.svc.Accounts.YouTubeImportCookies(ctx, browser, profile)
					return err
				})
			})
		})
		s.hint(locales.AccountSettingsYouTubeImportHint(secretWhere()))
		ui.Column().Style(style.Gap(8), style.Padding(14, 0)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.AccountSettingsYouTubePasteTitle()).Style(style.FontSize(k.bodySize()))
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.AccountSettingsYouTubePasteDesc()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(720))
			// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep yc.pasted in a *ui.Signal and pass it
			// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
			keyboard(ui.TextArea(&yc.pasted).Key("youtube-cookies"), fieldCode).Placeholder("SAPISID=…; SID=…").Style(style.Height(88), style.MaxWidth(720)).Label(locales.AccountSettingsYouTubeCookieLabel()).
				HandleInput(s.scrollsInside)
			label := locales.AccountSettingsYouTubePasteButton()
			if s.signingIn == "youtube-paste" {
				label = locales.AccountSettingsYouTubeSigningIn()
			}
			// TODO(mygo 1.0): this handler changes yc.pasted, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			s.button("youtube-paste", label, false).Disabled(busy || strings.TrimSpace(yc.pasted) == "").OnClick(func() {
				pasted := yc.pasted
				yc.pasted = "" // it holds the session: it stays no longer than this try
				s.youtubeSignIn("youtube-paste", func(ctx context.Context) error {
					_, err := s.svc.Accounts.YouTubePasteCookies(ctx, pasted)
					return err
				})
			})
		})
		s.hint(locales.AccountSettingsYouTubePasteHint())
	})
}

// youtubeSignIn signs in to YouTube Music with cookies beside the main
// thread, as do says, while kind says which way waits. A sign-in that
// fails says why above the ways, until the next try; one that works asks
// for the account and channel, when the session has more than one.
func (s *shell) youtubeSignIn(kind string, do func(ctx context.Context) error) {
	s.signingIn, s.youtubeCookies.problem = kind, ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		err := do(ctx)
		s.update(func() {
			if s.signingIn == kind {
				s.signingIn = ""
			}
			if err != nil {
				// A sentence of the alert, but yt-dlp's name as it is.
				msg := app.ErrorWords(err)
				if msg != "" && !strings.HasPrefix(msg, "yt-dlp") {
					msg = upperFirst(msg)
				}
				s.youtubeCookies.problem = msg
				s.forget("accounts")
				return
			}
			s.youtubePick = true
			s.notes = append(s.notes, notice(locales.AccountSettingsYouTubeSignedIn()))
			clear(s.loads)
		})
	}()
}

// youtubeChannels chooses the account and channel YouTube Music is used
// as, of every session kept (#684), when they have more than one, or when
// the one used is no longer of its session. Those of a session YouTube
// ended stay listed, and say so.
func (s *shell) youtubeChannels() {
	// The search of the settings finds the row by what it says, whichever
	// it says, without asking YouTube for the session's channels.
	words := locales.AccountSettingsYouTubeChannelTitle() + " " + locales.AccountSettingsYouTubeChannelAbout() + " " + locales.AccountSettingsYouTubeAccountTitle() + " " + locales.AccountSettingsYouTubeAccountAbout()
	if _, asked := s.loads["channels"]; !asked && !s.findable("", "", words) {
		return
	}
	list := fetch(s, "channels", s.svc.Accounts.YouTubeChannels).value
	current := slices.IndexFunc(list, func(ch app.YouTubeChannel) bool { return ch.Current })
	live := slices.ContainsFunc(list, func(ch app.YouTubeChannel) bool { return !ch.Ended })
	if !live || len(list) < 2 && current >= 0 {
		return
	}
	// The session in use ended: the alert above tells, rather than this row.
	inUseEnded := slices.ContainsFunc(list, func(ch app.YouTubeChannel) bool { return ch.Ended && ch.Session == s.youtubeInUseSession() })
	accounts := slices.ContainsFunc(list, func(ch app.YouTubeChannel) bool { return ch.Email != list[0].Email })
	labels := make([]string, len(list))
	chosen := ""
	for i, ch := range list {
		labels[i] = ch.Name
		if ch.Handle != "" {
			labels[i] += " (" + ch.Handle + ")"
		}
		if accounts && ch.Email != "" {
			labels[i] += " · " + ch.Email
		}
		switch {
		case ch.Ended:
			labels[i] += " · " + locales.AccountSettingsYouTubeEnded()
		case ch.Unswitchable:
			labels[i] += " · " + locales.AccountSettingsYouTubeUnswitchable()
		}
		if i == current {
			chosen = labels[i]
		}
	}
	title, about := locales.AccountSettingsYouTubeChannelTitle(), locales.AccountSettingsYouTubeChannelAbout()
	if accounts {
		title, about = locales.AccountSettingsYouTubeAccountTitle(), locales.AccountSettingsYouTubeAccountAbout()
	}
	switch {
	case current < 0 && !inUseEnded:
		about = locales.AccountSettingsYouTubeNoAccount()
	case s.youtubePick:
		about = locales.AccountSettingsYouTubeMultiple()
	}
	s.row(title, about, func() {
		// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.selectOf(&chosen, labels).Style(style.Width(260)).Label(title).Changed() {
			switch i := slices.Index(labels, chosen); {
			case i < 0:
			case list[i].Unswitchable:
				// It stays listed, and the one used stays chosen.
				s.notes = append(s.notes, noticeOf(errors.New(locales.AccountSettingsYouTubeSwitchNamed(list[i].Name))))
			case list[i].Ended:
				s.notes = append(s.notes, noticeOf(errors.New(locales.AccountSettingsYouTubeAgain(locales.ErrorYouTubeSessionRejected()))))
			default:
				s.useYouTubeChannel(list[i])
			}
		}
	}, words)
}

// waitingText says how many plays wait to be sent to a scrobbling
// service, by the word it names them by: "scrobble" or "listen".
func waitingText(n int, word, service string) string {
	if word == "listen" {
		return locales.AccountSettingsWaitingListens(n, service)
	}
	return locales.AccountSettingsWaitingScrobbles(n, service)
}

// lastfmExpiredText tells what to do when Last.fm refuses the connection.
func lastfmExpiredText(lf app.LastfmAccount) string {
	text := locales.AccountSettingsLastfmAgain()
	if lf.Waiting > 0 {
		text += " " + locales.AccountSettingsLastfmWaiting(lf.Waiting)
	}
	return text
}

// lastfmOtherText asks what becomes of the waiting scrobbles when another
// Last.fm user approved the new connection.
func lastfmOtherText(lf app.LastfmAccount) string {
	return locales.AccountSettingsLastfmOther(lf.Waiting, lf.Name, lf.Other)
}

// lastfmDisconnectText is the question disconnecting asks.
func lastfmDisconnectText(lf app.LastfmAccount) string {
	text := locales.AccountSettingsDisconnectAskBody()
	if lf.Waiting > 0 {
		text += " " + locales.AccountSettingsLastfmDropped(lf.Waiting)
	}
	return text
}

func (s *shell) lastfmAccount(lf app.LastfmAccount) {
	s.group("Last.fm", func() {
		if lf.Connected {
			if lf.Other != "" {
				title, text := locales.AccountSettingsLastfmSendTitle(lf.Other), lastfmOtherText(lf)
				s.found(title, text, func() {
					s.alert(title, text, func() {
						s.button("lastfm-send", locales.AccountSettingsLastfmSend(), true).OnClick(func() {
							s.account("", locales.AccountSettingsConnectedLastfm(), func(ctx context.Context) error { return s.svc.Accounts.LastfmResolve(ctx, true) })
						})
						s.button("lastfm-drop", locales.AccountSettingsLastfmDrop(), false).OnClick(func() {
							s.account("", locales.AccountSettingsConnectedLastfm(), func(ctx context.Context) error { return s.svc.Accounts.LastfmResolve(ctx, false) })
						})
					}).Style(style.Margin(12, 0))
				})
			} else if lf.Expired {
				title := locales.AccountSettingsLastfmGone()
				text := lastfmExpiredText(lf)
				s.found(title, text, func() {
					s.alert(title, text, func() {
						busy := s.signingIn == "lastfm"
						label := locales.AccountSettingsLastfmConnectAgain()
						if busy {
							label = locales.AccountSettingsWaitingLastfm()
						}
						// TODO(mygo 1.0): this handler changes s.notes, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
						s.button("lastfm-again", label, true).Disabled(busy).OnClick(func() {
							s.notes = append(s.notes, notice(locales.AccountSettingsApproveLastfm()))
							s.account("lastfm", locales.AccountSettingsConnectedLastfm(), func(ctx context.Context) error { return s.svc.Accounts.LastfmReconnect(ctx) })
						})
					}).Style(style.Margin(12, 0))
				})
			}
			s.row(locales.AccountSettingsScrobblingAs(lf.Name), locales.AccountSettingsScrobbleDesc(), func() {
				// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				if s.switchOf(&s.set.Scrobbling).Label(locales.AccountSettingsScrobbleSwitch()).Changed() {
					s.save()
				}
			})
			if lf.Waiting > 0 && !lf.Expired && lf.Other == "" {
				s.hint(waitingText(lf.Waiting, "scrobble", "Last.fm"))
			}
			s.row(locales.AccountSettingsLastfmNowPlaying(), locales.AccountSettingsLastfmNowPlayingDesc(), func() {
				// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				if s.switchOf(&s.set.LastfmNowPlaying).Label(locales.AccountSettingsLastfmNowPlayingLabel()).Changed() {
					s.save()
				}
			}, "now playing update profile scrobble")
			s.row(locales.AccountSettingsLastfmLoves(), locales.AccountSettingsLastfmLovesDesc(), func() {
				// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				if s.switchOf(&s.set.LastfmLoves).Label(locales.AccountSettingsLastfmLovesLabel()).Changed() {
					s.save()
				}
			})
			s.found(locales.AccountSettingsDisconnect(), "sign out log out of Last.fm", func() {
				ui.Row().Style(style.Padding(12, 0)).Children(func() {
					s.button("lastfm-out", locales.AccountSettingsDisconnect(), false).OnClick(func() {
						s.ask(locales.AccountSettingsDisconnectAskTitle(), lastfmDisconnectText(lf), locales.AccountSettingsDisconnect(), func() {
							s.account("", "", func(ctx context.Context) error { return s.svc.Accounts.LastfmLogout(ctx) })
						})
					})
				})
			})
			return
		}
		// The form shows whole, as its button needs its fields.
		s.found(locales.AccountSettingsConnectLastfm(), locales.AccountSettingsLastfmForm(secretWhere()), func() {
			// Last.fm asks for Pro to make a key: say so before the steps.
			// TODO(mygo 1.0): .FontSize(s.lk.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.AccountSettingsLastfmPro()).Style(style.FontSize(s.lk.bodySize()), style.MaxWidth(720), style.Padding(12, 0))
			s.steps(
				func() {
					inlineMessage(locales.AccountSettingsLastfmStep1(mark(0, "last.fm/api/account/create")), func(text string) {
						s.linkOf(text, "https://www.last.fm/api/account/create")
					})
				},
				func() {
					inlineMessage(locales.AccountSettingsLastfmStep2(mark(0, "last.fm/api/accounts")), func(text string) {
						s.linkOf(text, "https://www.last.fm/api/accounts")
					})
				},
				func() { ui.Text(locales.AccountSettingsLastfmStep3()) },
				func() { ui.Text(locales.AccountSettingsLastfmStep4()) },
			)
			ui.Row().Style(style.Padding(4, 0)).Children(func() {
				s.button("lastfm-open", locales.AccountSettingsLastfmOpenPage(), false).OnClick(func() {
					s.openExternal("https://www.last.fm/api/account/create")
				})
			})
			// A block copied whole from Last.fm's page fills both boxes.
			s.lastfmKey, s.lastfmSecret = app.SplitLastfmKeys(s.lastfmKey, s.lastfmSecret)
			s.row(locales.AccountSettingsAPIKey(), "", func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep s.lastfmKey in a *ui.Signal and pass it
				keyboard(ui.TextInput(&s.lastfmKey).Key("lastfm-key"), fieldCode).Placeholder(locales.AccountSettingsCharsPlaceholder()).Style(style.Width(260)).Label(locales.AccountSettingsAPIKey())
			})
			s.row(locales.AccountSettingsSharedSecret(), "", func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep s.lastfmSecret in a *ui.Signal and pass it
				keyboard(ui.TextInput(&s.lastfmSecret).Key("lastfm-secret"), fieldCode).Password(true).Placeholder(locales.AccountSettingsCharsPlaceholder()).Style(style.Width(260)).Label(locales.AccountSettingsSharedSecret())
			})
			busy := s.signingIn == "lastfm"
			label := locales.AccountSettingsConnectButton()
			if busy {
				label = locales.AccountSettingsWaitingLastfm()
			}
			ui.Row().Style(style.Padding(12, 0)).Children(func() {
				key, secret := app.SplitLastfmKeys(s.lastfmKey, s.lastfmSecret)
				s.button("lastfm-in", label, true).Disabled(busy || key == "" || secret == "").OnClick(func() {
					s.notes = append(s.notes, notice(locales.AccountSettingsApproveLastfm()))
					s.account("lastfm", locales.AccountSettingsConnectedLastfm(), func(ctx context.Context) error {
						_, err := s.svc.Accounts.LastfmLogin(ctx, key, secret)
						return err
					})
				})
			})
			s.hint(locales.AccountSettingsLastfmHint(secretWhere()))
		})
	})
}

// steps lists what the user does, in order: paragraphs, which may hold
// links.
func (s *shell) steps(steps ...func()) {
	k := &s.lk
	ui.Column().Style(style.Gap(8), style.Padding(12, 0)).Children(func() {
		for i, step := range steps {
			ui.Row().Style(style.Gap(10), style.Align(style.Start)).Children(func() {
				// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("%d.", i+1).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted), style.Width(20), style.NoShrink(true))
				// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.RichText(func() { step() }).Style(style.FontSize(k.bodySize()), style.Grow(1), style.MinWidth(0))
			})
		}
	})
}

// account signs in or out beside the main thread, while kind, if any, says
// what waits; then it tells how it went, and the pages ask again for what
// they show, which the accounts change.
func (s *shell) account(kind, done string, do func(ctx context.Context) error) {
	s.signingIn = kind
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		err := do(ctx)
		s.update(func() {
			if s.signingIn == kind {
				s.signingIn = ""
			}
			if err != nil {
				s.notes = append(s.notes, wordsNotice(err))
				s.forget("accounts")
				return
			}
			if done != "" {
				s.notes = append(s.notes, notice(done))
			}
			if kind == "lastfm" {
				s.lastfmSecret = ""
			}
			clear(s.loads)
		})
	}()
}

// faultText is fault, the error a state's text tells of, as the windows
// show it, or text when the state has no fault, as one read from a
// window's earlier state.
func faultText(fault error, text string) string {
	if fault != nil {
		return errorText(fault)
	}
	return text
}
