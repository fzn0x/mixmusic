package main

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/cast"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestPhoneSettingsTabs shows no On the desktop section on a phone (#893):
// its tab is gone, and a link to it shows the first section. A computer
// shows it.
func TestPhoneSettingsTabs(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{false, true} {
		onPhone = phone
		s := newTestShell(t)
		tt := tester(t, s)
		show(s, tt, "/settings")
		if got := slices.Contains(tt.Texts(), settingsTabName("desktop")); got == phone {
			t.Errorf("on a phone %v, the settings show On the desktop's tab %v", phone, got)
		}
		show(s, tt, "/settings/desktop")
		if got := tt.HasText(locales.DesktopSettingsTrayTitle()); got == phone {
			t.Errorf("on a phone %v, a link to On the desktop shows the tray %v", phone, got)
		}
	}
}

// TestPhoneSettingsFind finds none of On the desktop's rows, nor the global
// shortcuts, in a phone's search of the settings: what nothing holds there.
// A computer finds each. Discord's row is found by its title: the private
// session, in Settings › Accounts, names Discord too (#662).
func TestPhoneSettingsFind(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, q := range []string{"tray", "show what plays on discord", "assistants", "listen with friends", "from any app", "settings.json"} {
		for _, phone := range []bool{false, true} {
			onPhone = phone
			s := newTestShell(t)
			none := slices.Contains(paneTexts(t, s, settingsPath("", q)), locales.SettingsNoMatch(q))
			if none != phone {
				t.Errorf("on a phone %v, a search of the settings for %q finds nothing %v", phone, q, none)
			}
		}
	}
}

// TestPhoneSettingsReset resets the settings from About on a phone, which
// has no On the desktop section, where a computer resets them.
func TestPhoneSettingsReset(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{false, true} {
		onPhone = phone
		s := newTestShell(t)
		tt := tester(t, s)
		show(s, tt, "/settings/about")
		if got := tt.HasText(locales.DesktopSettingsReset()); got != phone {
			t.Errorf("on a phone %v, About resets the settings %v", phone, got)
		}
		if !phone {
			continue
		}
		s.setPref(func(st *settings.Settings) { st.Theme = "daylight" })
		s.save()
		click(t, s, tt, locales.DesktopSettingsResetButton())
		click(t, s, tt, locales.DesktopSettingsResetButton())
		s.drain()
		if got := s.svc.Preferences.Get().Theme; got == "daylight" {
			t.Errorf("About's reset left the theme %q", got)
		}
	}
}

// TestPhoneCommands leaves out of a phone's command palette, and of its
// shortcuts, what belongs to computers: the mini player, keeping the
// window on top, settings.json and the backups. A computer has them.
func TestPhoneCommands(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{false, true} {
		onPhone = phone
		s := newTestShell(t)
		for _, cmd := range s.commands() {
			if computerCommands[cmd.id] && phone {
				t.Errorf("a phone's palette has %s", cmd.id)
			}
		}
		ids := map[string]bool{}
		for _, cmd := range s.commands() {
			ids[cmd.id] = true
		}
		if !phone && (!ids["view.mini"] || !ids["view.keepOnTop"] || !ids["settings.openFile"] || !ids["backup.now"]) {
			t.Errorf("a computer's palette lacks what phones leave out: %v", ids)
		}
		tt := tester(t, s)
		show(s, tt, "/settings/shortcuts")
		if got := tt.HasText(s.lk.words(locales.GlobalKeysGroup())); got == phone {
			t.Errorf("on a phone %v, Shortcuts lists the global ones %v", phone, got)
		}
		if got := tt.HasText(locales.CmdViewMini()); got == phone {
			t.Errorf("on a phone %v, Shortcuts lists the mini player %v", phone, got)
		}
	}
}

// TestPhoneOpensNoFolders offers on a phone, which shows no app's folders,
// none of MixMusic's: the downloads', the offline cache's, the themes',
// the plugins' and the logs'. A computer offers each.
func TestPhoneOpensNoFolders(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{false, true} {
		onPhone = phone
		s := newTestShell(t)
		tt := testerOf(t, s, 1280, 9000)
		for path, labels := range map[string][]string{
			"/settings/playback":   {locales.DownloadSettingsOpenLabel(), locales.CacheSettingsOpenLabel()},
			"/settings/appearance": {locales.AppearanceOpenThemesFolder()},
			"/settings/plugins":    {locales.PluginSettingsOpenFolder()},
			"/settings/about":      {locales.AboutOpenLogs()},
		} {
			show(s, tt, path)
			for _, label := range labels {
				if _, got := tt.Find(label); got == phone {
					t.Errorf("on a phone %v, %s shows %q %v", phone, path, label, got)
				}
			}
		}
	}
}

