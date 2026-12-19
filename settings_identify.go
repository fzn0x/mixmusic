package main

import (
	"errors"
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/recognize"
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
func (s *shell) identifyDraft(key string) *draft {
	d := s.drafts[key]
	if d == nil {
		d = &draft{}
		s.drafts[key] = d
	}
	return d
}

// identifySettings are the group Identify a song of Settings › Playback
// (#637): the key of the service, kept in the credential store, or the
// form that adds one; Play a song once it's named; Keep a history. A
// phone has them too, as it hears its microphone (#1305).
func (s *shell) identifySettings(c *ui.Context) {
	id := &s.set.Identify
	s.group(c, locales.IdentifyTitle(), func() {
		key := s.a.IdentifyKeyStatus()
		if key.Service != "" {
			name := app.IdentifyServiceName(key.Service)
			s.row(c, name, locales.IdentifySettingsKept(key.Hint, name, secretWhere()), func() {
				if s.button(c, "identify-key-remove", locales.ComputerSettingsRemove(), false).Clicked() {
					if err := s.a.ClearIdentifyKey(); err != nil {
						s.notes = append(s.notes, noticeOf(err))
					}
				}
			}, "song recognition shazam audd acrcloud key token")
		} else {
			s.found(c, locales.IdentifyTitle(), locales.IdentifySettingsAbout(), func() { s.identifyKeyForm(c) })
		}
		s.row(c, locales.IdentifySettingsPlay(), locales.IdentifySettingsPlayDesc(), func() {
			if s.switchOf(c.Key("identify-play"), &id.Play).Label(locales.IdentifySettingsPlay()).Changed() {
				s.save()
			}
		}, "song recognition shazam")
		s.row(c, locales.IdentifySettingsHistory(), deviceWords(locales.IdentifySettingsHistoryDesc, locales.IdentifySettingsHistoryDescDevice), func() {
			if s.switchOf(c.Key("identify-history"), &id.History).Label(locales.IdentifySettingsHistory()).Changed() {
				s.save()
			}
		}, "song recognition shazam identified")
	})
}

// identifyKeyForm adds the key of a service: AudD's API token, or an
// ACRCloud project's host, access key and access secret, each with how to
// get it. What is sent, and when, comes first.
func (s *shell) identifyKeyForm(c *ui.Context) {
	k := &s.lk
	ui.Text(c, locales.IdentifySettingsAbout()).FontSize(k.smallSize()).TextColor(k.muted).MaxWidth(720).Padding(8, 0)
	at := s.identifyDraft(identifyServiceAt)
	services := app.IdentifyServices
	i := max(0, slices.Index(services, at.text))
	s.row(c, locales.IdentifySettingsService(), "", func() {
		if s.segmented(c, "identify-service", locales.IdentifySettingsService(), &i, "AudD", "ACRCloud") {
			at.text = services[i]
		}
	})
	service := services[i]
	token, host := s.identifyDraft(identifyTokenKey), s.identifyDraft(identifyHostKey)
	access, secret := s.identifyDraft(identifyAccessKey), s.identifyDraft(identifySecretKey)
	if service == app.IdentifyAudD {
		ui.Text(c, locales.IdentifySettingsAudDSteps()).FontSize(k.smallSize()).MaxWidth(720)
		s.linkOf(c, "dashboard.audd.io", "https://dashboard.audd.io/")
		s.row(c, locales.IdentifySettingsToken(), "", func() {
			keyboard(ui.TextInput(c.Key(identifyTokenKey), &token.text), fieldCode).Password().Width(260).Label(locales.IdentifySettingsToken())
		})
	} else {
		ui.Text(c, locales.IdentifySettingsACRSteps()).FontSize(k.smallSize()).MaxWidth(720)
		s.linkOf(c, "console.acrcloud.com", "https://console.acrcloud.com/")
		s.row(c, locales.IdentifySettingsHost(), "", func() {
			keyboard(ui.TextInput(c.Key(identifyHostKey), &host.text), fieldURL).Placeholder("identify-eu-west-1.acrcloud.com").
				Width(260).Label(locales.IdentifySettingsHost())
		})
		s.row(c, locales.IdentifySettingsAccessKey(), "", func() {
			keyboard(ui.TextInput(c.Key(identifyAccessKey), &access.text), fieldCode).Width(260).Label(locales.IdentifySettingsAccessKey())
		})
		s.row(c, locales.IdentifySettingsAccessSecret(), "", func() {
			keyboard(ui.TextInput(c.Key(identifySecretKey), &secret.text), fieldCode).Password().Width(260).Label(locales.IdentifySettingsAccessSecret())
		})
	}
	ui.Row(c).Padding(12, 0).Children(func() {
		if s.button(c, "identify-key-save", locales.IdentifySettingsSave(), true).Clicked() {
			key := app.IdentifyKey{Service: service, Token: token.text, Host: host.text, AccessKey: access.text, AccessSecret: secret.text}
			switch err := s.a.SetIdentifyKey(key); {
			case errors.Is(err, recognize.ErrHost):
				s.notes = append(s.notes, noticeOf(errors.New(locales.IdentifySettingsBadHost())))
			case errors.Is(err, app.ErrNoIdentifyKey):
				s.notes = append(s.notes, noticeOf(errors.New(locales.IdentifySettingsMissing())))
			case err != nil:
				s.notes = append(s.notes, noticeOf(err))
			default:
				// The secrets stay no longer than this.
				token.text, secret.text, access.text = "", "", ""
			}
		}
	})
}
