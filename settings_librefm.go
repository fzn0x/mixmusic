package main

import (
	"context"
	"net/url"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/librefm"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// The Libre.fm group comes below ListenBrainz's (settings_listenbrainz.go,
// at 20).
func init() { addSettings("accounts", 30, (*shell).librefmSettings) }

// The keys of the drafts of the group's inputs.
const (
	librefmAddressKey = "librefm-address"
	librefmKeyKey     = "librefm-key"
	librefmSecretKey  = "librefm-secret"
)

// librefmForm is what the Libre.fm form holds besides its texts: whether
// the server is another GNU FM server than Libre.fm, and whether the
// user's own API account signs the calls.
type librefmForm struct {
	other, own bool
}

// librefmDraft is the draft of an input of the group, by its key.
func (s *shell) librefmDraft(key string) *draft { return s.textDraft(key) }

// librefmSettings connect MixMusic to Libre.fm, or to another GNU FM
// server, and disconnect it.
func (s *shell) librefmSettings() {
	fm := s.accounts().Librefm
	s.group("Libre.fm", func() {
		if fm.Connected {
			s.librefmConnected(fm)
			return
		}
		// The form shows whole, as its button needs its fields.
		s.found(locales.LibrefmSettingsConnectTitle(), locales.LibrefmSettingsForm(), func() { s.librefmConnect() })
	})
}

// librefmConnect is the form that connects: the server, the user's own
// API account, if any, and the button.
func (s *shell) librefmConnect() {
	f := &s.librefm
	s.steps(
		func() { ui.Text(locales.LibrefmSettingsStep1()) },
		func() { ui.Text(locales.LibrefmSettingsStep2()) },
	)
	labels := []string{"Libre.fm", locales.LibrefmSettingsAnother()}
	s.row(locales.ListenBrainzSettingsServerLabel(), locales.LibrefmSettingsServerDesc(), func() {
		first := labels[0]
		if f.other {
			first = labels[1]
		}
		chosen := ui.NewSignal(first)
		s.selectOf(chosen, labels).Key("librefm-server").Style(s.lk.wideField(260)).Label(locales.ListenBrainzSettingsServerLabel()).OnChange(func() {
			f.other = chosen.Peek() == labels[1]
			s.touch()
		})
	})
	addr := s.librefmDraft(librefmAddressKey)
	if f.other {
		s.row(locales.LibrefmSettingsAddress(), "", func() {
			s.keyboard(ui.TextInput(addr.text).Placeholder("https://gnufm.example.com"), fieldURL).Key(librefmAddressKey).Style(s.lk.wideField(260)).Label(locales.LibrefmSettingsAddress())
		})
		ui.Show(func() bool { return plainHTTP(addr.text.Get()) }, s.librefmWarning)
	}
	s.row(locales.LibrefmSettingsOwnAccount(), locales.LibrefmSettingsOwnAccountDesc(), func() {
		own := ui.NewSignal(f.own)
		s.switchOf(own, locales.LibrefmSettingsOwnAccount()).Key("librefm-own").OnChange(func() {
			f.own = own.Peek()
			s.touch()
		})
	})
	key, secret := s.librefmDraft(librefmKeyKey), s.librefmDraft(librefmSecretKey)
	if f.own {
		s.row(locales.AccountSettingsAPIKey(), "", func() {
			s.keyboard(ui.TextInput(key.text).Placeholder(locales.AccountSettingsCharsPlaceholder()), fieldCode).Key(librefmKeyKey).Style(s.lk.wideField(260)).Label(locales.AccountSettingsAPIKey())
		})
		s.row(locales.AccountSettingsSharedSecret(), "", func() {
			s.keyboard(ui.TextInput(secret.text).Password(true).Placeholder(locales.AccountSettingsCharsPlaceholder()), fieldCode).Key(librefmSecretKey).Style(s.lk.wideField(260)).Label(locales.AccountSettingsSharedSecret())
		})
	}
	own, other := f.own, f.other
	busy := s.signingIn == "librefm"
	// The server the form connects to, as the address is typed.
	server := func(peek bool) string {
		if !other {
			return ""
		}
		if peek {
			return strings.TrimSpace(addr.text.Peek())
		}
		return strings.TrimSpace(addr.text.Get())
	}
	ui.Row().Style(style.Padding(12, 0)).Children(func() {
		// The button's label names the server: it is made again as the name
		// changes, not by every letter.
		ui.DynamicOn(func() string { return librefmFormName(server(false)) }, func(name string) {
			label := locales.LibrefmSettingsConnect(strings.ToLower(name))
			if busy {
				label = locales.LibrefmSettingsWaiting(name)
			}
			missing := func() bool {
				return other && server(false) == "" || own && (strings.TrimSpace(key.text.Get()) == "" || strings.TrimSpace(secret.text.Get()) == "")
			}
			s.button("librefm-in", label, true).Disabled(func() bool { return busy || missing() }).OnClick(func() {
				srv, k, sec := server(true), strings.TrimSpace(key.text.Peek()), strings.TrimSpace(secret.text.Peek())
				s.tell(notice(locales.LibrefmSettingsApprove(name)))
				s.account("librefm", locales.LibrefmSettingsConnected(name), func(ctx context.Context) error {
					_, err := s.svc.Accounts.LibrefmLogin(ctx, srv, own, k, sec)
					if err == nil {
						s.update(func() { secret.text.Set("") }) // kept with the connection now
					}
					return err
				})
			})
		})
	})
	s.hint(locales.LibrefmSettingsHint(secretWhere()))
}

// librefmConnected is the group once connected: what becomes of the
// scrobbles waiting, when the server refuses the session or another
// user approved; the switches; and disconnect.
func (s *shell) librefmConnected(fm app.LibrefmAccount) {
	name := librefmName(fm.Server)
	if fm.Other != "" {
		title, text := locales.AccountSettingsLastfmSendTitle(fm.Other), locales.AccountSettingsLastfmOther(fm.Waiting, fm.Name, fm.Other)
		s.found(title, text, func() {
			s.alert(title, text, func() {
				s.button("librefm-send", locales.AccountSettingsLastfmSend(), true).OnClick(func() {
					s.account("", locales.LibrefmSettingsConnected(name), func(ctx context.Context) error { return s.svc.Accounts.LibrefmResolve(ctx, true) })
				})
				s.button("librefm-drop", locales.AccountSettingsLastfmDrop(), false).OnClick(func() {
					s.account("", locales.LibrefmSettingsConnected(name), func(ctx context.Context) error { return s.svc.Accounts.LibrefmResolve(ctx, false) })
				})
			}).Style(style.Margin(12, 0))
		})
	} else if fm.Expired {
		title, text := locales.LibrefmSettingsGone(name), locales.LibrefmSettingsExpired(fm.Waiting)
		s.found(title, text, func() {
			s.alert(title, text, func() {
				busy := s.signingIn == "librefm"
				label := locales.AccountSettingsLastfmConnectAgain()
				if busy {
					label = locales.LibrefmSettingsWaiting(name)
				}
				s.button("librefm-again", label, true).Disabled(busy).OnClick(func() {
					s.tell(notice(locales.LibrefmSettingsApprove(name)))
					s.account("librefm", locales.LibrefmSettingsConnected(name), func(ctx context.Context) error { return s.svc.Accounts.LibrefmReconnect(ctx) })
				})
			}).Style(style.Margin(12, 0))
		})
	}
	s.row(locales.AccountSettingsScrobblingAs(fm.Name), locales.LibrefmSettingsAbout(name), func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.LibrefmScrobbling }, locales.LibrefmSettingsScrobbleSwitch(name)).Key("librefm-scrobbling")
	})
	if fm.Waiting > 0 && !fm.Expired && fm.Other == "" {
		s.hint(waitingText(fm.Waiting, "scrobble", name))
	}
	if fm.Plain {
		s.librefmWarning()
	}
	s.row(locales.AccountSettingsLastfmLoves(), locales.LibrefmSettingsLovesDesc(name), func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.LibrefmLoves }, locales.LibrefmSettingsLovesSwitch(name)).Key("librefm-loves")
	})
	s.found(locales.AccountSettingsDisconnect(), "sign out log out of Libre.fm GNU FM", func() {
		ui.Row().Style(style.Padding(12, 0)).Children(func() {
			s.button("librefm-out", locales.AccountSettingsDisconnect(), false).OnClick(func() {
				s.ask(locales.LibrefmSettingsDisconnectTitle(name), locales.LibrefmSettingsDisconnectBody(name, fm.Waiting), locales.AccountSettingsDisconnect(), func() {
					s.account("", "", func(ctx context.Context) error { return s.svc.Accounts.LibrefmLogout(ctx) })
				})
			})
		})
	})
}

// librefmWarning warns that the password and the session travel
// unencrypted.
func (s *shell) librefmWarning() {
	s.found("", locales.LibrefmSettingsPlain(), func() {
		ui.Text(locales.LibrefmSettingsPlain()).Style(style.FontSize(s.lk.smallSize()), style.TextColor(s.lk.danger), style.Padding(8, 0), style.MaxWidth(720))
	})
}

// librefmName names the server of a connection, its address "" for
// Libre.fm: Libre.fm, or the host of another GNU FM server.
func librefmName(server string) string {
	if server == "" || server == librefm.DefaultServer {
		return "Libre.fm"
	}
	if u, err := url.Parse(server); err == nil && u.Host != "" {
		return u.Host
	}
	return server
}

// librefmFormName names the server the form connects to, at the address
// addr as the user writes it, "" for Libre.fm.
func librefmFormName(addr string) string {
	server, _, err := librefm.ParseServer(addr)
	if err != nil {
		return strings.TrimSpace(addr)
	}
	return librefmName(server)
}
