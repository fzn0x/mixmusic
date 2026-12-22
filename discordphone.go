package main

import (
	"context"
	"errors"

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
func (s *shell) phoneDiscordSettings(c *ui.Context) {
	if !onPhone || onTVBuild() || !discordOnPhone() {
		return
	}
	s.group(c, "Discord", func() {
		title, about := locales.DesktopSettingsDiscordTitle(), locales.DesktopSettingsDiscordAboutDevice()
		links := discordLinksOnPhone()
		if links {
			about = locales.DiscordAboutLinked()
		}
		s.row(c, title, about, func() {
			if s.switchOf(c.Key("discord"), &s.set.DiscordPresence).Label(title).Changed() {
				s.save()
			}
		}, "discord status rich presence")
		if links {
			s.phoneDiscordAccountRow(c)
		}
		if !s.set.DiscordPresence {
			return
		}
		if !links {
			// The app tells the windows once it changes.
			if discordMissingOnPhone() {
				note := locales.DiscordDeviceMissing()
				s.found(c, "", note, func() {
					ui.Text(c, note).FontSize(s.lk.smallSize()).TextColor(s.lk.danger).Padding(12, 0).MaxWidth(720)
				})
			}
			s.discordAppRow(c)
		}
		s.discordStatusRows(c)
	})
}

// phoneDiscordAccountRow links the Discord account an iPhone's or an
// iPad's status shows on, on Discord's page, which the app opens in the
// Discord app or in a sheet of Discord's site, or names the account linked,
// with unlink, which asks first. The account outlives the switch, which
// it shows beside either way. A page the user closed tells nothing.
func (s *shell) phoneDiscordAccountRow(c *ui.Context) {
	name, read := discordAccountOnPhone()
	busy := s.signingIn == "discord"
	if name == "" {
		label := locales.DiscordLink()
		if busy {
			label = locales.DiscordLinking()
		}
		s.row(c, locales.DiscordAccount(), locales.DiscordAccountAbout(), func() {
			if s.button(c, "discord-link", label, true).Disabled(busy || !read).Clicked() {
				s.account("discord", "", func(ctx context.Context) error {
					name, err := linkDiscord(s, ctx)
					if errors.Is(err, app.ErrDiscordLinkCanceled) {
						return nil
					}
					if err == nil {
						s.update(func() { s.notes = append(s.notes, notice(locales.DiscordLinkedAs(name))) })
					}
					return err
				})
			}
		}, "link discord account sign in log in")
		return
	}
	s.row(c, locales.DiscordLinkedAs(name), locales.DiscordLinkedAbout(), func() {
		if s.button(c, "discord-unlink", locales.DiscordUnlink(), false).Disabled(busy).Clicked() {
			s.ask(locales.DiscordUnlinkTitle(), locales.DiscordUnlinkBody(name), locales.DiscordUnlink(), func() {
				s.account("discord", "", func(ctx context.Context) error { return unlinkDiscord(s, ctx) })
			})
		}
	}, "unlink discord account sign out log out")
}
