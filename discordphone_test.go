package main

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

// withPhoneDiscord has the test run on a phone, or a computer, whose build
// has discordphone's module or not, and is the TV's or not.
func withPhoneDiscord(t *testing.T, phone, module, tv bool) {
	t.Helper()
	wasPhone, wasModule, wasTV := onPhone, discordOnPhone, onTVBuild
	t.Cleanup(func() { onPhone, discordOnPhone, onTVBuild = wasPhone, wasModule, wasTV })
	onPhone = phone
	discordOnPhone = func() bool { return module }
	onTVBuild = func() bool { return tv }
}

// TestPhoneDiscordRows shows a phone's Discord status in Settings ›
// Accounts, below the scrobblers, only where its build has discordphone's
// module (#1151): the switch, with what it needs on a phone, and the rows
// of what the status shows, as a computer has them, which the switch hides.
// A phone without the module, as every build is for now, shows none, nor
// does the TV build, and a computer keeps its own in On the desktop.
func TestPhoneDiscordRows(t *testing.T) {
	title, about := locales.DesktopSettingsDiscordTitle(), locales.DesktopSettingsDiscordAboutDevice()
	rows := []string{"Preview", "Activity", "Member list shows", "First line", "Second line", "Large picture", "Time left", "Button 1", "Keep while paused"}
	for _, c := range []struct {
		phone, module, tv, shown bool
	}{
		{true, false, false, false},
		{false, true, false, false},
		{true, true, true, false},
		{true, true, false, true},
	} {
		withPhoneDiscord(t, c.phone, c.module, c.tv)
		s := newTestShell(t)
		tt := testerOf(t, s, 1280, 9000)
		show(s, tt, "/settings/accounts")
		if got := tt.HasText(about); got != c.shown {
			t.Errorf("on a phone %v with the module %v, the TV's %v, Accounts shows Discord's switch %v: %q", c.phone, c.module, c.tv, got, tt.Texts())
			continue
		}
		if !c.shown {
			continue
		}
		above := float32(0)
		for _, text := range append([]string{"Libre.fm", "discord", title}, rows...) {
			r, ok := tt.Find(text)
			if !ok || r.Y <= above {
				t.Fatalf("a phone's Accounts shows %q out of place: %q", text, tt.Texts())
			}
			above = r.Y
		}
		clickRole(t, s, tt, ui.RoleSwitch, title)
		if s.svc.Preferences.Get().DiscordPresence {
			t.Error("a phone's switch didn't turn Discord's status off")
		}
		for _, text := range rows {
			if _, ok := tt.Find(text); ok {
				t.Errorf("with the status off, a phone shows %q", text)
			}
		}
		if !tt.HasText(about) {
			t.Error("with the status off, a phone's switch is gone")
		}
	}
}

// TestPhoneDiscordFind finds a phone's Discord rows in the search of the
// settings once its build has the module, and none without (#1151).
func TestPhoneDiscordFind(t *testing.T) {
	for _, module := range []bool{false, true} {
		withPhoneDiscord(t, true, module, false)
		s := newTestShell(t)
		const q = "show what plays on discord"
		none := slices.Contains(paneTexts(t, s, settingsPath("", q)), locales.SettingsNoMatch(q))
		if none == module {
			t.Errorf("with the module %v, a phone's search for %q finds nothing %v", module, q, none)
		}
	}
}
