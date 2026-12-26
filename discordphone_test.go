package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// withPhoneDiscord has the test run on a phone, or a computer, whose build
// has discordphone's module or not, and is the TV's or not, with the
// Discord app there.
func withPhoneDiscord(t *testing.T, phone, module, tv bool) {
	t.Helper()
	wasPhone, wasModule, wasTV, wasMissing := onPhone, discordOnPhone, onTVBuild, discordMissingOnPhone
	wasLinks, wasAccount, wasLink, wasUnlink := discordLinksOnPhone, discordAccountOnPhone, linkDiscord, unlinkDiscord
	t.Cleanup(func() {
		onPhone, discordOnPhone, onTVBuild, discordMissingOnPhone = wasPhone, wasModule, wasTV, wasMissing
		discordLinksOnPhone, discordAccountOnPhone, linkDiscord, unlinkDiscord = wasLinks, wasAccount, wasLink, wasUnlink
	})
	onPhone = phone
	discordOnPhone = func() bool { return module }
	onTVBuild = func() bool { return tv }
	discordMissingOnPhone = func() bool { return false }
	// Android's, which links no account.
	discordLinksOnPhone = func() bool { return false }
	discordAccountOnPhone = func() (string, bool) { return "", true }
}

// onIPhoneLinking has the test run on an iPhone whose build has
// discordphone's module, whose status shows for a linked account alone
// (#1151): account is the name of the one linked, "" for none, which link
// and unlink set as the app's would.
func onIPhoneLinking(t *testing.T, account *atomic.Pointer[string]) {
	t.Helper()
	withPhoneDiscord(t, true, true, false)
	discordLinksOnPhone = func() bool { return true }
	discordAccountOnPhone = func() (string, bool) { return *account.Load(), true }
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

// TestPhoneDiscordPreviewName names a phone's preview MixMusic while what
// follows "Listening to" is empty, whatever the application, as the phone's
// status says it: the SDK would say "Game" (#1151).
func TestPhoneDiscordPreviewName(t *testing.T) {
	withPhoneDiscord(t, true, true, false)
	s := newTestShell(t)
	s.setPref(func(st *settings.Settings) { st.DiscordAppID = "123456789012345678" })
	s.save()
	tt := testerOf(t, s, 1280, 9000)
	show(s, tt, "/settings/accounts")
	if _, ok := tt.Find("Listening to MixMusic"); !ok {
		t.Errorf("a phone with its own application previews %q", tt.Texts())
	}
	if _, ok := tt.Find("Listening to your application"); ok {
		t.Error("a phone previews the name of its own application, which its status doesn't show")
	}
}

// TestPhoneDiscordMissing tells, under a phone's Discord switch, that the
// Discord app is missing or signed out while it was as MixMusic last told
// it what plays, and nothing once it's there or the status is off (#1151).
func TestPhoneDiscordMissing(t *testing.T) {
	note, title := locales.DiscordDeviceMissing(), locales.DesktopSettingsDiscordTitle()
	for _, missing := range []bool{false, true} {
		withPhoneDiscord(t, true, true, false)
		discordMissingOnPhone = func() bool { return missing }
		s := newTestShell(t)
		tt := testerOf(t, s, 1280, 9000)
		show(s, tt, "/settings/accounts")
		if got := tt.HasText(note); got != missing {
			t.Errorf("with the Discord app missing %v, a phone's Accounts tells it %v: %q", missing, got, tt.Texts())
			continue
		}
		if !missing {
			continue
		}
		above := float32(0)
		for _, text := range []string{title, note, "Preview"} {
			r, ok := tt.Find(text)
			if !ok || r.Y <= above {
				t.Fatalf("a phone's Accounts shows %q out of place: %q", text, tt.Texts())
			}
			above = r.Y
		}
		clickRole(t, s, tt, ui.RoleSwitch, title)
		if tt.HasText(note) {
			t.Error("with the status off, a phone still tells the Discord app is missing")
		}
	}
}

// TestPhoneDiscordWords words a phone's rows for its status, which is
// always named, MixMusic unless the user names it, whatever its
// application, where a computer's shows the application's name (#1151): the
// Listening to field and its placeholders, the member list's choice, and
// the application's ID, which a copy without an application of its own
// asks for as a computer does.
func TestPhoneDiscordWords(t *testing.T) {
	const own = "Your status goes to Discord as MixMusic's application. To use one of your own, create it in the developer portal and paste its application ID."
	const needed = "This copy of MixMusic has no Discord application of its own: Discord shows what plays as one you create in the developer portal, once you paste its application ID here."
	member := locales.DiscordMemberLineDescriptionDevice()
	for _, c := range []struct{ built, about string }{{builtApp, own}, {"", needed}} {
		withPhoneDiscord(t, true, true, false)
		builtWith(t, c.built)
		s := newTestShell(t)
		s.setPref(func(st *settings.Settings) { st.DiscordMemberLine = settings.DiscordMemberName })
		tt := testerOf(t, s, 1280, 9000)
		show(s, tt, "/settings/accounts")
		for _, text := range []string{c.about, member, locales.DiscordMemberLineNameDevice()} {
			if _, ok := tt.Find(text); !ok {
				t.Errorf("built with %q, a phone's Discord rows don't say %q: %q", c.built, text, tt.Texts())
			}
		}
		for _, text := range tt.Texts() {
			if strings.Contains(text, "application's name") || strings.Contains(text, "Discord shows the name") {
				t.Errorf("built with %q, a phone's Discord rows say %q", c.built, text)
			}
		}
		name := locales.DiscordLineLabel(locales.DiscordName())
		if field, ok := tt.AccessByRole(ui.RoleTextField, name); !ok || field.Placeholder != "MixMusic" {
			t.Errorf("built with %q, a phone's empty %q field shows %q", c.built, name, field.Placeholder)
		}
		if field, ok := tt.AccessByRole(ui.RoleTextField, "Discord application ID"); !ok {
			t.Errorf("built with %q, a phone has no field of the application's ID", c.built)
		} else if want := map[string]string{builtApp: "MixMusic's", "": "Your application's ID"}[c.built]; field.Placeholder != want {
			t.Errorf("built with %q, a phone's field of the application's ID shows %q", c.built, field.Placeholder)
		}
	}
}

// TestPhoneDiscordNoticeName names the notices of Discord's Social SDK,
// which a phone's build that has it lists among the licenses, in the
// language shown, as the other licenses are (#1151).
func TestPhoneDiscordNoticeName(t *testing.T) {
	if _, ok := noticeNames[app.DiscordSDKNotice]; !ok {
		t.Fatal("the SDK's notices have no name in the catalogs")
	}
	was := i18n.Locale()
	i18n.SetLocaleFunc(func() string { return "de" })
	t.Cleanup(func() { i18n.SetLocaleFunc(func() string { return was }) })
	if got := noticeName(app.Notice{Name: app.DiscordSDKNotice}); got != locales.AboutNoticeDiscord() || got == app.DiscordSDKNotice {
		t.Errorf("in German, the SDK's notices are named %q", got)
	}
}

// TestPhoneDiscordLinkRows shows an iPhone's account row under its Discord
// switch, in place of the application's ID, which its build fixes, and of
// the Discord app's note (#1151): link Discord while none is linked, which
// tells the name once linked, and nothing once the page was closed; the
// account's name and unlink once one is.
func TestPhoneDiscordLinkRows(t *testing.T) {
	var account atomic.Pointer[string]
	none, ada := "", "ada"
	account.Store(&none)
	onIPhoneLinking(t, &account)
	var linkErr error
	links, unlinks := 0, 0
	linkDiscord = func(*shell, context.Context) (string, error) {
		links++
		if linkErr != nil {
			return "", linkErr
		}
		account.Store(&ada)
		return ada, nil
	}
	unlinkDiscord = func(*shell, context.Context) error {
		unlinks++
		account.Store(&none)
		return nil
	}
	discordMissingOnPhone = func() bool { return true }
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 9000)
	show(s, tt, "/settings/accounts")
	title := locales.DesktopSettingsDiscordTitle()
	above := float32(0)
	for _, text := range []string{title, locales.DiscordAboutLinked(), locales.DiscordAccount(), locales.DiscordAccountAbout(), "Preview"} {
		r, ok := tt.Find(text)
		if !ok || r.Y <= above {
			t.Fatalf("an iPhone's Accounts shows %q out of place: %q", text, tt.Texts())
		}
		above = r.Y
	}
	for _, text := range []string{locales.DesktopSettingsDiscordAboutDevice(), locales.DiscordDeviceMissing()} {
		if tt.HasText(text) {
			t.Errorf("an iPhone's Accounts says %q", text)
		}
	}
	if _, ok := tt.AccessByRole(ui.RoleTextField, "Discord application ID"); ok {
		t.Error("an iPhone's Accounts asks for the application's ID, which its build fixes")
	}

	linkErr = app.ErrDiscordLinkCanceled
	clickRole(t, s, tt, ui.RoleButton, locales.DiscordLink())
	until(t, s, tt, "the closed page", func() bool { return s.discordLink == nil })
	if links != 1 || len(s.notes) != 0 || tt.HasText(app.ErrDiscordLinkCanceled.Error()) {
		t.Errorf("a closed page linked %d times and tells %+v: %q", links, s.notes, tt.Texts())
	}

	linkErr = nil
	clickRole(t, s, tt, ui.RoleButton, locales.DiscordLink())
	// The row and the toast both say it.
	until(t, s, tt, "the linked account", func() bool {
		return told(s, locales.DiscordLinkedAs("ada"), false) || strings.Count(strings.Join(tt.Texts(), "\n"), locales.DiscordLinkedAs("ada")) >= 2
	})
	until(t, s, tt, "the row of the linked account", func() bool {
		_, unlink := tt.AccessByRole(ui.RoleButton, locales.DiscordUnlink())
		return unlink && !slices.Contains(tt.Texts(), locales.DiscordAccount())
	})

	// Unlink asks first, as the other sign-outs do.
	clickRole(t, s, tt, ui.RoleButton, locales.DiscordUnlink())
	q := s.asking.Peek()
	if q == nil || q.title != locales.DiscordUnlinkTitle() || q.message != locales.DiscordUnlinkBody("ada") || q.ok != locales.DiscordUnlink() {
		t.Fatalf("unlink asks %+v", q)
	}
	if unlinks != 0 {
		t.Fatal("unlink unlinked before the user agreed")
	}
	s.asking.Set(nil)
	q.run()
	until(t, s, tt, "the unlinked account", func() bool { return slices.Contains(tt.Texts(), locales.DiscordAccount()) })
	if unlinks != 1 {
		t.Errorf("unlink unlinked %d times", unlinks)
	}

	// The account outlives the switch, which hides what the status shows.
	clickRole(t, s, tt, ui.RoleSwitch, title)
	tt.Frame()
	if !slices.Contains(tt.Texts(), locales.DiscordAccount()) || tt.HasText("Preview") {
		t.Errorf("with the status off, an iPhone's Accounts shows %q", tt.Texts())
	}
}

