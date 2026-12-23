package main

import (
	"cmp"
	"context"
	"errors"
	"runtime"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings("desktop", 10, (*shell).desktopSettings) }

// trayShown tells whether closing the window can hide it in a tray: the
// desktop shows tray icons (trayHostShown) and MixMusic added its icon,
// which a missing tray library prevents (#1291). trayOS is the system it
// is on. Tests set them.
var (
	trayHostShown = app.TrayHostPresent
	trayShown     = func(s *shell, changed func()) bool { return trayHostShown(changed) && s.svc.System.HasTray() }
	trayOS        = runtime.GOOS
)

// desktopRows are the rows of Settings › On the desktop that register
// from their features' files, below Discord's.
const desktopRows = "desktop › On the desktop"

func (s *shell) desktopSettings() {
	c := ui.Current()
	s.group(locales.DesktopSettingsGroup(), func() {
		toggle := func(key, title, description string, v *bool, words ...string) {
			s.row(title, description, func() {
				// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				if s.switchOf(v).Label(title).Changed() {
					s.save()
				}
			}, words...)
		}
		// The bus answers beside the frame, which it redraws once the
		// answer changes. Where nothing shows the tray icon, closing
		// quits and the row has nothing to switch (#1294, #1291).
		// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
		if trayShown(s, c.Services().Invalidate) {
			title, about := locales.DesktopSettingsTrayTitle(), locales.DesktopSettingsTrayAbout()
			if trayOS == "darwin" {
				// The icon is in the menu bar there, not a tray.
				title, about = locales.DesktopSettingsTrayMenuBarTitle(), locales.DesktopSettingsTrayMenuBarAbout()
			}
			toggle("tray", title, about, &s.set.CloseToTray, "minimize background tray menu bar")
		}
		// On macOS the media keys reach MixMusic through Now Playing,
		// switch or not.
		if app.MediaKeysAsShortcuts(runtime.GOOS) {
			toggle("media-keys", locales.DesktopSettingsMediaKeysTitle(), locales.DesktopSettingsMediaKeysAbout(), &s.set.MediaKeys)
		}
		s.mediaLyricsRows()
		toggle("notifications", locales.DesktopSettingsNotificationsTitle(), locales.DesktopSettingsNotificationsAbout(), &s.set.Notifications)
		// Of the shows followed, apart from what plays (#647).
		toggle("new-episodes", locales.DesktopSettingsNewEpisodesTitle(), locales.DesktopSettingsNewEpisodesAbout(), &s.set.NewEpisodeNotices,
			"podcasts shows notifications")
		toggle("title", locales.DesktopSettingsTitleTitle(), locales.DesktopSettingsTitleAbout(), &s.set.ShowInTitle)
		toggle("discord", locales.DesktopSettingsDiscordTitle(), discordAbout(s.svc.System.Info().Flatpak), &s.set.DiscordPresence)
		if s.set.DiscordPresence {
			s.discordAppRow()
		}
		s.settingsOf(desktopRows)
		s.row(locales.DesktopSettingsLogin(), "", func() {
			// The system says, beside the main thread.
			login := fetch(s, "openAtLogin", func(context.Context) (bool, error) { return s.svc.Preferences.OpenAtLogin(), nil })
			on := login.value
			// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.switchOf(&on).Label(locales.DesktopSettingsLogin()).Disabled(!login.done).Changed() {
				login.value = on
				go func() {
					err := s.svc.Preferences.SetOpenAtLogin(on)
					s.update(func() {
						if err != nil {
							s.notes = append(s.notes, wordsNotice(err))
						}
						s.forget("openAtLogin")
					})
				}()
			}
		}, "startup launch")
		s.row(locales.DesktopSettingsSettingsFile(), locales.DesktopSettingsSettingsFileAbout(), func() {
			s.button("settings-file-open", locales.DesktopSettingsOpen(), false).OnClick(func() {
				s.openSettingsFile()
			})
			s.button("settings-file-show", locales.DesktopSettingsShowInFolder(), false).OnClick(func() {
				s.showSettingsFile()
			})
		}, "settings.json json config")
		s.resetRow()
	})
	s.resetDialog()
}

