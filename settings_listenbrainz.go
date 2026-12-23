package main

import (
	"context"
	"net/url"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

// The ListenBrainz group comes below Last.fm's, which the accounts' own
// part holds (accounts.go, at 10).
func init() { addSettings("accounts", 20, (*shell).listenbrainzSettings) }

// The keys of the drafts of the group's inputs.
const (
	listenbrainzTokenKey  = "listenbrainz-token"
	listenbrainzServerKey = "listenbrainz-server"
	listenbrainzAgainKey  = "listenbrainz-again"
)

// listenbrainzDraft is the draft of an input of the group, by its key.
func (s *shell) listenbrainzDraft(key string) *draft {
	d := s.drafts[key]
	if d == nil {
		d = &draft{}
		s.drafts[key] = d
	}
	return d
}

// listenbrainzSettings connect MixMusic to ListenBrainz, or to a server of
// the user's that speaks its API, and disconnect it.
func (s *shell) listenbrainzSettings() {
	lb := s.accounts().ListenBrainz
	s.group("ListenBrainz", func() {
		if lb.Connected {
			s.listenbrainzConnected(lb)
			return
		}
		// The form shows whole, as its button needs its fields.
		s.found(locales.ListenBrainzSettingsConnectTitle(), locales.ListenBrainzSettingsForm(), func() {
			s.steps(
				func() {
					inlineMessage(locales.ListenBrainzSettingsStep1(mark(0, locales.ListenBrainzSettingsTokenLink())), func(text string) {
						s.linkOf(text, "https://listenbrainz.org/settings/")
					})
				},
				func() { ui.Text(locales.ListenBrainzSettingsStep2()) },
			)
			token, server := s.listenbrainzDraft(listenbrainzTokenKey), s.listenbrainzDraft(listenbrainzServerKey)
			s.row(locales.ListenBrainzSettingsUserToken(), "", func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep token.text in a *ui.Signal and pass it
				keyboard(ui.TextInput(&token.text).Key(listenbrainzTokenKey), fieldCode).Password(true).Placeholder(locales.ListenBrainzSettingsTokenPlaceholder()).Style(style.Width(260)).Label(locales.ListenBrainzSettingsUserToken())
			})
			s.row(locales.ListenBrainzSettingsServerLabel(), locales.ListenBrainzSettingsServer(), func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep server.text in a *ui.Signal and pass it
				keyboard(ui.TextInput(&server.text).Key(listenbrainzServerKey), fieldURL).Placeholder("https://api.listenbrainz.org").Style(style.Width(260)).Label(locales.ListenBrainzSettingsServerLabel())
			})
			if plainHTTP(server.text) {
				s.listenbrainzWarning()
			}
			busy := s.signingIn == "listenbrainz"
			label := locales.ListenBrainzSettingsConnect()
			if busy {
				label = locales.ListenBrainzSettingsChecking()
			}
			ui.Row().Style(style.Padding(12, 0)).Children(func() {
				tok, addr := strings.TrimSpace(token.text), strings.TrimSpace(server.text)
				// TODO(mygo 1.0): this handler changes token.text, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				s.button("listenbrainz-in", label, true).Disabled(busy || tok == "").OnClick(func() {
					token.text = "" // it stays no longer than this try
					s.account("listenbrainz", locales.ListenBrainzSettingsConnected(), func(ctx context.Context) error {
						_, err := s.svc.Accounts.ListenBrainzLogin(ctx, tok, addr)
						return err
					})
				})
			})
			s.hint(locales.ListenBrainzSettingsHint(secretWhere()))
		})
	})
}

