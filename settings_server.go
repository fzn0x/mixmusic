package main

// Settings › Accounts › Music server (#641): the sign-in to the user's own
// music server, Navidrome or another Subsonic server, or Jellyfin, between
// YouTube Music's group and Last.fm's (accounts.go), and the quality its
// tracks stream at.

import (
	"context"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// The keys of the drafts of the group's inputs.
const (
	serverAddressKey  = "server-address"
	serverUserKey     = "server-user"
	serverPasswordKey = "server-password"
)

// serverAccount is the group of the user's music server: the form that
// tests the address and the sign-in, and signs in, or, once signed in,
// the server, its quality, and sign out.
func (s *shell) serverAccount(sv app.ServerAccount) {
	s.group(locales.MusicServer(), func() {
		if sv.SignedIn {
			s.serverSignedIn(sv)
			return
		}
		// The form shows whole, as its buttons need its fields.
		s.found(locales.MusicServer(), locales.ServerSettingsAbout(secretWhere())+" Navidrome Jellyfin Subsonic", func() {
			k := &s.lk
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.ServerSettingsAbout(secretWhere())).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Padding(12, 0), style.MaxWidth(720))
			addr, user, password := s.listenbrainzDraft(serverAddressKey), s.listenbrainzDraft(serverUserKey), s.listenbrainzDraft(serverPasswordKey)
			s.rowOf(locales.LibrefmSettingsAddress(), locales.ServerSettingsAddressHint(), func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep addr.text in a *ui.Signal and pass it
				keyboard(ui.TextInput(&addr.text).Key(serverAddressKey), fieldURL).Placeholder("https://music.example.com").Style(style.Width(260)).Label(locales.LibrefmSettingsAddress())
			})
			s.rowOf(locales.ServerSettingsUser(), locales.ServerSettingsUserHint(), func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep user.text in a *ui.Signal and pass it
				keyboard(ui.TextInput(&user.text).Key(serverUserKey), fieldCode).Style(style.Width(260)).Label(locales.ServerSettingsUser())
			})
			s.rowOf(locales.ServerSettingsPassword(), "", func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep password.text in a *ui.Signal and pass it
				keyboard(ui.TextInput(&password.text).Key(serverPasswordKey), fieldCode).Password(true).Style(style.Width(260)).Label(locales.ServerSettingsPassword())
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if plainHTTP(addr.text) {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(locales.ServerSettingsPlain()).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger), style.Padding(8, 0), style.MaxWidth(720))
			}
			a, u, p := strings.TrimSpace(addr.text), strings.TrimSpace(user.text), password.text
			busy := strings.HasPrefix(s.signingIn, "server")
			test, signIn := locales.ServerSettingsTest(), locales.ServerSettingsSignIn()
			switch s.signingIn {
			case "server-test":
				test = locales.ServerSettingsTesting()
			case "server":
				signIn = locales.ServerSettingsSigningIn()
			}
			ui.Row().Style(style.Gap(8), style.Padding(12, 0)).Children(func() {
				s.button("server-in", signIn, true).Disabled(busy || a == "" || p == "").OnClick(func() {
					s.account("server", "", func(ctx context.Context) error {
						status, err := s.svc.Accounts.ServerLogin(ctx, a, u, p)
						if err == nil {
							s.update(func() {
								password.text = "" // it stays no longer than the sign-in
								s.notes = append(s.notes, notice(locales.ServerSettingsSignedIn(status.Server.Name)))
							})
						}
						return err
					})
				})
				s.button("server-test", test, false).Disabled(busy || a == "").OnClick(func() {
					s.account("server-test", "", func(ctx context.Context) error {
						check, err := s.svc.Accounts.ServerTest(ctx, a, u, p)
						if err == nil {
							s.update(func() {
								s.notes = append(s.notes, notice(locales.ServerSettingsAnswers(check.Name, check.Version)))
							})
						}
						return err
					})
				})
			})
		})
	})
}

// serverSignedIn is the group once signed in: the server and the user,
// with sign out, the quality its tracks stream at, and the plays waiting
// for it.
func (s *shell) serverSignedIn(sv app.ServerAccount) {
	s.row(locales.AccountSettingsSignedInAs(sv.User), locales.ServerSettingsAt(sv.Name, sv.Host), func() {
		s.button("server-out", locales.AccountSettingsSignOut(), false).OnClick(func() {
			s.account("", "", func(ctx context.Context) error {
				_, err := s.svc.Accounts.ServerLogout(ctx)
				return err
			})
		})
	}, "sign out", "log out", "navidrome", "jellyfin", "subsonic")
	if sv.Plain {
		s.found("", locales.ServerSettingsPlain(), func() {
			// TODO(mygo 1.0): .FontSize(s.lk.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(s.lk.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.ServerSettingsPlain()).Style(style.FontSize(s.lk.smallSize()), style.TextColor(s.lk.danger), style.Padding(8, 0), style.MaxWidth(720))
		})
	}
	s.row(locales.ServerSettingsQuality(), locales.ServerSettingsQualityHint(), func() {
		chosen := 0
		for i, q := range settings.ServerQualities {
			if q == s.set.ServerQuality {
				chosen = i
			}
		}
		if s.segmented("server-quality", locales.ServerSettingsQuality(), &chosen, serverQualityLabels()...) {
			s.set.ServerQuality = settings.ServerQualities[chosen]
			s.save()
		}
	}, "bitrate", "transcode", "kbit/s", "opus", "mp3")
	if sv.Waiting > 0 {
		s.hint(waitingText(sv.Waiting, "play", sv.Name))
	}
}

// serverQualityLabels name the qualities of settings.ServerQualities.
func serverQualityLabels() []string {
	labels := make([]string, len(settings.ServerQualities))
	for i, q := range settings.ServerQualities {
		if q == 0 {
			labels[i] = locales.ServerSettingsOriginal()
		} else {
			labels[i] = locales.FormatBitrate(q)
		}
	}
	return labels
}