// discordAppRow is the row of the Discord application's ID, which the
// status is shown as: in On the desktop, and in a phone's Discord group.
func (s *shell) discordAppRow() {
	about, placeholder := discordAppWords()
	describe := func() {
		inlineMessage(about(mark(0, locales.DesktopSettingsDiscordPortal())), func(text string) {
			s.linkOf(text, "https://discord.com/developers/applications")
		})
	}
	s.rowWith(locales.DesktopSettingsDiscordAppID(), describe, func() {
		in, _ := s.settingInput("discord-app", s.set.DiscordAppID, func(id string) {
			s.set.DiscordAppID = id
			s.save()
		})
		in.Placeholder(placeholder).Width(260).Label(locales.DesktopSettingsDiscordAppID())
	}, about(locales.DesktopSettingsDiscordPortal()))
}

// discordAppWords are what the row of the Discord application's ID says,
// with the link to Discord's portal, and its field while empty: in a copy
// built without MixMusic's own application, as Flathub's, Nix's and those
// built from the source, that Discord shows nothing until the user pastes
// the ID of theirs (#1151). A phone's status shows no application's name,
// always named as it is (app.PhoneStatusName).
func discordAppWords() (about func(link string) string, placeholder string) {
	switch {
	case settings.OwnDiscordApp() == "":
		return locales.DesktopSettingsDiscordAppIDNeeded, locales.DesktopSettingsDiscordPlaceholderNeeded()
	case onPhone:
		return locales.DesktopSettingsDiscordAppIDAboutDevice, locales.DesktopSettingsDiscordPlaceholder()
	}
	return locales.DesktopSettingsDiscordAppIDAbout, locales.DesktopSettingsDiscordPlaceholder()
}

// resetRow puts back the settings of a new install, once the user says so
// in resetDialog: in Settings › On the desktop, or in About on a phone,
// which has no such section.
func (s *shell) resetRow() {
	s.row(locales.DesktopSettingsReset(), locales.DesktopSettingsResetAbout(), func() {
		// TODO(mygo 1.0): this handler changes s.resetting, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.button("reset", locales.DesktopSettingsResetButton(), false).OnClick(func() {
			s.resetting = true
		})
	}, "defaults")
}

// resetDialog asks whether to reset the settings, and does.
func (s *shell) resetDialog() {
	if s.confirm("reset-settings", &s.resetting, locales.DesktopSettingsResetTitle(), locales.DesktopSettingsResetConfirm(), locales.DesktopSettingsResetButton()) {
		if _, err := s.svc.Preferences.Reset(); err != nil {
			s.notes = append(s.notes, noticeOf(err))
		}
	}
}

func init() { addSettings("shortcuts", 10, (*shell).shortcutSettings) }

