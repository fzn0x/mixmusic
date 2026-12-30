package main

import (
	"context"
	"net/url"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/settings"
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
func (s *shell) listenbrainzDraft(key string) *draft { return s.textDraft(key) }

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
				s.keyboard(ui.TextInput(token.text).Password(true).Placeholder(locales.ListenBrainzSettingsTokenPlaceholder()), fieldCode).Key(listenbrainzTokenKey).Style(s.lk.wideField(260)).Label(locales.ListenBrainzSettingsUserToken())
			})
			s.row(locales.ListenBrainzSettingsServerLabel(), locales.ListenBrainzSettingsServer(), func() {
				s.keyboard(ui.TextInput(server.text).Placeholder("https://api.listenbrainz.org"), fieldURL).Key(listenbrainzServerKey).Style(s.lk.wideField(260)).Label(locales.ListenBrainzSettingsServerLabel())
			})
			ui.Show(func() bool { return plainHTTP(server.text.Get()) }, s.listenbrainzWarning)
			busy := s.signingIn == "listenbrainz"
			label := locales.ListenBrainzSettingsConnect()
			if busy {
				label = locales.ListenBrainzSettingsChecking()
			}
			ui.Row().Style(style.Padding(12, 0)).Children(func() {
				s.button("listenbrainz-in", label, true).Disabled(func() bool { return busy || strings.TrimSpace(token.text.Get()) == "" }).OnClick(func() {
					tok, addr := strings.TrimSpace(token.text.Peek()), strings.TrimSpace(server.text.Peek())
					token.text.Set("") // it stays no longer than this try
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
	} else if lb.NoEmail || lb.Paused {
		s.listenbrainzHeld(lb)
	} else if lb.Expired {
		title, text := locales.ListenBrainzSettingsNoLongerAccepts(listenbrainzName(lb)), listenbrainzExpiredText(lb)
		s.found(title, text, func() {
			s.alert(title, text, func() {
				again := s.listenbrainzDraft(listenbrainzAgainKey)
				s.keyboard(ui.TextInput(again.text).Password(true).Placeholder(locales.ListenBrainzSettingsNewTokenPlaceholder()), fieldCode).Key(listenbrainzAgainKey).Style(s.lk.wideField(260)).Label(locales.ListenBrainzSettingsNewTokenLabel())
				busy := s.signingIn == "listenbrainz"
				label := locales.ListenBrainzSettingsConnectAgain()
				if busy {
					label = locales.ListenBrainzSettingsChecking()
				}
				s.button("listenbrainz-reconnect", label, true).Disabled(func() bool { return busy || strings.TrimSpace(again.text.Get()) == "" }).OnClick(func() {
					tok := strings.TrimSpace(again.text.Peek())
					again.text.Set("")
					s.account("listenbrainz", locales.ListenBrainzSettingsConnected(), func(ctx context.Context) error {
						return s.svc.Accounts.ListenBrainzReconnect(ctx, tok)
					})
				})
			}).Style(style.Margin(12, 0))
		})
	}
	s.row(locales.AccountSettingsScrobblingAs(lb.Name), listenbrainzAbout(lb), func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.ListenBrainzScrobbling }, locales.ListenBrainzSettingsScrobbleSwitch()).Key("listenbrainz-scrobbling")
	})
	if lb.Waiting > 0 && !lb.Expired && !lb.NoEmail && !lb.Paused && lb.Other == "" {
		s.hint(waitingText(lb.Waiting, "listen", listenbrainzName(lb)))
	}
	if lb.Plain {
		s.listenbrainzWarning()
	}
	s.row(locales.ListenBrainzSettingsLovesTitle(), locales.ListenBrainzSettingsLoves(), func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.ListenBrainzLoves }, locales.ListenBrainzSettingsLovesSwitch()).Key("listenbrainz-loves")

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

// listenbrainzHeld says why the server takes no listens of the account, though
// it accepts the token, where to sort it out, and tries again (#1840).
func (s *shell) listenbrainzHeld(lb app.ListenBrainzAccount) {
	title, addr := locales.ListenBrainzSettingsNoEmail(lb.Where()), "metabrainz.org/profile"
	if lb.Paused {
		title, addr = locales.ListenBrainzSettingsPaused(lb.Where()), "metabrainz.org/contact"
	}
	page := "https://" + addr
	if lb.Server != "" {
		// The account is one of the user's own server.
		page, addr = lb.Server, lb.Where()
		if u, err := url.Parse(lb.Server); err == nil {
			page = u.Scheme + "://" + u.Host
		}
	}
	s.found(title, locales.ListenBrainzSettingsHeld(addr, lb.Waiting), func() {
		s.alert(title, "", func() {
			ui.Column().Style(style.Gap(12)).Children(func() {
				s.linkedText(func() {
					inlineMessage(locales.ListenBrainzSettingsHeld(mark(0, addr), lb.Waiting), func(text string) { s.linkOf(text, page) })
				}).Style(style.FontSize(s.lk.bodySize()), style.MaxWidth(720))
				s.button("listenbrainz-retry", locales.WidgetsTryAgain(), true).OnClick(func() {
					s.account("", "", s.svc.Accounts.ListenBrainzRetry)
				})
			})
		}).Style(style.Margin(12, 0))
	})
}

// listenbrainzWarning warns that the token travels unencrypted.
func (s *shell) listenbrainzWarning() {
	s.found("", locales.ListenBrainzSettingsPlain(), func() {
		ui.Text(locales.ListenBrainzSettingsPlain()).Style(style.FontSize(s.lk.smallSize()), style.TextColor(s.lk.danger), style.Padding(8, 0), style.MaxWidth(720))
	})
}

// plainHTTP reports whether a server's address, as the user writes it, is
// one of plain http.
func plainHTTP(addr string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(addr)), "http://")
}

// listenbrainzName names the server the connection is to.
func listenbrainzName(lb app.ListenBrainzAccount) string { return lb.Where() }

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
