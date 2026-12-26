package main

import (
	"errors"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/recognize"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// Identify a song comes after the sleep timer, as both run beside what
// plays (sleeptimer.go, at 35).
func init() { addSettings("playback", 37, (*shell).identifySettings) }

// The keys of the drafts of the key's fields.
const (
	identifyTokenKey  = "identify-token"
	identifyHostKey   = "identify-host"
	identifyAccessKey = "identify-access"
	identifySecretKey = "identify-secret"
	identifyServiceAt = "identify-service"
)

// identifyDraft is the draft of a field of the key, by its key.
func (s *shell) identifyDraft(key string) *draft { return s.textDraft(key) }

// identifySettings are the group Identify a song of Settings › Playback
// (#637): the key of the service, kept in the credential store, or the
// form that adds one; Play a song once it's named; Keep a history. A
// phone has them too, as it hears its microphone (#1305).
func (s *shell) identifySettings() {
	s.group(locales.IdentifyTitle(), func() {
		key := s.a.IdentifyKeyStatus()
		if key.Service != "" {
			name := app.IdentifyServiceName(key.Service)
			s.row(name, locales.IdentifySettingsKept(key.Hint, name, secretWhere()), func() {
				s.button("identify-key-remove", locales.ComputerSettingsRemove(), false).OnClick(func() {
					if err := s.a.ClearIdentifyKey(); err != nil {
						s.tell(noticeOf(err))
					}
					s.touch()
				})
			}, "song recognition shazam audd acrcloud key token")
		} else {
			s.found(locales.IdentifyTitle(), locales.IdentifySettingsAbout(), func() { s.identifyKeyForm() })
		}
		s.row(locales.IdentifySettingsPlay(), locales.IdentifySettingsPlayDesc(), func() {
			s.toggle(func(st *settings.Settings) *bool { return &st.Identify.Play }, locales.IdentifySettingsPlay()).Key("identify-play")
		}, "song recognition shazam")
		s.row(locales.IdentifySettingsHistory(), deviceWords(locales.IdentifySettingsHistoryDesc, locales.IdentifySettingsHistoryDescDevice), func() {
			s.toggle(func(st *settings.Settings) *bool { return &st.Identify.History }, locales.IdentifySettingsHistory()).Key("identify-history")
		}, "song recognition shazam identified")
	})
}

// identifyKeyForm adds the key of a service: AudD's API token, or an
// ACRCloud project's host, access key and access secret, each with how to
// get it. What is sent, and when, comes first.
func (s *shell) identifyKeyForm() {
	k := &s.lk
	ui.Text(locales.IdentifySettingsAbout()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(720), style.Padding(14, 0))
	at := s.identifyDraft(identifyServiceAt)
	services := app.IdentifyServices
	// The service chosen: the first, until the user chooses.
	service := func() string {
		if v := at.text.Get(); slices.Contains(services, v) {
			return v
		}
		return services[0]
	}
	i := ui.NewSignal(max(0, slices.Index(services, ui.Untrack(service))))
	s.row(locales.IdentifySettingsService(), "", func() {
		s.segmented("identify-service", locales.IdentifySettingsService(), i, func() { at.text.Set(services[i.Peek()]) }, "AudD", "ACRCloud")
	})
	token, host := s.identifyDraft(identifyTokenKey), s.identifyDraft(identifyHostKey)
	access, secret := s.identifyDraft(identifyAccessKey), s.identifyDraft(identifySecretKey)
	ui.DynamicOn(service, func(service string) {
		if service == app.IdentifyAudD {
			s.identifyStep(locales.IdentifySettingsAudDSteps(), "dashboard.audd.io", "https://dashboard.audd.io/")
			s.row(locales.IdentifySettingsToken(), "", func() {
				s.keyboard(ui.TextInput(token.text), fieldCode).Password(true).Key(identifyTokenKey).Style(s.lk.wideField(260)).Label(locales.IdentifySettingsToken())
			})
			return
		}
		s.identifyStep(locales.IdentifySettingsACRSteps(), "console.acrcloud.com", "https://console.acrcloud.com/")
		s.row(locales.IdentifySettingsHost(), "", func() {
			s.keyboard(ui.TextInput(host.text), fieldURL).Placeholder("identify-eu-west-1.acrcloud.com").
				Key(identifyHostKey).Style(s.lk.wideField(260)).Label(locales.IdentifySettingsHost())
		})
		s.row(locales.IdentifySettingsAccessKey(), "", func() {
			s.keyboard(ui.TextInput(access.text), fieldCode).Key(identifyAccessKey).Style(s.lk.wideField(260)).Label(locales.IdentifySettingsAccessKey())
		})
		s.row(locales.IdentifySettingsAccessSecret(), "", func() {
			s.keyboard(ui.TextInput(secret.text), fieldCode).Password(true).Key(identifySecretKey).Style(s.lk.wideField(260)).Label(locales.IdentifySettingsAccessSecret())
		})
	})
	ui.Row().Style(style.Padding(12, 0)).Children(func() {
		s.button("identify-key-save", locales.IdentifySettingsSave(), true).OnClick(func() {
			key := app.IdentifyKey{Service: ui.Untrack(service), Token: token.text.Peek(), Host: host.text.Peek(), AccessKey: access.text.Peek(), AccessSecret: secret.text.Peek()}
			switch err := s.a.SetIdentifyKey(key); {
			case errors.Is(err, recognize.ErrHost):
				s.tell(noticeOf(errors.New(locales.IdentifySettingsBadHost())))
			case errors.Is(err, app.ErrNoIdentifyKey):
				s.tell(noticeOf(errors.New(locales.IdentifySettingsMissing())))
			case err != nil:
				s.tell(noticeOf(err))
			default:
				// The secrets stay no longer than this.
				token.text.Set("")
				secret.text.Set("")
				access.text.Set("")
				s.touch()
			}
		})
	})
}

// identifyStep says how to get a service's key, with the link to where
// under it: one child of the group, padded as its rows are, as the group
// draws a line between each two.
func (s *shell) identifyStep(text, label, url string) {
	k := &s.lk
	ui.Column().Style(style.Gap(4), style.Padding(14, 0), style.MaxWidth(720)).Children(func() {
		ui.Text(text).Style(style.FontSize(k.bodySize()))
		s.linkOf(label, url).Style(style.FontSize(k.bodySize()), style.AlignSelf(style.Start))
	})
}