// shortcutSettings list the commands and their keys, which the user
// records by pressing them: Escape cancels, Backspace removes the
// shortcut, and a command that had the keys gives them up.
func (s *shell) shortcutSettings() {
	c := ui.Current()
	k := &s.lk
	groups := []string{}
	byGroup := map[string][]command{}
	palette := locales.ShortcutsCommandPalette()
	for _, cmd := range s.commands() {
		if _, ok := byGroup[cmd.group]; !ok {
			groups = append(groups, cmd.group)
		}
		byGroup[cmd.group] = append(byGroup[cmd.group], cmd)
		if keys := shortcutLabel(s.shortcutOf(cmd)); cmd.id == "view.palette" && keys != "" {
			palette = locales.ShortcutsCommandPaletteKeys(keys)
		}
	}
	// The search of the settings shows the commands it finds without the
	// section's introduction.
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !s.find.on() {
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Row().Style(style.Gap(24), style.Align(style.Center)).Margin(0, 0, 32).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.ShortcutsHint(palette)).
				Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Grow(1), style.MinWidth(0), style.MaxWidth(640))
			if (len(s.set.Shortcuts) > 0 || len(s.set.GlobalShortcuts) > 0) && s.link("shortcuts-reset", locales.ShortcutsResetAll()) {
				s.set.Shortcuts, s.set.GlobalShortcuts, s.recording = nil, nil, ""
				s.save()
			}
		})
	}
	s.globalShortcutSettings()
	for _, g := range groups {
		s.group(g, func() {
			for _, cmd := range byGroup[g] {
				current := s.shortcutOf(cmd)
				recording := s.recording == cmd.id
				// The search finds a command by its keys too.
				var keys []string
				if s.find.sifting() {
					keys = []string{shortcutWords(current)}
				}
				s.row(cmd.title, "", func() {
					label, ink, action, edit := shortcutLabel(current), k.muted, locales.ShortcutsChange(), "change"
					switch {
					case recording:
						label, ink, action, edit = locales.ShortcutsRecording(), k.accent, locales.ShortcutsCancel(), "cancel"
					case label == "":
						label, action, edit = locales.ShortcutsNone(), locales.ShortcutsSet(), "set"
					}
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(label).Style(style.FontSize(k.smallSize()), style.TextColor(ink), style.MinWidth(120), style.TextAlign(style.End), style.AlignSelf(style.Center))
					b := s.button("shortcut-edit-"+cmd.id, action, false).Label(locales.ShortcutsEditLabel(edit, cmd.title))
					if recording {
						// The keys pressed name the shortcut rather than run
						// commands, until the button loses the focus.
						// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
						b.HandleInput(func(ev ui.InputEvent) bool { return s.recordKey(cmd, ev) })
						if !b.Focused() && s.recordingFocused {
							s.recording = ""
						}
						s.recordingFocused = b.Focused()
					}
					// TODO(mygo 1.0): this handler changes s.recording, s.recordingFocused, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					b.OnClick(func() {
						s.recording, s.recordingFocused = "", false
						if !recording {
							s.recording = cmd.id
							c.Announce(locales.ShortcutsAnnounce(cmd.title))
						}
					})
					// Reset puts the command's own keys back, which a command
					// the user gave them to gives up, as when they're recorded.
					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
					if _, custom := s.set.Shortcuts[cmd.id]; custom && !recording &&
						s.button("shortcut-reset-"+cmd.id, locales.ShortcutsReset(), false).Label(locales.ShortcutsResetLabel(cmd.title)).Clicked() {
						s.setShortcut(cmd, cmd.shortcut)
					}
				}, keys...)
			}
		})
	}
}

// recordKey takes a key pressed as the user records cmd's shortcut; Tab
// goes on, as the focus leaves.
func (s *shell) recordKey(cmd command, ev ui.InputEvent) bool {
	if ev.Kind != ui.InputKeyDown || ev.Key == ui.KeyTab {
		return false
	}
	switch {
	case ev.Repeat:
	case ev.Key == ui.KeyEscape:
		s.recording = ""
	case ev.Key == ui.KeyBackspace || ev.Key == ui.KeyDelete:
		s.setShortcut(cmd, "")
	default:
		// A modifier alone waits for its key.
		if keys := shortcutName(ev.Mods, ev.Key); keys != "" {
			s.setShortcut(cmd, keys)
		}
	}
	return true
}