// listenbrainzConnected is the group once connected: what becomes of the
// listens waiting, when the server refuses the token or another user's
// came; the switches; and disconnect.
func (s *shell) listenbrainzConnected(lb app.ListenBrainzAccount) {
	if lb.Other != "" {
		title, text := locales.ListenBrainzSettingsOtherTitle(lb.Other), listenbrainzOtherText(lb)
		s.found(title, text, func() {
			s.alert(title, text, func() {
				s.button("listenbrainz-send", locales.ListenBrainzSettingsSendThem(), true).OnClick(func() {
					s.account("", locales.ListenBrainzSettingsConnected(), func(ctx context.Context) error { return s.svc.Accounts.ListenBrainzResolve(ctx, true) })
				})
				s.button("listenbrainz-drop", locales.ListenBrainzSettingsDropThem(), false).OnClick(func() {
					s.account("", locales.ListenBrainzSettingsConnected(), func(ctx context.Context) error { return s.svc.Accounts.ListenBrainzResolve(ctx, false) })
				})
			}).Style(style.Margin(12, 0))
		})
	} else if lb.Expired {
		title, text := locales.ListenBrainzSettingsNoLongerAccepts(listenbrainzName(lb)), listenbrainzExpiredText(lb)
		s.found(title, text, func() {
			s.alert(title, text, func() {
				again := s.listenbrainzDraft(listenbrainzAgainKey)
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep again.text in a *ui.Signal and pass it
				keyboard(ui.TextInput(&again.text).Key(listenbrainzAgainKey), fieldCode).Password(true).Placeholder(locales.ListenBrainzSettingsNewTokenPlaceholder()).Style(style.Width(260)).Label(locales.ListenBrainzSettingsNewTokenLabel())
				busy := s.signingIn == "listenbrainz"
				label := locales.ListenBrainzSettingsConnectAgain()
				if busy {
					label = locales.ListenBrainzSettingsChecking()
				}
				tok := strings.TrimSpace(again.text)
				// TODO(mygo 1.0): this handler changes again.text, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				s.button("listenbrainz-reconnect", label, true).Disabled(busy || tok == "").OnClick(func() {
					again.text = ""
					s.account("listenbrainz", locales.ListenBrainzSettingsConnected(), func(ctx context.Context) error {
						return s.svc.Accounts.ListenBrainzReconnect(ctx, tok)
					})
				})
			}).Style(style.Margin(12, 0))
		})
	}
	s.row(locales.AccountSettingsScrobblingAs(lb.Name), listenbrainzAbout(lb), func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.ListenBrainzScrobbling).Label(locales.ListenBrainzSettingsScrobbleSwitch()).Changed() {
			s.save()
		}
	})
	if lb.Waiting > 0 && !lb.Expired && lb.Other == "" {
		s.hint(waitingText(lb.Waiting, "listen", listenbrainzName(lb)))
	}
	if lb.Plain {
		s.listenbrainzWarning()
	}
	s.row(locales.ListenBrainzSettingsLovesTitle(), locales.ListenBrainzSettingsLoves(), func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.ListenBrainzLoves).Label(locales.ListenBrainzSettingsLovesSwitch()).Changed() {
			s.save()
		}
	})
	s.found(locales.AccountSettingsDisconnect(), "sign out log out of ListenBrainz", func() {
		ui.Row().Style(style.Padding(12, 0)).Children(func() {
			s.button("listenbrainz-out", locales.AccountSettingsDisconnect(), false).OnClick(func() {
				s.ask(locales.ListenBrainzSettingsDisconnectAskTitle(), listenbrainzDisconnectText(lb), locales.AccountSettingsDisconnect(), func() {
					s.account("", "", func(ctx context.Context) error { return s.svc.Accounts.ListenBrainzLogout(ctx) })
				})
			})
		})
	})
}

// listenbrainzWarning warns that the token travels unencrypted.
func (s *shell) listenbrainzWarning() {
	s.found("", locales.ListenBrainzSettingsPlain(), func() {
		// TODO(mygo 1.0): .FontSize(s.lk.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(s.lk.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.ListenBrainzSettingsPlain()).Style(style.FontSize(s.lk.smallSize()), style.TextColor(s.lk.danger), style.Padding(8, 0), style.MaxWidth(720))
	})
}

// plainHTTP reports whether a server's address, as the user writes it, is
// one of plain http.
func plainHTTP(addr string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(addr)), "http://")
}

// listenbrainzName names the server the connection is to: ListenBrainz,
// or the host of the user's own.
func listenbrainzName(lb app.ListenBrainzAccount) string {
	if lb.Server == "" {
		return "ListenBrainz"
	}
	if u, err := url.Parse(lb.Server); err == nil && u.Host != "" {
		return u.Host
	}
	return locales.ListenBrainzSettingsYourServer()
}

// listenbrainzAbout says what scrobbling to the server does.
func listenbrainzAbout(lb app.ListenBrainzAccount) string {
	if lb.Server != "" {
		return locales.ListenBrainzSettingsAboutServer(listenbrainzName(lb))
	}
	return locales.ListenBrainzSettingsAboutListenBrainz()
}

// listenbrainzExpiredText tells what to do when the server refuses the
// token.
func listenbrainzExpiredText(lb app.ListenBrainzAccount) string {
	if lb.Server == "" {
		return locales.ListenBrainzSettingsExpiredListenBrainz(lb.Waiting)
	}
	return locales.ListenBrainzSettingsExpiredServer(lb.Waiting)
}

// listenbrainzOtherText asks what becomes of the waiting listens when the
// new token is another user's.
func listenbrainzOtherText(lb app.ListenBrainzAccount) string {
	return locales.ListenBrainzSettingsOtherText(lb.Waiting, lb.Name, lb.Other)
}

// listenbrainzDisconnectText is the question disconnecting asks.
func listenbrainzDisconnectText(lb app.ListenBrainzAccount) string {
	return locales.ListenBrainzSettingsDisconnectAskBody(listenbrainzName(lb), lb.Waiting)
}
