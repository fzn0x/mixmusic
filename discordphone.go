package main

import (
	"context"
	"errors"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

// A phone's or a tablet's Discord status (#1151) is chosen in Settings ›
// Accounts, below the scrobblers (Libre.fm's group, at 30), as a phone has
// no On the desktop section: the switch, what keeps the status from
// showing, the application's ID, and the rows of what the status shows
// that a computer has (discordstatus.go), in a phone's words. They show
// only where the build has discordphone's module, Android's or iOS's with
// Discord's Social SDK, and never in the TV build: there's no Discord app
// for TVs. An iPhone or an iPad links the user's Discord account there, in
// place of the application's ID, which its build fixes.
func init() { addSettings("accounts", 40, (*shell).phoneDiscordSettings) }

// discordOnPhone tells whether this phone or tablet can show what plays on
// Discord: app.PhoneDiscord. Tests set it.
var discordOnPhone = app.PhoneDiscord

// discordMissingOnPhone tells whether the Discord app was missing or signed
// out as MixMusic last told it what plays: app.PhoneDiscordMissing. Tests
// set it.
var discordMissingOnPhone = app.PhoneDiscordMissing

// discordLinksOnPhone tells whether this phone or tablet shows the status
// only for a Discord account the user links, as an iPhone and an iPad do:
// app.PhoneDiscordLinks. Tests set it.
var discordLinksOnPhone = app.PhoneDiscordLinks

// discordAccountOnPhone is the name of the Discord account linked, and
// whether it's read yet: app.PhoneDiscordAccount. Tests set it.
var discordAccountOnPhone = app.PhoneDiscordAccount

// linkDiscord and unlinkDiscord link the user's Discord account on an
// iPhone or an iPad, and forget it: the app's Accounts' LinkDiscord and
// UnlinkDiscord. Tests set them.
var (
	linkDiscord   = func(s *shell, ctx context.Context) (string, error) { return s.svc.Accounts.LinkDiscord(ctx) }
	unlinkDiscord = func(s *shell, ctx context.Context) error { return s.svc.Accounts.UnlinkDiscord(ctx) }
)

// phoneDiscordSettings are the rows of a phone's Discord status.
func (s *shell) phoneDiscordSettings() {
	if !onPhone || onTVBuild() || !discordOnPhone() {
		return
	}
	s.group("Discord", func() {
		title, about := locales.DesktopSettingsDiscordTitle(), locales.DesktopSettingsDiscordAboutDevice()
		links := discordLinksOnPhone()
		if links {
			about = locales.DiscordAboutLinked()
		}
		s.row(title, about, func() {
			// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.switchOf(&s.set.DiscordPresence).Label(title).Changed() {
				s.save()
			}
		}, "discord status rich presence")
		if links {
			s.phoneDiscordAccountRow()
		}
		if !s.set.DiscordPresence {
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !links {
			// The app tells the windows once it changes.
			if discordMissingOnPhone() {
				note := locales.DiscordDeviceMissing()
				s.found("", note, func() {
					// TODO(mygo 1.0): .FontSize(s.lk.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(s.lk.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(note).Style(style.FontSize(s.lk.smallSize()), style.TextColor(s.lk.danger), style.Padding(12, 0), style.MaxWidth(720))
				})
			}
			s.discordAppRow()
		}
		s.discordStatusRows()
	})
}

// phoneDiscordAccountRow links the Discord account an iPhone's or an
// iPad's status shows on, on Discord's page, which the app opens in the
// Discord app or in a sheet of Discord's site, or names the account linked,
// with unlink, which asks first. The account outlives the switch, which it
// shows beside either way. While the link waits for the user, cancel ends
// it, as coming back from the Discord app without deciding tells the app
// nothing; a page the user closed or a link cancelled tells nothing.
func (s *shell) phoneDiscordAccountRow() {
	name, read := discordAccountOnPhone()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if name == "" {
		linking := s.discordLink != nil
		label := locales.DiscordLink()
		if linking {
			label = locales.DiscordLinking()
		}
		s.row(locales.DiscordAccount(), locales.DiscordAccountAbout(), func() {
			ui.Row().Style(style.Gap(8)).Children(func() {
				s.button("discord-link", label, true).Disabled(linking || !read).OnClick(func() {
					s.linkDiscordAccount()
				})
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				if linking && s.button("discord-link-cancel", locales.LibraryCancel(), false).Clicked() {
					s.discordLink()
				}
			})
		}, "link discord account sign in log in")
		return
	}
	busy := s.signingIn == "discord"
	s.row(locales.DiscordLinkedAs(name), locales.DiscordLinkedAbout(), func() {
		s.button("discord-unlink", locales.DiscordUnlink(), false).Disabled(busy).OnClick(func() {
			s.ask(locales.DiscordUnlinkTitle(), locales.DiscordUnlinkBody(name), locales.DiscordUnlink(), func() {
				s.account("discord", "", func(ctx context.Context) error { return unlinkDiscord(s, ctx) })
			})
		})
	}, "unlink discord account sign out log out")
}

// linkDiscordAccount links the Discord account beside the main thread, for
// 10 minutes at most, which cancel ends sooner: a toast names the account
// linked, or tells why Discord didn't link it.
func (s *shell) linkDiscordAccount() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	s.discordLink = cancel
	go func() {
		defer cancel()
		name, err := linkDiscord(s, ctx)
		s.update(func() {
			s.discordLink = nil
			switch {
			case errors.Is(err, app.ErrDiscordLinkCanceled), errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
				// Closed, cancelled or given up on: the row offers it again.
			case err != nil:
				s.notes = append(s.notes, wordsNotice(err))
			default:
				s.notes = append(s.notes, notice(locales.DiscordLinkedAs(name)))
			}
		})
	}()
}