// setShortcut gives a command the keys of a shortcut, "" for none; a
// command that had them gives them up.
func (s *shell) setShortcut(cmd command, keys string) {
	s.recording = ""
	if s.set.Shortcuts == nil {
		s.set.Shortcuts = map[string]string{}
	}
	if keys != "" {
		s.giveUpGlobal(cmd.id, keys)
		for _, other := range s.commands() {
			if other.id != cmd.id && sameShortcut(s.shortcutOf(other), keys) {
				s.set.Shortcuts[other.id] = ""
				s.notes = append(s.notes, notice(locales.ShortcutsDisplaced(other.title)))
			}
		}
	}
	if sameShortcut(keys, cmd.shortcut) {
		delete(s.set.Shortcuts, cmd.id)
	} else {
		s.set.Shortcuts[cmd.id] = keys
	}
	s.save()
}

func init() { addSettings("about", 20, (*shell).updateSettings) }

// updateSettings check for new versions, and install them without asking.
func (s *shell) updateSettings() {
	u := s.svc.System.Updates()
	if noReleases(u.Kind) {
		return
	}
	s.group(locales.UpdatesGroup(), func() {
		asks := newVersionDoes(u)
		last := ""
		if t, err := time.Parse(time.RFC3339, u.LastCheck); err == nil {
			last = locales.UpdatesLastChecked(t.Local())
		}
		checks, downloads := u.AutomaticChecks, u.AutomaticChecks && u.AutomaticDownloads
		set := func(checks, downloads bool) {
			if _, err := s.svc.System.SetUpdates(checks, downloads); err != nil {
				s.notes = append(s.notes, noticeOf(err))
			}
		}
		s.row(locales.UpdatesCheckTitle(), locales.UpdatesCheckAbout(asks, last), func() {
			// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.switchOf(&checks).Label(locales.UpdatesCheckTitle()).Changed() {
				set(checks, u.AutomaticDownloads)
			}
		})
		if u.Enabled {
			s.row(locales.UpdatesInstallTitle(), locales.UpdatesInstallAbout(), func() {
				// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				if s.switchOf(&downloads).Label(locales.UpdatesInstallTitle()).Changed() {
					set(u.AutomaticChecks || downloads, downloads)
				}
			})
		}
	})
}

// noReleases tells whether a copy of kind looks for no new version: a
// development build, and an iPhone's or an iPad's, which their users
// build from the source (#906).
func noReleases(kind string) bool { return kind == "development" || kind == "ios" }

// newVersionDoes tells, after the row of the checks, what a new version
// found does in a copy of u's: Flathub's comes through the software
// center.
func newVersionDoes(u app.UpdateStatus) string {
	switch {
	case u.Enabled && !u.AutomaticDownloads:
		return locales.UpdatesAsks()
	case u.Kind == "flathub":
		return locales.UpdatesFlathub()
	case u.Kind == "nix" || u.Kind == "pacman":
		// Their updates come with the system's, not as a download.
		return ""
	case !u.Enabled:
		return locales.UpdatesOffers()
	}
	return ""
}

// buildName tells how a copy of kind was installed, as UpdateStatus.Kind
// says; ok is false for a kind it doesn't know.
func buildName(kind string) (name string, ok bool) {
	switch kind {
	case "installer":
		return locales.UpdatesBuildInstaller(), true
	case "portable":
		return locales.UpdatesBuildPortable(), true
	case "app":
		return locales.UpdatesBuildApp(), true
	case "archive":
		return locales.UpdatesBuildArchive(), true
	case "deb":
		return locales.UpdatesBuildDeb(), true
	case "rpm":
		return locales.UpdatesBuildRpm(), true
	case "pacman":
		return locales.UpdatesBuildPacman(), true
	case "appimage":
		return locales.UpdatesBuildAppImage(), true
	case "flatpak":
		return locales.UpdatesBuildFlatpak(), true
	case "nix":
		// A name of its own, as Flatpak's and Flathub's are.
		return "Nix", true
	case "flathub":
		return locales.UpdatesBuildFlathub(), true
	case "android":
		return locales.UpdatesBuildApk(), true
	case "development":
		return locales.UpdatesBuildDevelopment(), true
	}
	return "", false
}