// TestPhoneDiscordLinkFails tells, in a toast, why Discord didn't link the
// account, and offers to link it again (#1151).
func TestPhoneDiscordLinkFails(t *testing.T) {
	var account atomic.Pointer[string]
	none := ""
	account.Store(&none)
	onIPhoneLinking(t, &account)
	linkDiscord = func(*shell, context.Context) (string, error) {
		return "", errors.New("Discord didn't link the account: invalid_client")
	}
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 9000)
	show(s, tt, "/settings/accounts")
	clickRole(t, s, tt, ui.RoleButton, locales.DiscordLink())
	const said = "Discord didn't link the account: invalid_client"
	until(t, s, tt, "the toast", func() bool { return told(s, said, true) || tt.HasText(said) })
	until(t, s, tt, "the link button again", func() bool {
		b, ok := tt.AccessByRole(ui.RoleButton, locales.DiscordLink())
		return ok && !b.Disabled
	})
}

// TestPhoneDiscordLinkCancel ends a link that waits for the user, as when
// they came back from the Discord app without deciding, which tells the
// app nothing: cancel shows beside the waiting button, ends the wait
// quietly, and offers to link again. Another sign-in ending meanwhile
// leaves the link waiting (#1151).
func TestPhoneDiscordLinkCancel(t *testing.T) {
	var account atomic.Pointer[string]
	none := ""
	account.Store(&none)
	onIPhoneLinking(t, &account)
	linkDiscord = func(_ *shell, ctx context.Context) (string, error) {
		<-ctx.Done()
		return "", ctx.Err()
	}
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 9000)
	show(s, tt, "/settings/accounts")
	clickRole(t, s, tt, ui.RoleButton, locales.DiscordLink())
	until(t, s, tt, "the waiting link", func() bool {
		b, ok := tt.AccessByRole(ui.RoleButton, locales.DiscordLinking())
		return ok && b.Disabled
	})
	s.signingIn = "" // another sign-in ends
	tt.Frame()
	if b, ok := tt.AccessByRole(ui.RoleButton, locales.DiscordLinking()); !ok || !b.Disabled {
		t.Fatalf("another sign-in's end let the link be pressed again: %q", tt.Texts())
	}
	clickRole(t, s, tt, ui.RoleButton, locales.LibraryCancel())
	until(t, s, tt, "the link offered again", func() bool {
		b, ok := tt.AccessByRole(ui.RoleButton, locales.DiscordLink())
		return ok && !b.Disabled
	})
	if _, ok := tt.AccessByRole(ui.RoleButton, locales.LibraryCancel()); ok {
		t.Error("cancel stays after the link ended")
	}
	if len(s.notes) != 0 || textHolds(tt, "context") {
		t.Errorf("a cancelled link tells %+v: %q", s.notes, tt.Texts())
	}
}