// TestPhoneSharesFiles names Share what shows a file on a computer: a
// phone's system shares it, having no file manager.
func TestPhoneSharesFiles(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{false, true} {
		onPhone = phone
		if got := showInFolderLabel() == locales.ShareMenu(); got != phone {
			t.Errorf("on a phone %v, showing a file is Share %v", phone, got)
		}
	}
}

// TestPhoneNoRooms tells on the rooms' page, which a link to a room opens,
// that they aren't on phones yet, and has a phone's cast menu hold no
// rooms of Listen with friends.
func TestPhoneNoRooms(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{false, true} {
		onPhone = phone
		s := newTestShell(t)
		tt := tester(t, s)
		for _, path := range []string{roomsPath, roomPath("someone")} {
			show(s, tt, path)
			if got := tt.HasText(locales.RoomPageNotOnPhones()); got != phone {
				t.Errorf("on a phone %v, %s says rooms aren't on phones %v", phone, path, got)
			}
		}
	}
	// With a cast device on the network, which both cast to (#1303).
	for _, phone := range []bool{false, true} {
		onPhone = phone
		// A track to open the now playing sheet on.
		s := newTestShellWith(t, func(o *app.Options) {
			o.CastBrowse = func(context.Context) ([]cast.Device, error) {
				return []cast.Device{{ID: "tv", Name: "Living Room TV", Model: "Chromecast", Host: "192.0.2.1", Port: 8009}}, nil
			}
		}, func(a *app.App) player.Services { return testPlayer{a: a} }, player.Saved{Tracks: []media.Track{testTracks[0]}})
		s.svc.Player.FindCastDevices()
		for deadline := time.Now().Add(5 * time.Second); len(s.svc.Player.CastDevices()) == 0; time.Sleep(time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatal("the device wasn't found")
			}
		}
		tt := tester(t, s)
		if phone {
			// A phone's cast button is in the now playing sheet.
			tt = testerOf(t, s, 390, 844)
			show(s, tt, "/")
			tapOn(t, s, tt, locales.PlayerOpenNowPlaying())
			settle(tt)
		}
		if err := tt.Click("Cast to a device"); err != nil {
			t.Fatalf("on a phone %v, no cast button: %v", phone, err)
		}
		join := slices.Contains(tt.Menu(), "Join a room…")
		if join == phone {
			t.Errorf("on a phone %v, the menu offers to join a room %v", phone, join)
		}
	}
}

// TestPhoneNoColourFile shows a phone no Colours from a file, nor its
// Colour file, though its settings name pywal, as a phone's could before
// (#1105): pywal and matugen run on computers, and a phone's MixMusic reads
// none of their files, nor another of the user's. Nor does a search of the
// settings find them, and the accent's rows don't speak of a file's
// colours. A computer shows and finds them.
func TestPhoneNoColourFile(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{false, true} {
		onPhone = phone
		s := newTestShell(t)
		st := s.svc.Preferences.Get()
		st.ColorSource = settings.ColorsPywal
		if _, err := s.svc.Preferences.Set(st); err != nil {
			t.Fatal(err)
		}
		s.refresh()
		tt := testerOf(t, s, 392, 9000)
		show(s, tt, settingsPath("appearance", ""))
		for _, text := range []string{locales.ColorFileSourceTitle(), locales.ColorFileTitle(), locales.AppearanceArtworkAccentOverFile()} {
			if _, got := tt.Find(text); got == phone {
				t.Errorf("on a phone %v, Appearance shows %q %v", phone, text, got)
			}
		}
		if _, got := tt.Find(locales.AppearanceArtworkAccent()); got != phone {
			t.Errorf("on a phone %v, Follow the artwork speaks of the theme's accent %v", phone, got)
		}
		for _, q := range []string{"pywal", "matugen"} {
			none := slices.Contains(paneTexts(t, s, settingsPath("", q)), locales.SettingsNoMatch(q))
			if none != phone {
				t.Errorf("on a phone %v, a search of the settings for %q finds nothing %v", phone, q, none)
			}
		}
	}
}