// releaseRow tells whether a newer version is out, and installs it, or
// offers its download where this copy can't replace itself; once one is
// installed, it restarts MixMusic.
func (s *shell) releaseRow(u app.UpdateStatus) {
	// An iPhone's copy, built from the source, has no release (#906).
	if u.Kind == "ios" {
		return
	}
	if installed := cmp.Or(s.updated, u.Installed); installed != "" {
		s.row(locales.UpdatesInstalledTitle(installed), locales.UpdatesRestartHint(), func() {
			s.button("restart", locales.UpdatesRestartNow(), true).OnClick(func() {
				go s.svc.System.Restart()
			})
		})
		return
	}
	// The search of the settings finds the newest version by these words,
	// without asking GitHub for it.
	const words = "newest newer version update release"
	if _, asked := s.loads["release"]; !asked && !s.findable("", words) {
		return
	}
	r := fetch(s, "release", s.svc.System.LatestRelease)
	again := func() {
		if !s.updating && s.link("release-again", locales.UpdatesCheckAgain()) {
			s.forget("release")
		}
	}
	switch rel := r.value; {
	case !r.done:
		s.row(locales.UpdatesLooking(), "", func() {}, words)
	case r.err != nil:
		s.row(locales.UpdatesCouldntLook(), errorText(r.err), again, words)
	case rel.Newer:
		date, err := time.Parse(time.RFC3339, rel.Date)
		dated := err == nil
		var describe string
		switch {
		case dated && !u.Enabled:
			describe = locales.UpdatesOutSinceHow(date.Local(), replacing(u.Kind, rel.File))
		case dated:
			describe = locales.UpdatesOutSince(date.Local())
		case !u.Enabled:
			describe = replacing(u.Kind, rel.File)
		}
		// A TV's row is found by the address's words too, as the address is.
		rowWords := words
		if rel.Download != "" && onTVBuild() {
			rowWords += sideloadWords
		}
		s.row(locales.UpdatesOut(rel.Version), describe, func() {
			again()
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if rel.Page != "" && s.button("release-notes", locales.UpdatesWhatsNew(), false).Clicked() {
				s.openExternal(rel.Page)
			}
			switch {
			case u.Enabled:
				label := locales.UpdatesInstallVersion(rel.Version)
				switch {
				case s.updating && s.updateTotal > 0:
					label = locales.UpdatesDownloadingPercent(int(100 * s.updateDone / s.updateTotal))
				case s.updating:
					label = locales.UpdatesDownloading()
				}
				s.button("release-install", label, true).Disabled(s.updating).OnClick(func() {
					s.installUpdate()
				})
			case rel.Download != "" && !onTVBuild():
				s.button("release-download", downloadLabel(u.Kind), true).OnClick(func() {
					s.openExternal(rel.Download)
				})
			}
		}, rowWords)
		// A TV has no browser to open the download: the address and its
		// code are for another device (#1291).
		if rel.Download != "" && onTVBuild() {
			// Found as the row is, or it shows in every search.
			s.found(locales.UpdatesOut(rel.Version), describe+" "+rowWords, func() { s.sideloadAddress(rel.Download) })
		}
	default:
		s.row(locales.UpdatesNewest(), "", again, words)
	}
}

// sideloadWords find the TV build's row of a new version and its address.
const sideloadWords = " address qr code sideload"

// onTVBuild tells whether this is the TV build (#1013), which shows the
// download's address in place of opening it. Tests set it.
var onTVBuild = func() bool { return tvBuild }

// openExternal opens address in the system's way, beside the frame, and
// tells where that fails: a TV mostly has no browser, and a computer may
// have no default one (#1291).
func (s *shell) openExternal(address string) {
	go func() { s.opened(s.svc.System.OpenExternal(address)) }()
}

