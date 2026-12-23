package main

import (
	"errors"
	"slices"

	"github.com/egoist/mygo/style"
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
func (s *shell) identifySettings() {
	id := &s.set.Identify
	s.group(locales.IdentifyTitle(), func() {
		key := s.a.IdentifyKeyStatus()
		if key.Service != "" {
			name := app.IdentifyServiceName(key.Service)
			s.row(name, locales.IdentifySettingsKept(key.Hint, name, secretWhere()), func() {
				// TODO(mygo 1.0): this handler changes s.notes, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				s.button("identify-key-remove", locales.ComputerSettingsRemove(), false).OnClick(func() {
					if err := s.a.ClearIdentifyKey(); err != nil {
						s.notes = append(s.notes, noticeOf(err))
					}
				})
			}, "song recognition shazam audd acrcloud key token")
		} else {
			s.found(locales.IdentifyTitle(), locales.IdentifySettingsAbout(), func() { s.identifyKeyForm() })
		}
		s.row(locales.IdentifySettingsPlay(), locales.IdentifySettingsPlayDesc(), func() {
			// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.switchOf(&id.Play).Label(locales.IdentifySettingsPlay()).Changed() {
				s.save()
			}
		}, "song recognition shazam")
		s.row(locales.IdentifySettingsHistory(), deviceWords(locales.IdentifySettingsHistoryDesc, locales.IdentifySettingsHistoryDescDevice), func() {
			// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.switchOf(&id.History).Label(locales.IdentifySettingsHistory()).Changed() {
				s.save()
			}
		}, "song recognition shazam identified")
	})
}

// identifyKeyForm adds the key of a service: AudD's API token, or an
// ACRCloud project's host, access key and access secret, each with how to
// get it. What is sent, and when, comes first.
func (s *shell) identifyKeyForm() {
	k := &s.lk
	// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(locales.IdentifySettingsAbout()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(720), style.Padding(8, 0))
	at := s.identifyDraft(identifyServiceAt)
	services := app.IdentifyServices
	i := max(0, slices.Index(services, at.text))
	s.row(locales.IdentifySettingsService(), "", func() {
		if s.segmented("identify-service", locales.IdentifySettingsService(), &i, "AudD", "ACRCloud") {
			at.text = services[i]
		}
	})
	service := services[i]
	token, host := s.identifyDraft(identifyTokenKey), s.identifyDraft(identifyHostKey)
	access, secret := s.identifyDraft(identifyAccessKey), s.identifyDraft(identifySecretKey)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if service == app.IdentifyAudD {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.IdentifySettingsAudDSteps()).Style(style.FontSize(k.smallSize()), style.MaxWidth(720))
		s.linkOf("dashboard.audd.io", "https://dashboard.audd.io/")
		s.row(locales.IdentifySettingsToken(), "", func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep token.text in a *ui.Signal and pass it
			keyboard(ui.TextInput(&token.text).Key(identifyTokenKey), fieldCode).Password(true).Style(style.Width(260)).Label(locales.IdentifySettingsToken())
		})
	} else {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.IdentifySettingsACRSteps()).Style(style.FontSize(k.smallSize()), style.MaxWidth(720))
		s.linkOf("console.acrcloud.com", "https://console.acrcloud.com/")
		s.row(locales.IdentifySettingsHost(), "", func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep host.text in a *ui.Signal and pass it
			keyboard(ui.TextInput(&host.text).Key(identifyHostKey), fieldURL).Placeholder("identify-eu-west-1.acrcloud.com").
				Style(style.Width(260)).Label(locales.IdentifySettingsHost())
		})
		s.row(locales.IdentifySettingsAccessKey(), "", func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep access.text in a *ui.Signal and pass it
			keyboard(ui.TextInput(&access.text).Key(identifyAccessKey), fieldCode).Style(style.Width(260)).Label(locales.IdentifySettingsAccessKey())
		})
		s.row(locales.IdentifySettingsAccessSecret(), "", func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep secret.text in a *ui.Signal and pass it
			keyboard(ui.TextInput(&secret.text).Key(identifySecretKey), fieldCode).Password(true).Style(style.Width(260)).Label(locales.IdentifySettingsAccessSecret())
		})
	}
	ui.Row().Style(style.Padding(12, 0)).Children(func() {
		// TODO(mygo 1.0): this handler changes s.notes, token.text, secret.text, access.text, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.button("identify-key-save", locales.IdentifySettingsSave(), true).OnClick(func() {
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
		})
	})
}
