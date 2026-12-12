package main

// Settings › Accounts › Music server (#641): the sign-in to the user's own
// music server, Navidrome or another Subsonic server, or Jellyfin, between
// YouTube Music's group and Last.fm's (accounts.go), and the quality its
// tracks stream at.

import (
	"context"
	"strings"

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
func (s *shell) serverAccount(c *ui.Context, sv app.ServerAccount) {
	s.group(c, locales.MusicServer(), func() {
		if sv.SignedIn {
			s.serverSignedIn(c, sv)
			return
		}
		// The form shows whole, as its buttons need its fields.
		s.found(c, locales.MusicServer(), locales.ServerSettingsAbout(secretWhere())+" Navidrome Jellyfin Subsonic", func() {
			k := &s.lk
			ui.Text(c, locales.ServerSettingsAbout(secretWhere())).FontSize(k.smallSize()).TextColor(k.muted).Padding(12, 0).MaxWidth(720)
			addr, user, password := s.listenbrainzDraft(serverAddressKey), s.listenbrainzDraft(serverUserKey), s.listenbrainzDraft(serverPasswordKey)
			s.rowOf(c, locales.LibrefmSettingsAddress(), locales.ServerSettingsAddressHint(), func() {
				keyboard(ui.TextInput(c.Key(serverAddressKey), &addr.text), fieldURL).Placeholder("https://music.example.com").Width(260).Label(locales.LibrefmSettingsAddress())
			})
			s.rowOf(c, locales.ServerSettingsUser(), locales.ServerSettingsUserHint(), func() {
				keyboard(ui.TextInput(c.Key(serverUserKey), &user.text), fieldCode).Width(260).Label(locales.ServerSettingsUser())
			})
			s.rowOf(c, locales.ServerSettingsPassword(), "", func() {
				keyboard(ui.TextInput(c.Key(serverPasswordKey), &password.text), fieldCode).Password().Width(260).Label(locales.ServerSettingsPassword())
			})
			if plainHTTP(addr.text) {
				ui.Text(c, locales.ServerSettingsPlain()).FontSize(k.smallSize()).TextColor(k.danger).Padding(8, 0).MaxWidth(720)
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
			ui.Row(c).Gap(8).Padding(12, 0).Children(func() {
				if s.button(c, "server-in", signIn, true).Disabled(busy || a == "" || p == "").Clicked() {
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
				}
				if s.button(c, "server-test", test, false).Disabled(busy || a == "").Clicked() {
					s.account("server-test", "", func(ctx context.Context) error {
						check, err := s.svc.Accounts.ServerTest(ctx, a, u, p)
						if err == nil {
							s.update(func() {
								s.notes = append(s.notes, notice(locales.ServerSettingsAnswers(check.Name, check.Version)))
							})
						}
						return err
					})
				}
			})
		})
	})
}

// serverSignedIn is the group once signed in: the server and the user,
// with sign out, the quality its tracks stream at, and the plays waiting
// for it.
func (s *shell) serverSignedIn(c *ui.Context, sv app.ServerAccount) {
	s.row(c, locales.AccountSettingsSignedInAs(sv.User), locales.ServerSettingsAt(sv.Name, sv.Host), func() {
		if s.button(c, "server-out", locales.AccountSettingsSignOut(), false).Clicked() {
			s.account("", "", func(ctx context.Context) error {
				_, err := s.svc.Accounts.ServerLogout(ctx)
				return err
			})
		}
	}, "sign out", "log out", "navidrome", "jellyfin", "subsonic")
	if sv.Plain {
		s.found(c, "", locales.ServerSettingsPlain(), func() {
			ui.Text(c, locales.ServerSettingsPlain()).FontSize(s.lk.smallSize()).TextColor(s.lk.danger).Padding(8, 0).MaxWidth(720)
		})
	}
	s.row(c, locales.ServerSettingsQuality(), locales.ServerSettingsQualityHint(), func() {
		chosen := 0
		for i, q := range settings.ServerQualities {
			if q == s.set.ServerQuality {
				chosen = i
			}
		}
		if s.segmented(c, "server-quality", locales.ServerSettingsQuality(), &chosen, serverQualityLabels()...) {
			s.set.ServerQuality = settings.ServerQualities[chosen]
			s.save()
		}
	}, "bitrate", "transcode", "kbit/s", "opus", "mp3")
	if sv.Waiting > 0 {
		s.hint(c, waitingText(sv.Waiting, "play", sv.Name))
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