// opened tells the user where opening an address failed, from any
// goroutine.
func (s *shell) opened(err error) {
	if err == nil {
		return
	}
	n := noticeOf(err)
	// In the interface's language, without the system's own words, which
	// name the address (#1291).
	switch {
	case errors.Is(err, app.ErrNotWebPage):
		n.Message = locales.ShellOpenNotWebPage()
	case errors.Is(err, app.ErrNoWebApp):
		// A TV or a phone has no app for it; a computer has many reasons,
		// which the log keeps.
		n.Message = deviceWords(locales.ShellOpenFailedComputer, locales.ShellOpenNoAppDevice)
	}
	s.update(func() { s.notes = append(s.notes, n) })
}

// sideloadAddress shows the address of a release's file and its QR code,
// which a phone's or a computer's camera and browser take to the TV.
func (s *shell) sideloadAddress(address string) {
	k := &s.lk
	// One code per address, as About and the offer's dialog show it.
	qr, ok := s.tvQR[address]
	if !ok {
		if s.tvQR == nil {
			s.tvQR = map[string]*ui.SVG{}
		}
		qr = qrSVG(address)
		s.tvQR[address] = qr
	}
	ui.Row().Key("sideload").Style(style.Gap(18), style.Align(style.Center), style.Padding(8, 0)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if qr != nil {
			// The code stays dark on light, as cameras read it, in any theme.
			// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(184), style.Height(184), style.Padding(8), style.Radius(k.radiusSm), style.Background(style.RGBA(255, 255, 255, 1)), style.NoShrink(true)).Children(func() {
				ui.Image(qr).Style(style.Width(168), style.Height(168)).Label(address)
			})
		}
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(address).Style(style.FontSize(k.smallSize()), style.Grow(1), style.MinWidth(0)).Selectable()
	})
}

// downloadLabel names the download that replaces a copy of kind, as
// UpdateStatus.Kind says.
func downloadLabel(kind string) string {
	switch kind {
	case "installer":
		return locales.UpdatesDownloadInstaller()
	case "portable":
		return locales.UpdatesDownloadPortable()
	case "app":
		return locales.UpdatesDownloadApp()
	case "archive":
		return locales.UpdatesDownloadArchive()
	case "deb":
		return locales.UpdatesDownloadDeb()
	case "rpm":
		return locales.UpdatesDownloadRpm()
	case "appimage":
		return locales.UpdatesDownloadAppImage()
	case "flatpak":
		return locales.UpdatesDownloadFlatpak()
	case "android":
		return locales.UpdatesDownloadApk()
	}
	return locales.UpdatesDownloadAny()
}

// replacing tells how file, a release's download, takes the place of a
// copy of kind, which can't replace itself.
func replacing(kind, file string) string {
	switch kind {
	case "deb":
		return locales.UpdatesReplaceDeb(file)
	case "rpm":
		return locales.UpdatesReplaceRpm(file)
	case "pacman":
		// The AUR's mixmusic-bin updates with the system, as pacman's
		// packages do: no download of the release replaces it.
		return locales.UpdatesReplacePacman()
	case "appimage":
		return locales.UpdatesReplaceAppImage(file)
	case "flatpak":
		// A bundle's copy updates only from the next bundle: flatpak
		// update doesn't know where it came from.
		if file == "" {
			return ""
		}
		return locales.UpdatesReplaceFlatpak(file)
	case "flathub":
		// Flathub builds each release, and the software center installs
		// it with the updates of the other apps: no download replaces it.
		return locales.UpdatesReplaceFlathub()
	case "development":
		return locales.UpdatesReplaceDevelopment()
	case "android":
		// The browser downloads the APK, and Android installs it over
		// this copy, which the same key signs (#894, #906). A TV has no
		// browser to do it: the file comes by another device (#1291).
		if file == "" {
			return ""
		}
		if onTVBuild() {
			return locales.UpdatesReplaceTv(file)
		}
		return locales.UpdatesReplaceApk(file)
	case "archive":
		// The tarball and install.sh side by side, as the release's notes
		// have it, not the tarball run (#1291).
		if file == "" {
			return ""
		}
		return locales.UpdatesReplaceArchive(file)
	case "nix":
		// The store is read-only: the configuration the build came from
		// updates it (#1291).
		return locales.UpdatesReplaceNix()
	}
	if file == "" {
		return ""
	}
	return locales.UpdatesReplaceOther(file)
}

