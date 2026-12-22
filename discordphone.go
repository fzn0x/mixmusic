package main

import (
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

// A phone's or a tablet's Discord status (#1151) is chosen in Settings ›
// Accounts, below the scrobblers (Libre.fm's group, at 30), as a phone has
// no On the desktop section: the switch, what keeps the status from
// showing, the application's ID, and the rows of what the status shows
// that a computer has (discordstatus.go), in a phone's words. They show
// only where the build has discordphone's module, Android's with Discord's
// Social SDK, and never in the TV build: there's no Discord app for TVs.
func init() { addSettings("accounts", 40, (*shell).phoneDiscordSettings) }

// discordOnPhone tells whether this phone or tablet can show what plays on
// Discord: app.PhoneDiscord. Tests set it.
var discordOnPhone = app.PhoneDiscord

// discordMissingOnPhone tells whether the Discord app was missing or signed
// out as MixMusic last told it what plays: app.PhoneDiscordMissing. Tests
// set it.
var discordMissingOnPhone = app.PhoneDiscordMissing

// phoneDiscordSettings are the rows of a phone's Discord status.
func (s *shell) phoneDiscordSettings(c *ui.Context) {
	if !onPhone || onTVBuild() || !discordOnPhone() {
		return
	}
	s.group(c, "Discord", func() {
		title := locales.DesktopSettingsDiscordTitle()
		s.row(c, title, locales.DesktopSettingsDiscordAboutDevice(), func() {
			if s.switchOf(c.Key("discord"), &s.set.DiscordPresence).Label(title).Changed() {
				s.save()
			}
		}, "discord status rich presence")
		if !s.set.DiscordPresence {
			return
		}
		// The app tells the windows once it changes.
		if discordMissingOnPhone() {
			note := locales.DiscordDeviceMissing()
			s.found(c, "", note, func() {
				ui.Text(c, note).FontSize(s.lk.smallSize()).TextColor(s.lk.danger).Padding(12, 0).MaxWidth(720)
			})
		}
		s.discordAppRow(c)
		s.discordStatusRows(c)
	})
}
