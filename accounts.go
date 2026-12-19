package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings("accounts", 10, (*shell).accountSettings) }

// accountSettings sign in and out of Spotify, YouTube Music, the user's
// music server (settings_server.go) and Last.fm: of the music services
// shown (services.go).
func (s *shell) accountSettings(c *ui.Context) {
	st := s.accounts()
	if s.set.SpotifyOn {
		s.spotifyAccount(c, st.Spotify)
	}
	if s.set.YouTubeMusicOn {
		s.youtubeAccount(c, st.YouTube)
	}
	s.serverAccount(c, st.Server)
	s.lastfmAccount(c, st.Lastfm)
}

type cookieSignInForm struct {
	browsers         []app.YouTubeBrowser
	names            []string
	words            string
	browser, profile string
	pasted, problem  string
}

func (s *shell) spotifyAccount(c *ui.Context, sp app.SpotifyAccount) {
	k := &s.lk
	s.group(c, "Spotify", func() {
		if sp.SignedIn && sp.Error == "" {
			who := locales.AccountSettingsSignedIn()
			if sp.Profile != nil {
				who = locales.AccountSettingsSignedInAs(sp.Profile.Name)
			}
			desc := locales.AccountSettingsSpotifyDesc()
			if sp.WebSession {
				desc = locales.AccountSettingsSpotifyWebSignedInDesc()
			}
			s.row(c, who, desc, func() {
				if s.button(c, "spotify-out", locales.AccountSettingsSignOut(), false).Clicked() {
					s.signOutOfSpotify()
				}
			}, "sign out, log out")
			method, methodDesc := locales.AccountSettingsSpotifyMethodClientID(), locales.AccountSettingsSpotifyMethodClientIDDesc()
			if sp.WebSession {
				method, methodDesc = locales.AccountSettingsSpotifyMethodWeb(), locales.AccountSettingsSpotifyMethodWebDesc()
			}
			s.row(c, locales.AccountSettingsSpotifyMethodTitle(), methodDesc, func() {
				ui.Row(c).Background(k.surface2).Radius(k.round(24)).Padding(4, 12).Children(func() {
					ui.Text(c, method).FontSize(k.smallSize()).TextColor(k.text).NoWrap()
				})
			}, locales.AccountSettingsSpotifyMethodWords())
			return
		}
		if sp.Error != "" {
			why := faultText(sp.Fault, sp.Error)
			s.found(c, locales.AccountSettingsSpotifyRefused(), why, func() {
				s.alert(c, locales.AccountSettingsSpotifyRefused(), why, nil).Margin(12, 0)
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
		s.row(c, locales.AccountSettingsSpotifyMethodTitle(), methodDesc, func() {
			if s.segmented(c, "spotify-method", locales.AccountSettingsSpotifyMethodTitle(), &s.spotifyMethod,
				locales.AccountSettingsSpotifyMethodWeb(), locales.AccountSettingsSpotifyMethodClientID()) {
				s.spotifyMethodPicked = true
			}
		}, locales.AccountSettingsSpotifyMethodWords())
		busy := strings.HasPrefix(s.signingIn, "spotify")
		if onPhone {
			// Why a phone signs in from a computer or by a Client ID, first:
			// before the ways, and the Client ID's fields (#1212).
			s.hint(c, locales.AccountSettingsSpotifyPhoneWhy())
		}
		if (s.spotifyMethod == 0 || s.find.on()) && onPhone {
			// A phone's web view reads no cookies, so its own sign-in window
			// never got the web session, and it has no browser to sign in
			// through or import from: a computer's web session comes in their
			// place (#1041). Nor can its browser copy an sp_dc to paste:
			// without a computer, a phone signs in by its Client ID (#1217).
			if s.spotifyWebProblem != "" {
				s.found(c, locales.AccountSettingsSpotifyDidntSignIn(), s.spotifyWebProblem, func() {
					s.alert(c, locales.AccountSettingsSpotifyDidntSignIn(), s.spotifyWebProblem, nil).Margin(12, 0)
				})
			}
			s.spotifyComputerSignIn(c, busy)
		} else if s.spotifyMethod == 0 || s.find.on() {
			s.found(c, locales.AccountSettingsSpotifyWebSignInTitle(), locales.AccountSettingsSpotifyWebForm()+" "+s.spotifyWebProblem, func() {
				if s.spotifyWebProblem != "" {
					s.alert(c, locales.AccountSettingsSpotifyDidntSignIn(), s.spotifyWebProblem, nil).Margin(12, 0)
				}
				s.rowOf(c, locales.AccountSettingsSpotifyWebSignInTitle(), locales.AccountSettingsSpotifyWebHint(), func() {
					label := locales.AccountSettingsSpotifyWebButton()
					if s.signingIn == "spotify-web" {
						label = deviceWords(locales.AccountSettingsWaitingWindow, locales.AccountSettingsWaitingWindowDevice)
					}
					if s.button(c, "spotify-web-in", label, true).Disabled(busy).Clicked() {
						s.spotifyCookies.problem, s.spotifyWebProblem = "", ""
						s.spotifySignIn("spotify-web", &s.spotifyWebProblem, func(ctx context.Context) error {
							_, err := s.svc.Accounts.SpotifyWebLogin(ctx)
							return err
						})
					}
					if sp.SignedIn && s.button(c, "spotify-web-out", locales.AccountSettingsSignOut(), false).Disabled(busy).Clicked() {
						s.signOutOfSpotify()
					}
				})
			})
			s.spotifyBrowserSignIn(c, busy)
			s.spotifyCookieSignIn(c, busy)
		}
		if s.spotifyMethod == 1 || s.find.on() {
			// The form shows whole, as its button needs its field.
			s.found(c, locales.AccountSettingsSpotifySignIn(), locales.AccountSettingsSpotifyForm(), func() {
				if sp.RedirectURI == "" {
					sp.RedirectURI = s.svc.System.Info().RedirectURI
				}
				s.steps(c,
					func() {
						inlineMessage(c, locales.AccountSettingsSpotifyStep1(mark(0, locales.AccountSettingsSpotifyDashboard())), func(text string) {
							s.linkOf(c, text, "https://developer.spotify.com/dashboard")
						})
					},
					func() {
						inlineMessage(c, locales.AccountSettingsSpotifyRedirect(mark(0, sp.RedirectURI), mark(1, locales.AccountSettingsCopy())),
							func(text string) { ui.Text(c, text).Font(monospace()) },
							func(text string) {
								if s.linkOf(c, text, "").Clicked() {
									c.WriteClipboard(sp.RedirectURI)
									s.notes = append(s.notes, notice(locales.AccountSettingsCopiedRedirect()))
								}
							})
					},
					func() {
						ui.Text(c, locales.AccountSettingsSpotifyUsers())
					},
					func() { ui.Text(c, locales.AccountSettingsSpotifyPaste()) },
				)
				var clientID *draft
				s.row(c, locales.AccountsClientID(), "", func() {
					var in ui.Element
					in, clientID = s.settingInput(c, "client-id", s.set.SpotifyClientID, func(id string) {
						s.set.SpotifyClientID = id
						s.save()
					})
					in.Placeholder(locales.AccountSettingsCharsPlaceholder()).Width(260).Label(locales.AccountsClientID())
				})
				label := locales.AccountSettingsSignInSpotify()
				if s.signingIn == "spotify" {
					label = deviceWords(locales.AccountSettingsWaitingBrowser, locales.AccountSettingsWaitingWindowDevice)
				}
				ui.Row(c).Gap(8).Padding(12, 0).Children(func() {
					// The Client ID's draft, which its row's control made, unless
					// the search of the settings left the row out.
					id := s.set.SpotifyClientID
					if clientID == nil {
						clientID = s.drafts["client-id"]
					}
					if clientID != nil {
						id = strings.TrimSpace(clientID.text)
					}
					if s.button(c, "spotify-in", label, true).Disabled(busy || id == "").Clicked() {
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
					}
					// A sign-in Spotify refused stays until the user drops it: every
					// request of Spotify fails meanwhile.
					if sp.SignedIn && s.button(c, "spotify-out", locales.AccountSettingsSignOut(), false).Disabled(busy).Clicked() {
						s.signOutOfSpotify()
					}
				})
				s.hint(c, locales.AccountSettingsSpotifyHint())
			})
		}
	})
}

func (s *shell) spotifyCookieSignIn(c *ui.Context, busy bool) {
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
	s.show(c, func() {
		if sc.problem != "" {
			s.alert(c, locales.AccountSettingsSpotifyDidntSignIn(), sc.problem, nil).Margin(12, 0)
		}
		if len(sc.names) > 0 {
			s.row(c, locales.AccountSettingsSpotifyImportTitle(), locales.AccountSettingsSpotifyImportDesc(), func() {
				s.selectOf(c.Key("spotify-browser"), &sc.browser, sc.names).Width(200).Label(locales.AccountSettingsYouTubeBrowser())
			})
			s.row(c, locales.AccountSettingsYouTubeProfileTitle(), locales.AccountSettingsYouTubeProfileDesc(), func() {
				keyboard(ui.TextInput(c.Key("spotify-profile"), &sc.profile), fieldCode).Placeholder(k.sentence(locales.AccountSettingsYouTubeProfilePlaceholder())).Width(260).Label(locales.AccountSettingsYouTubeProfileTitle())
			})
			ui.Row(c).Padding(12, 0).Children(func() {
				label := locales.AccountSettingsSpotifyImportButton()
				if s.signingIn == "spotify-import" {
					label = locales.AccountSettingsYouTubeImporting()
				}
				if s.button(c, "spotify-import", label, false).Disabled(busy).Clicked() {
					browserID, profile := "", sc.profile
					if i := slices.Index(sc.names, sc.browser); i >= 0 {
						browserID = sc.browsers[i].ID
					}
					s.spotifySignIn("spotify-import", &sc.problem, func(ctx context.Context) error {
						_, err := s.svc.Accounts.SpotifyImportCookies(ctx, browserID, profile)
						return err
					})
				}
			})
			s.hint(c, locales.AccountSettingsSpotifyImportHint())
		}
		ui.Column(c).Gap(8).Padding(14, 0).Children(func() {
			ui.Text(c, locales.AccountSettingsSpotifyPasteSPDCTitle()).FontSize(k.bodySize())
			ui.Text(c, locales.AccountSettingsSpotifyPasteSPDCDesc()).FontSize(k.smallSize()).TextColor(k.muted).MaxWidth(720)
			keyboard(ui.TextArea(c.Key("spotify-spdc"), &sc.pasted), fieldCode).Placeholder("sp_dc=…").Height(88).MaxWidth(720).Label(locales.AccountSettingsSpotifyPasteSPDCLabel()).
				HandleInput(s.scrollsInside)
			label := locales.AccountSettingsSpotifyPasteSPDCButton()
			if s.signingIn == "spotify-spdc" {
				label = locales.AccountSettingsYouTubeSigningIn()
			}
			if s.button(c, "spotify-spdc-in", label, false).Disabled(busy || strings.TrimSpace(sc.pasted) == "").Clicked() {
				pasted := sc.pasted
				sc.pasted = ""
				s.spotifySignIn("spotify-spdc", &sc.problem, func(ctx context.Context) error {
					_, err := s.svc.Accounts.SpotifyPasteSPDC(ctx, pasted)
					return err
				})
			}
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
					msg = strings.ToUpper(msg[:1]) + msg[1:]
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

func (s *shell) youtubeAccount(c *ui.Context, yt app.YouTubeAccount) {
	s.group(c, "YouTube Music", func() {
		// The country of its content ends the group, signed in or out,
		// whichever way the rows of the sign-in end.
		defer s.youtubeCountryRow(c)
		if !yt.SignedIn {
			s.youtubeAdd = youtubeAdding{}
			s.youtubeSignInWays(c)
			return
		}
		if yt.Error != "" {
			again := locales.AccountSettingsYouTubeAgain(faultText(yt.Fault, yt.Error))
			s.found(c, locales.AccountSettingsYouTubeRefused(), again, func() {
				s.alert(c, locales.AccountSettingsYouTubeRefused(), again, nil).Margin(12, 0)
			})
		}
		s.youtubeSessions(c, yt)
		s.youtubeChannels(c)
		s.row(c, locales.AccountSettingsYouTubeHistoryTitle(), locales.AccountSettingsYouTubeHistoryDesc(), func() {
			if s.switchOf(c.Key("youtube-history"), &s.set.YouTubeHistory).Label(locales.AccountSettingsYouTubeHistoryLabel()).Changed() {
				s.save()
			}
		})
	})
}

// youtubeSignInWays are the ways to sign in to YouTube Music: signed out,
// and once add account was chosen, signed in (#684).
func (s *shell) youtubeSignInWays(c *ui.Context) {
	// One sign-in at a time, of the three ways.
	busy := strings.HasPrefix(s.signingIn, "youtube")
	s.found(c, locales.AccountSettingsYouTubeSignInTitle(), locales.AccountSettingsYouTubeForm(secretWhere()), func() {
		// The hint tells of yt-dlp, which a phone has none of.
		if !onPhone {
			s.hint(c, locales.AccountSettingsYouTubeHint())
		}
		label := locales.AccountSettingsYouTubeSignInButton()
		if s.signingIn == "youtube" {
			label = deviceWords(locales.AccountSettingsWaitingWindow, locales.AccountSettingsWaitingWindowDevice)
		}
		if s.button(c, "youtube-in", label, true).Disabled(busy).Clicked() {
			s.youtubeCookies.problem, s.youtubePick = "", false
			s.account("youtube", locales.AccountSettingsYouTubeSignedIn(), func(ctx context.Context) error {
				_, err := s.svc.Accounts.YouTubeLogin(ctx)
				return err
			})
		}
		s.hint(c, deviceWords(func() string { return locales.AccountSettingsYouTubeSession(secretWhere()) },
			func() string { return locales.AccountSettingsYouTubeSessionDevice(secretWhere()) }))
	})
	if onPhone {
		// A phone reads no browser's session, and its browser can't copy a
		// Cookie header to paste: a computer's sign-in comes in their place
		// (#901). Its window's cookies MixMusic reads itself (#1398).
		s.youtubeComputerSignIn(c, busy)
		return
	}
	s.youtubeBrowserSignIn(c, busy)
	s.youtubeCookieSignIn(c, busy)
}

// youtubeCookieSignIn signs in to YouTube Music with the session of a
// browser the user signed in with, or with a Cookie header they paste:
// where the sign-in window can't open, or Google refuses it. busy is set
// while a sign-in waits. The search of the settings shows the two ways
// whole, with why the last try failed: the buttons need the fields. A
// computer's alone: a phone has neither (#1216).
func (s *shell) youtubeCookieSignIn(c *ui.Context, busy bool) {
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
	s.show(c, func() {
		if yc.problem != "" {
			s.alert(c, locales.AccountSettingsYouTubeDidntSignIn(), yc.problem, nil).Margin(12, 0)
		}
		s.row(c, locales.AccountSettingsYouTubeImportTitle(), locales.AccountSettingsYouTubeImportDesc(), func() {
			// Wide enough for "Chromium (Flatpak)".
			s.selectOf(c.Key("youtube-browser"), &yc.browser, yc.names).Width(200).Label(locales.AccountSettingsYouTubeBrowser())
		})
		s.row(c, locales.AccountSettingsYouTubeProfileTitle(), locales.AccountSettingsYouTubeProfileDesc(), func() {
			keyboard(ui.TextInput(c.Key("youtube-profile"), &yc.profile), fieldCode).Placeholder(k.sentence(locales.AccountSettingsYouTubeProfilePlaceholder())).Width(260).Label(locales.AccountSettingsYouTubeProfileTitle())
		})
		ui.Row(c).Padding(12, 0).Children(func() {
			label := locales.AccountSettingsYouTubeImportButton()
			if s.signingIn == "youtube-import" {
				label = locales.AccountSettingsYouTubeImporting()
			}
			if s.button(c, "youtube-import", label, false).Disabled(busy).Clicked() {
				browser, profile := "", yc.profile
				if i := slices.Index(yc.names, yc.browser); i >= 0 {
					browser = yc.browsers[i].ID
				}
				s.youtubeSignIn("youtube-import", func(ctx context.Context) error {
					_, err := s.svc.Accounts.YouTubeImportCookies(ctx, browser, profile)
					return err
				})
			}
		})
		s.hint(c, locales.AccountSettingsYouTubeImportHint(secretWhere()))
		ui.Column(c).Gap(8).Padding(14, 0).Children(func() {
			ui.Text(c, locales.AccountSettingsYouTubePasteTitle()).FontSize(k.bodySize())
			ui.Text(c, locales.AccountSettingsYouTubePasteDesc()).FontSize(k.smallSize()).TextColor(k.muted).MaxWidth(720)
			keyboard(ui.TextArea(c.Key("youtube-cookies"), &yc.pasted), fieldCode).Placeholder("SAPISID=…; SID=…").Height(88).MaxWidth(720).Label(locales.AccountSettingsYouTubeCookieLabel()).
				HandleInput(s.scrollsInside)
			label := locales.AccountSettingsYouTubePasteButton()
			if s.signingIn == "youtube-paste" {
				label = locales.AccountSettingsYouTubeSigningIn()
			}
			if s.button(c, "youtube-paste", label, false).Disabled(busy || strings.TrimSpace(yc.pasted) == "").Clicked() {
				pasted := yc.pasted
				yc.pasted = "" // it holds the session: it stays no longer than this try
				s.youtubeSignIn("youtube-paste", func(ctx context.Context) error {
					_, err := s.svc.Accounts.YouTubePasteCookies(ctx, pasted)
					return err
				})
			}
		})
		s.hint(c, locales.AccountSettingsYouTubePasteHint())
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
					msg = strings.ToUpper(msg[:1]) + msg[1:]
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
func (s *shell) youtubeChannels(c *ui.Context) {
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
	s.row(c, title, about, func() {
		if s.selectOf(c.Key("channel"), &chosen, labels).Width(260).Label(title).Changed() {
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

func (s *shell) lastfmAccount(c *ui.Context, lf app.LastfmAccount) {
	s.group(c, "Last.fm", func() {
		if lf.Connected {
			if lf.Other != "" {
				title, text := locales.AccountSettingsLastfmSendTitle(lf.Other), lastfmOtherText(lf)
				s.found(c, title, text, func() {
					s.alert(c, title, text, func() {
						if s.button(c, "lastfm-send", locales.AccountSettingsLastfmSend(), true).Clicked() {
							s.account("", locales.AccountSettingsConnectedLastfm(), func(ctx context.Context) error { return s.svc.Accounts.LastfmResolve(ctx, true) })
						}
						if s.button(c, "lastfm-drop", locales.AccountSettingsLastfmDrop(), false).Clicked() {
							s.account("", locales.AccountSettingsConnectedLastfm(), func(ctx context.Context) error { return s.svc.Accounts.LastfmResolve(ctx, false) })
						}
					}).Margin(12, 0)
				})
			} else if lf.Expired {
				title := locales.AccountSettingsLastfmGone()
				text := lastfmExpiredText(lf)
				s.found(c, title, text, func() {
					s.alert(c, title, text, func() {
						busy := s.signingIn == "lastfm"
						label := locales.AccountSettingsLastfmConnectAgain()
						if busy {
							label = locales.AccountSettingsWaitingLastfm()
						}
						if s.button(c, "lastfm-again", label, true).Disabled(busy).Clicked() {
							s.notes = append(s.notes, notice(locales.AccountSettingsApproveLastfm()))
							s.account("lastfm", locales.AccountSettingsConnectedLastfm(), func(ctx context.Context) error { return s.svc.Accounts.LastfmReconnect(ctx) })
						}
					}).Margin(12, 0)
				})
			}
			s.row(c, locales.AccountSettingsScrobblingAs(lf.Name), locales.AccountSettingsScrobbleDesc(), func() {
				if s.switchOf(c.Key("scrobbling"), &s.set.Scrobbling).Label(locales.AccountSettingsScrobbleSwitch()).Changed() {
					s.save()
				}
			})
			if lf.Waiting > 0 && !lf.Expired && lf.Other == "" {
				s.hint(c, waitingText(lf.Waiting, "scrobble", "Last.fm"))
			}
			s.row(c, locales.AccountSettingsLastfmNowPlaying(), locales.AccountSettingsLastfmNowPlayingDesc(), func() {
				if s.switchOf(c.Key("lastfm-now-playing"), &s.set.LastfmNowPlaying).Label(locales.AccountSettingsLastfmNowPlayingLabel()).Changed() {
					s.save()
				}
			}, "now playing update profile scrobble")
			s.row(c, locales.AccountSettingsLastfmLoves(), locales.AccountSettingsLastfmLovesDesc(), func() {
				if s.switchOf(c.Key("lastfm-loves"), &s.set.LastfmLoves).Label(locales.AccountSettingsLastfmLovesLabel()).Changed() {
					s.save()
				}
			})
			s.found(c, locales.AccountSettingsDisconnect(), "sign out log out of Last.fm", func() {
				ui.Row(c).Padding(12, 0).Children(func() {
					if s.button(c, "lastfm-out", locales.AccountSettingsDisconnect(), false).Clicked() {
						s.ask(locales.AccountSettingsDisconnectAskTitle(), lastfmDisconnectText(lf), locales.AccountSettingsDisconnect(), func() {
							s.account("", "", func(ctx context.Context) error { return s.svc.Accounts.LastfmLogout(ctx) })
						})
					}
				})
			})
			return
		}
		// The form shows whole, as its button needs its fields.
		s.found(c, locales.AccountSettingsConnectLastfm(), locales.AccountSettingsLastfmForm(secretWhere()), func() {
			// Last.fm asks for Pro to make a key: say so before the steps.
			ui.Text(c, locales.AccountSettingsLastfmPro()).FontSize(s.lk.bodySize()).MaxWidth(720).Padding(12, 0)
			s.steps(c,
				func() {
					inlineMessage(c, locales.AccountSettingsLastfmStep1(mark(0, "last.fm/api/account/create")), func(text string) {
						s.linkOf(c, text, "https://www.last.fm/api/account/create")
					})
				},
				func() {
					inlineMessage(c, locales.AccountSettingsLastfmStep2(mark(0, "last.fm/api/accounts")), func(text string) {
						s.linkOf(c, text, "https://www.last.fm/api/accounts")
					})
				},
				func() { ui.Text(c, locales.AccountSettingsLastfmStep3()) },
				func() { ui.Text(c, locales.AccountSettingsLastfmStep4()) },
			)
			ui.Row(c).Padding(4, 0).Children(func() {
				if s.button(c, "lastfm-open", locales.AccountSettingsLastfmOpenPage(), false).Clicked() {
					go s.svc.System.OpenExternal("https://www.last.fm/api/account/create")
				}
			})
			// A block copied whole from Last.fm's page fills both boxes.
			s.lastfmKey, s.lastfmSecret = app.SplitLastfmKeys(s.lastfmKey, s.lastfmSecret)
			s.row(c, locales.AccountSettingsAPIKey(), "", func() {
				keyboard(ui.TextInput(c.Key("lastfm-key"), &s.lastfmKey), fieldCode).Placeholder(locales.AccountSettingsCharsPlaceholder()).Width(260).Label(locales.AccountSettingsAPIKey())
			})
			s.row(c, locales.AccountSettingsSharedSecret(), "", func() {
				keyboard(ui.TextInput(c.Key("lastfm-secret"), &s.lastfmSecret), fieldCode).Password().Placeholder(locales.AccountSettingsCharsPlaceholder()).Width(260).Label(locales.AccountSettingsSharedSecret())
			})
			busy := s.signingIn == "lastfm"
			label := locales.AccountSettingsConnectButton()
			if busy {
				label = locales.AccountSettingsWaitingLastfm()
			}
			ui.Row(c).Padding(12, 0).Children(func() {
				key, secret := app.SplitLastfmKeys(s.lastfmKey, s.lastfmSecret)
				if s.button(c, "lastfm-in", label, true).Disabled(busy || key == "" || secret == "").Clicked() {
					s.notes = append(s.notes, notice(locales.AccountSettingsApproveLastfm()))
					s.account("lastfm", locales.AccountSettingsConnectedLastfm(), func(ctx context.Context) error {
						_, err := s.svc.Accounts.LastfmLogin(ctx, key, secret)
						return err
					})
				}
			})
			s.hint(c, locales.AccountSettingsLastfmHint(secretWhere()))
		})
	})
}

// steps lists what the user does, in order: paragraphs, which may hold
// links.
func (s *shell) steps(c *ui.Context, steps ...func()) {
	k := &s.lk
	ui.Column(c).Gap(8).Padding(12, 0).Children(func() {
		for i, step := range steps {
			ui.Row(c).Gap(10).AlignItems(ui.Start).Children(func() {
				ui.Text(c, fmt.Sprintf("%d.", i+1)).FontSize(k.bodySize()).TextColor(k.muted).Width(20).Shrink(0)
				ui.RichText(c).FontSize(k.bodySize()).Grow(1).MinWidth(0).Children(step)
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
