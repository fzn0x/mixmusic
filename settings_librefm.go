package main

import (
	"context"
	"net/url"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/librefm"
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
func (s *shell) librefmDraft(key string) *draft {
	d := s.drafts[key]
	if d == nil {
		d = &draft{}
		s.drafts[key] = d
	}
	return d
}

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
		chosen := labels[0]
		if f.other {
			chosen = labels[1]
		}
		// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.selectOf(&chosen, labels).Style(style.Width(260)).Label(locales.ListenBrainzSettingsServerLabel()).Changed() {
			f.other = chosen == labels[1]
		}
	})
	addr := s.librefmDraft(librefmAddressKey)
	server := ""
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if f.other {
		s.row(locales.LibrefmSettingsAddress(), "", func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep addr.text in a *ui.Signal and pass it
			keyboard(ui.TextInput(&addr.text).Key(librefmAddressKey), fieldURL).Placeholder("https://gnufm.example.com").Style(style.Width(260)).Label(locales.LibrefmSettingsAddress())
		})
		if plainHTTP(addr.text) {
			s.librefmWarning()
		}
		server = strings.TrimSpace(addr.text)
	}
	s.row(locales.LibrefmSettingsOwnAccount(), locales.LibrefmSettingsOwnAccountDesc(), func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		s.switchOf(&f.own).Label(locales.LibrefmSettingsOwnAccount())
	})
	key, secret := s.librefmDraft(librefmKeyKey), s.librefmDraft(librefmSecretKey)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if f.own {
		s.row(locales.AccountSettingsAPIKey(), "", func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep key.text in a *ui.Signal and pass it
			keyboard(ui.TextInput(&key.text).Key(librefmKeyKey), fieldCode).Placeholder(locales.AccountSettingsCharsPlaceholder()).Style(style.Width(260)).Label(locales.AccountSettingsAPIKey())
		})
		s.row(locales.AccountSettingsSharedSecret(), "", func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep secret.text in a *ui.Signal and pass it
			keyboard(ui.TextInput(&secret.text).Key(librefmSecretKey), fieldCode).Password(true).Placeholder(locales.AccountSettingsCharsPlaceholder()).Style(style.Width(260)).Label(locales.AccountSettingsSharedSecret())
		})
	}
	name := librefmFormName(server)
	busy := s.signingIn == "librefm"
	label := locales.LibrefmSettingsConnect(strings.ToLower(name))
	if busy {
		label = locales.LibrefmSettingsWaiting(name)
	}
	own := f.own
	k, sec := strings.TrimSpace(key.text), strings.TrimSpace(secret.text)
	missing := f.other && server == "" || own && (k == "" || sec == "")
	ui.Row().Style(style.Padding(12, 0)).Children(func() {
		// TODO(mygo 1.0): this handler changes s.notes, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.button("librefm-in", label, true).Disabled(busy || missing).OnClick(func() {
			s.notes = append(s.notes, notice(locales.LibrefmSettingsApprove(name)))
			s.account("librefm", locales.LibrefmSettingsConnected(name), func(ctx context.Context) error {
				_, err := s.svc.Accounts.LibrefmLogin(ctx, server, own, k, sec)
				if err == nil {
					s.update(func() { secret.text = "" }) // kept with the connection now
				}
				return err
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
				// TODO(mygo 1.0): this handler changes s.notes, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				s.button("librefm-again", label, true).Disabled(busy).OnClick(func() {
					s.notes = append(s.notes, notice(locales.LibrefmSettingsApprove(name)))
					s.account("librefm", locales.LibrefmSettingsConnected(name), func(ctx context.Context) error { return s.svc.Accounts.LibrefmReconnect(ctx) })
				})
			}).Style(style.Margin(12, 0))
		})
	}
	s.row(locales.AccountSettingsScrobblingAs(fm.Name), locales.LibrefmSettingsAbout(name), func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.LibrefmScrobbling).Label(locales.LibrefmSettingsScrobbleSwitch(name)).Changed() {
			s.save()
		}
	})
	if fm.Waiting > 0 && !fm.Expired && fm.Other == "" {
		s.hint(waitingText(fm.Waiting, "scrobble", name))
	}
	if fm.Plain {
		s.librefmWarning()
	}
	s.row(locales.AccountSettingsLastfmLoves(), locales.LibrefmSettingsLovesDesc(name), func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.LibrefmLoves).Label(locales.LibrefmSettingsLovesSwitch(name)).Changed() {
			s.save()
		}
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
		// TODO(mygo 1.0): .FontSize(s.lk.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(s.lk.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