// updateOffer offers a new version: to install it, where this copy
// replaces itself, or else to download the file that replaces it.
func (s *shell) updateOffer() {
	k := &s.lk
	offer := s.offer
	if offer == nil {
		return
	}
	u := s.svc.System.Updates()
	open := true
	body := func() {
		if s.updated != "" {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.UpdateOfferInstalled(s.updated)).Style(style.FontSize(k.bodySize()))
		} else {
			if offer.Notes != "" {
				// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(offer.Notes).Style(style.FontSize(k.bodySize()), style.MaxLines(8), style.MaxWidth(520))
			}
			var hint string
			if u.Enabled {
				hint = locales.UpdateOfferHaveAuto(s.svc.System.Info().Version)
			} else {
				hint = locales.UpdateOfferHave(s.svc.System.Info().Version, replacing(u.Kind, offer.File))
			}
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(hint).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(520))
			if offer.Download != "" && onTVBuild() {
				s.sideloadAddress(offer.Download)
			}
		}
		if s.updating {
			v := -1.0
			if s.updateTotal > 0 {
				v = float64(s.updateDone) / float64(s.updateTotal)
			}
			ui.ProgressBar(v).Style(style.Width(320))
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.UpdateOfferDownloading()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		}
	}
	// The offer comes unasked, and takes the focus from where it was:
	// later has it, which only puts the offer off, so that a Space
	// pressed for the music or typed in a search skips nothing.
	actions := func() {
		if s.updated != "" {
			// TODO(mygo 1.0): this handler changes s.offer, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			s.dialogButton("offer-later", locales.UpdateOfferLater(), false).AutoFocus().OnClick(func() {
				s.offer = nil
			})
			s.dialogButton("offer-restart", locales.UpdatesRestartNow(), true).OnClick(func() {
				go s.svc.System.Restart()
			})
			return
		}
		s.dialogButton("offer-skip", locales.UpdateOfferSkip(), false).OnClick(func() {
			s.dismissOffer(true)
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if offer.Page != "" && s.dialogButton("offer-notes", locales.UpdatesWhatsNew(), false).Clicked() {
			s.openExternal(offer.Page)
		}
		s.dialogButton("offer-later", locales.UpdateOfferLater(), false).AutoFocus().OnClick(func() {
			s.dismissOffer(false)
		})
		switch {
		case u.Enabled:
			s.dialogButton("offer-install", locales.UpdateOfferInstall(offer.Version), true).OnClick(func() {
				s.installUpdate()
			})
		case offer.Download != "" && !onTVBuild():
			s.dialogButton("offer-download", downloadLabel(u.Kind), true).OnClick(func() {
				s.openExternal(offer.Download)
			})
		}
	}
	if s.updating {
		actions = nil
	}
	s.dialog(&open, dialogOptions{key: "offer", title: locales.UpdateOfferTitle(offer.Version), width: 560}, body, actions)
	if !open && !s.updating {
		s.dismissOffer(false)
	}
}

func (s *shell) dismissOffer(skip bool) {
	s.offer = nil
	if err := s.svc.System.DismissUpdate(skip); err != nil {
		s.notes = append(s.notes, noticeOf(err))
	}
}

func (s *shell) installUpdate() {
	s.updating, s.updateDone, s.updateTotal = true, 0, 0
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		version, err := s.a.InstallUpdate(ctx, func(done, total int64) {
			s.update(func() { s.updateDone, s.updateTotal = done, total })
		})
		s.update(func() {
			s.updating = false
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
				return
			}
			s.updated = version
		})
	}()
}
