package main

// Settings › Accounts › Music server (#641): the sign-in to the user's own
// music server, Navidrome or another Subsonic server, Jellyfin, or Plex
// (settings_plex.go), between
// YouTube Music's group and Last.fm's (accounts.go), and the quality its
// tracks stream at.

import (
	"context"
	"slices"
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
		s.found(locales.MusicServer(), locales.ServerSettingsAbout(secretWhere())+" Navidrome Jellyfin Subsonic Plex", func() {
			k := &s.lk
			ui.Text(locales.ServerSettingsAbout(secretWhere())).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Padding(12, 0), style.MaxWidth(720))
			addr, user, password := s.listenbrainzDraft(serverAddressKey), s.listenbrainzDraft(serverUserKey), s.listenbrainzDraft(serverPasswordKey)
			s.rowOf(locales.LibrefmSettingsAddress(), locales.ServerSettingsAddressHint(), func() {
				s.keyboard(ui.TextInput(addr.text).Placeholder("https://music.example.com"), fieldURL).Key(serverAddressKey).Style(s.lk.wideField(260)).Label(locales.LibrefmSettingsAddress())
			})
			s.rowOf(locales.ServerSettingsUser(), locales.ServerSettingsUserHint(), func() {
				s.keyboard(ui.TextInput(user.text), fieldCode).Key(serverUserKey).Style(s.lk.wideField(260)).Label(locales.ServerSettingsUser())
			})
			s.rowOf(locales.ServerSettingsPassword(), "", func() {
				s.keyboard(ui.TextInput(password.text).Password(true), fieldCode).Key(serverPasswordKey).Style(s.lk.wideField(260)).Label(locales.ServerSettingsPassword())
			})
			ui.Show(func() bool { return plainHTTP(addr.text.Get()) }, func() {
				ui.Text(locales.ServerSettingsPlain()).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger), style.Padding(8, 0), style.MaxWidth(720))
			})
			busy := strings.HasPrefix(s.signingIn, "server")
			test, signIn := locales.ServerSettingsTest(), locales.ServerSettingsSignIn()
			switch s.signingIn {
			case "server-test":
				test = locales.ServerSettingsTesting()
			case "server":
				signIn = locales.ServerSettingsSigningIn()
			}
			// The row wraps, as three buttons outgrow a phone's width in
			// some languages.
			ui.Row().Style(style.Gap(8), style.Wrap(true), style.Padding(12, 0)).Children(func() {
				s.button("server-in", signIn, true).Disabled(func() bool {
					return busy || strings.TrimSpace(addr.text.Get()) == "" || password.text.Get() == ""
				}).OnClick(func() {
					a, u, p := strings.TrimSpace(addr.text.Peek()), strings.TrimSpace(user.text.Peek()), password.text.Peek()
					s.account("server", "", func(ctx context.Context) error {
						status, err := s.svc.Accounts.ServerLogin(ctx, a, u, p)
						if err == nil {
							s.update(func() {
								password.text.Set("") // it stays no longer than the sign-in
								s.tell(notice(locales.ServerSettingsSignedIn(status.Server.Name)))
							})
						}
						return err
					})
				})
				// Plex signs in by a code, with the address or none. The
				// button stays enabled while its sign-in runs, so that the
				// focus comes back to it as its dialog closes: a press
				// meanwhile does nothing.
				plexIn := s.button("server-plex", locales.ServerSettingsPlex(), false).OnClick(func() {
					if !strings.HasPrefix(s.signingIn, "server") {
						s.startPlex(strings.TrimSpace(addr.text.Peek()))
					}
				})
				if s.plex.refocus {
					s.plex.refocus = false
					s.focusOn(plexIn)
				}
				s.button("server-test", test, false).Disabled(func() bool { return busy || strings.TrimSpace(addr.text.Get()) == "" }).OnClick(func() {
					a, u, p := strings.TrimSpace(addr.text.Peek()), strings.TrimSpace(user.text.Peek()), password.text.Peek()
					s.account("server-test", "", func(ctx context.Context) error {
						check, err := s.svc.Accounts.ServerTest(ctx, a, u, p)
						if err == nil {
							s.update(func() {
								s.tell(notice(locales.ServerSettingsAnswers(check.Name, check.Version)))
							})
						}
						return err
					})
				})
			})
		})
		s.plexPicker()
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
	}, "sign out", "log out", "navidrome", "jellyfin", "subsonic", "plex")
	if sv.Plain {
		s.found("", locales.ServerSettingsPlain(), func() {
			ui.Text(locales.ServerSettingsPlain()).Style(style.FontSize(s.lk.smallSize()), style.TextColor(s.lk.danger), style.Padding(8, 0), style.MaxWidth(720))
		})
	}
	s.row(locales.ServerSettingsQuality(), locales.ServerSettingsQualityHint(), func() {
		first := 0
		for i, q := range settings.ServerQualities {
			if q == s.set.ServerQuality {
				first = i
			}
		}
		chosen := ui.NewSignal(first)
		s.segmented("server-quality", locales.ServerSettingsQuality(), chosen, func() {
			s.set.ServerQuality = settings.ServerQualities[chosen.Peek()]
			s.save()
		}, serverQualityLabels()...)
	}, "bitrate", "transcode", "kbit/s", "opus", "mp3")
	s.meteredServerQualityRow()
	if sv.Waiting > 0 {
		s.hint(waitingText(sv.Waiting, "play", sv.Name))
	}
}

// meteredServerQualityRow chooses the quality of the server's tracks over a
// metered connection, which on a phone is its mobile data (#1620): at first, as
// Server quality has it.
func (s *shell) meteredServerQualityRow() {
	title, about := meteredServerQualityWords()
	labels := serverQualityLabels()
	labels[0] = locales.ServerSettingsQualitySame()
	chosen := ui.NewSignal(labels[slices.Index(settings.ServerQualities, s.set.ServerQualityOnMetered)])
	s.row(title, about, func() {
		s.selectOf(chosen, labels).Key("server-quality-metered").Style(s.lk.wideField(260)).Label(title).OnChange(func() {
			s.set.ServerQualityOnMetered = settings.ServerQualities[slices.Index(labels, chosen.Peek())]
			s.save()
		})
	}, "cellular", "metered", "hotspot", "bitrate", "transcode")
}

// meteredServerQualityWords are the title of meteredServerQualityRow and what it
// says of it.
func meteredServerQualityWords() (title, about string) {
	if onPhone {
		return locales.ServerSettingsQualityMobile(), locales.ServerSettingsQualityMobileAbout()
	}
	return locales.ServerSettingsQualityMetered(), locales.ServerSettingsQualityMeteredAbout()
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
