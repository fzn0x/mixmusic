package main

// Back up and restore (#592): the Backups group of Settings › Desktop
// backs MixMusic up by hand, restores a backup, undoes the last restore,
// and backs up automatically, to a folder, as often as it says; the
// command palette backs up and restores too. internal/app's backup.go and
// the backup package do the work; a restore stages its files, and
// MixMusic restarts to swap them in.

import (
	"cmp"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/backup"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// backupView is what the backups keep: their dialogs, whose signals are
// made as they are first asked for (bk), and how many failures of the
// automatic backups the window told.
type backupView struct {
	// backingUp is the dialog of a backup by hand, and restore that of a
	// restore, nil for none; undoing is whether the question of an undo
	// shows.
	backingUp *ui.Signal[*backupChoice]
	restore   *ui.Signal[*restoreView]
	undoing   *ui.Signal[bool]
	// opening is set while a backup chosen opens, and staging while a
	// restore is staged.
	opening, staging bool
	toldFails        int
	// shown is what the backups were as the window last looked, nil before.
	shown *app.BackupStatus
}

// partTicks are the parts a dialog ticks.
type partTicks map[backup.Part]*ui.Signal[bool]

// on are the parts ticked, in the order of backup.Parts. Read in a
// binding, it follows them.
func (ticks partTicks) on() []backup.Part {
	var on []backup.Part
	for _, p := range backup.Parts {
		if t := ticks[p]; t != nil && t.Get() {
			on = append(on, p)
		}
	}
	return on
}

// backupChoice is the dialog of a backup by hand: the parts it ticks.
type backupChoice struct{ parts partTicks }

// restoreView is the dialog of the restore of r: what it ticks and
// chooses, and what adding its library would add, as counted for the
// folders of the key addedFor.
type restoreView struct {
	r        *app.Restore
	parts    partTicks
	merge    *ui.Signal[int]
	folders  *ui.Signal[map[string]string]
	download *ui.Signal[bool]
	staging  *ui.Signal[bool]
	counting *ui.Signal[bool]
	added    *ui.Signal[*backup.Counts]
	addedFor string
}

// bk is what the backups keep, its signals made the first time.
func (s *shell) bk() *backupView {
	b := &s.backups
	if b.backingUp == nil {
		b.backingUp, b.restore, b.undoing = ui.NewSignal[*backupChoice](nil), ui.NewSignal[*restoreView](nil), ui.NewSignal(false)
	}
	return b
}

// restartApp restarts MixMusic, for the restore staged to swap in; tests
// replace it.
var restartApp = func(s *shell) { go s.svc.System.Restart() }

// swapIn has the staged restore swapped in: computers restart MixMusic to
// do it. A phone's app never quits itself, so it asks the user to close
// MixMusic and open it again, which swaps it in at the start (#1229).
func (s *shell) swapIn() {
	if onPhone {
		s.tell(notice(locales.BackupPhoneRestart()))
		return
	}
	restartApp(s)
}

func init() {
	addSettings("desktop", 12, (*shell).backupSettings)
	addSettings("about", 17, (*shell).phoneBackupSettings)
}

// backupEvery are the choices of Back up automatically, in their order.
var backupEvery = []string{settings.BackupOff, settings.BackupDaily, settings.BackupWeekly, settings.BackupMonthly, settings.BackupAtQuit}

// backupEveryName names a choice of Back up automatically.
func backupEveryName(every string) string {
	switch every {
	case settings.BackupDaily:
		return locales.BackupAutoDaily()
	case settings.BackupWeekly:
		return locales.BackupAutoWeekly()
	case settings.BackupMonthly:
		return locales.BackupAutoMonthly()
	case settings.BackupAtQuit:
		return locales.BackupAutoQuit()
	}
	return locales.BackupAutoOff()
}

// backupKeepName names a choice of Keep, of settings.BackupKeeps.
func backupKeepName(keep int) string {
	switch keep {
	case 0:
		return locales.BackupKeepAll()
	case 1:
		return locales.BackupKeepOne()
	}
	return locales.BackupKeepLast(keep)
}

// backupSettings are the Backups group of Settings › Desktop.
func (s *shell) backupSettings() {
	st := s.a.Backups().Status()
	k := &s.lk
	s.group(locales.BackupGroup(), func() {
		s.backupRows(st)
		names := make([]string, len(backupEvery))
		for i, e := range backupEvery {
			names[i] = backupEveryName(e)
		}
		describe := func() {
			switch {
			case st.Failed != nil:
				ui.Text(locales.BackupAutoFailed(errorText(st.Failed))).Style(style.TextColor(k.danger))
			case s.set.BackupEvery == settings.BackupOff:
			case st.Last.IsZero():
				ui.Text(locales.BackupAutoNone())
			default:
				ui.Text(locales.BackupAutoLast(st.Last.Local()))
			}
		}
		s.rowWith(locales.BackupAutoTitle(), describe, func() {
			every := ui.NewSignal(backupEveryName(s.set.BackupEvery))
			s.selectOf(every, names).Key("backup-every").Style(style.Width(240)).Label(locales.BackupAutoTitle()).OnChange(func() {
				if i := slices.Index(names, every.Peek()); i >= 0 {
					s.setBackupEvery(backupEvery[i], st.Folder)
				}
			})
		}, "automatic backup schedule daily weekly monthly quit "+strings.Join(names, " "))
		if s.set.BackupEvery == settings.BackupOff {
			return
		}
		folder := st.Folder
		if folder == "" {
			folder = locales.BackupFolderNone()
		}
		s.row(locales.BackupFolderTitle(), folder, func() {
			s.button("backup-folder", locales.BackupFolderChange(), false).OnClick(func() {
				s.chooseBackupFolder(st.Folder, nil)
			})
		}, "backup folder onedrive icloud dropbox nextcloud sync")
		var keeps []string
		for _, n := range settings.BackupKeeps {
			keeps = append(keeps, backupKeepName(n))
		}
		s.row(locales.BackupKeepTitle(), locales.BackupKeepAbout(), func() {
			keep := ui.NewSignal(backupKeepName(s.set.BackupKeep))
			s.selectOf(keep, keeps).Key("backup-keep").Style(style.Width(240)).Label(locales.BackupKeepTitle()).OnChange(func() {
				if i := slices.Index(keeps, keep.Peek()); i >= 0 {
					s.set.BackupKeep = settings.BackupKeeps[i]
					s.save()
				}
			})
		}, "backup keep last delete old")
	})
}

// phoneBackupSettings are the Backups group of a phone's Settings › About:
// back up, restore and undo the last restore, by the system's pickers of
// files, which reach the cloud drive the phone has, with no sign-in of
// MixMusic's own (#1229). The folder of automatic backups is a
// computer's: a phone's apps have no paths of other apps' folders.
func (s *shell) phoneBackupSettings() {
	if !onPhone {
		return
	}
	st := s.a.Backups().Status()
	s.group(locales.BackupGroup(), func() { s.backupRows(st) })
}

// backupRows are the rows of the Backups group that every system shows:
// back up, restore, and undo the last restore while it can be.
func (s *shell) backupRows(st app.BackupStatus) {
	b := s.bk()
	about, restoreAbout := locales.BackupAbout(), locales.BackupRestoreAbout()
	if onPhone {
		about, restoreAbout = locales.BackupAboutPhone(), locales.BackupRestoreAboutPhone()
		if st.Staged {
			restoreAbout = locales.BackupPhoneRestart()
		}
	}
	s.row(locales.BackupTitle(), about, func() {
		s.button("backup-now", locales.BackupButton(), false).Disabled(st.Running).OnClick(func() {
			s.openBackupDialog()
		})
	}, "backup export save copy file zip another computer move google drive icloud")
	s.row(locales.BackupRestoreTitle(), restoreAbout, func() {
		label := locales.BackupRestoreButton()
		if st.Staged && !onPhone {
			label = locales.BackupRestarting()
		}
		s.button("backup-restore", label, false).Disabled(b.opening || st.Staged).OnClick(func() {
			s.chooseRestore()
		})
	}, "restore import load backup zip another computer move google drive icloud")
	if st.Undo != nil {
		s.row(locales.BackupUndoTitle(), locales.BackupUndoAbout(st.Undo.Restored), func() {
			s.button("backup-undo", locales.BackupUndoButton(), false).OnClick(func() { b.undoing.Set(true) })
		}, "undo restore backup")
	}
}

// setBackupEvery backs up automatically as every tells: in the Flatpak,
// which has no folder at first, once the user chose one.
func (s *shell) setBackupEvery(every, folder string) {
	if every != settings.BackupOff && folder == "" {
		s.chooseBackupFolder("", func() { s.setBackupEvery(every, s.set.BackupFolder) })
		// Until they do, the choice shows as it was.
		s.touch()
		return
	}
	s.set.BackupEvery = every
	s.save()
	s.a.Backups().BackUpNow()
	s.touch()
}

// chooseBackupFolder asks for the folder of the automatic backups, from
// start, beside the main thread, and keeps the one chosen, then runs then.
func (s *shell) chooseBackupFolder(start string, then func()) {
	win := s.win
	go func() {
		paths, err := openFileDialog(mygo.OpenDialogOptions{Parent: win, Title: locales.BackupFolderDialog(),
			Directory: true, CreateDirectories: true, DefaultPath: start})
		s.update(func() {
			switch {
			case err != nil:
				s.tell(noticeOf(err))
			case len(paths) > 0:
				s.set.BackupFolder = paths[0]
				s.save()
				s.a.Backups().BackUpNow()
				if then != nil {
					then()
				}
				s.touch()
			}
		})
	}()
}

// backupCommands are the commands of the backups, for the command
// palette: back up, restore, and undo the last restore while it can be.
func (s *shell) backupCommands() []command {
	group := locales.CmdGroupSettings()
	cmds := []command{
		{"backup.now", locales.CmdBackupNow(), "", group, s.openBackupDialog},
		{"backup.restore", locales.CmdBackupRestore(), "", group, s.chooseRestore},
	}
	if s.a.Backups().CanUndo() {
		cmds = append(cmds, command{"backup.undo", locales.BackupUndoTitle(), "", group, func() { s.bk().undoing.Set(true) }})
	}
	return cmds
}

// openBackupDialog opens the dialog of a backup by hand, every part
// ticked.
func (s *shell) openBackupDialog() {
	parts := partTicks{}
	for _, p := range backup.Parts {
		parts[p] = ui.NewSignal(true)
	}
	s.bk().backingUp.Set(&backupChoice{parts})
}

// partName names a part of a backup.
func partName(p backup.Part) string {
	switch p {
	case backup.Library:
		return locales.BackupPartLibrary()
	case backup.Settings:
		return locales.BackupPartSettings()
	case backup.Addons:
		return locales.BackupPartAddons()
	case backup.Queue:
		return locales.BackupPartQueue()
	}
	return locales.BackupPartDownloads()
}

// partAbout tells what a part of a backup holds, as the dialog of a
// backup by hand says it.
func partAbout(p backup.Part) string {
	switch p {
	case backup.Library:
		return locales.BackupPartLibraryAbout()
	case backup.Settings:
		return deviceWords(locales.BackupPartSettingsAbout, locales.BackupPartSettingsAboutDevice)
	case backup.Addons:
		return locales.BackupPartAddonsAbout()
	case backup.Queue:
		return locales.BackupPartQueueAbout()
	}
	return locales.BackupPartDownloadsAbout()
}

// partBox is a box that ticks a part, of key, titled title, with about
// under it, and what more adds below.
func (s *shell) partBox(key, title, about string, on *ui.Signal[bool], more func()) {
	k := &s.lk
	ui.Column().Style(style.Gap(4)).Children(func() {
		s.pointerKeys(ui.Checkbox(on, title).Key(key))
		ui.Column().Style(style.Margin(0, 0, 0, 28), style.Gap(8), style.MaxWidth(500)).Children(func() {
			if about != "" {
				ui.Text(about).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			}
			if more != nil {
				more()
			}
		})
	})
}

// backupDialogs are the dialogs of the backups, and what the window tells
// of them: what the start swapped in, and each automatic backup that
// failed, as the shell refreshes.
func (s *shell) backupDialogs() {
	s.keepUp(s.tellBackups)
	s.backupDialog()
	s.restoreDialog()
	s.confirm("backup-undo", s.bk().undoing, locales.BackupUndoConfirmTitle(),
		deviceWords(locales.BackupUndoConfirm, locales.BackupUndoConfirmDevice),
		deviceWords(locales.BackupUndoGo, locales.BackupUndoGoDevice), func() {
			go func() {
				err := s.a.Backups().StageUndo()
				s.update(func() {
					if err != nil {
						s.tell(player.Notice{Message: locales.BackupUndoFailed(errorText(err)), Error: true})
						return
					}
					s.swapIn()
					s.touch()
				})
			}()
		})
}

// tellBackups tells what the start swapped in, once, and each automatic
// backup that failed, and has Settings show the backups as they are now.
func (s *shell) tellBackups() {
	bk := s.a.Backups()
	was, now := s.backups.shown, bk.Status()
	s.backups.shown = &now
	if was != nil && *was != now {
		s.touch()
	}
	if n, err := bk.Failures(); n > s.backups.toldFails {
		s.backups.toldFails = n
		if err != nil {
			s.tell(player.Notice{Message: locales.BackupAutoFailedNotice(errorText(err)), Error: true})
		}
	}
	ap := bk.TakeApplied()
	switch {
	case ap == nil:
	case ap.Err != nil && ap.Undo:
		s.tell(player.Notice{Message: locales.BackupUndoFailed(errorText(ap.Err)), Error: true})
	case ap.Err != nil:
		s.tell(player.Notice{Message: locales.BackupSwapFailed(errorText(ap.Err)), Error: true})
	case ap.Undone:
		s.tell(notice(locales.BackupUndone()))
	case ap.Restored:
		s.tell(notice(locales.BackupRestored(ap.Backup.Local())))
		if ap.Downloads != nil {
			if n := ap.Downloads.Songs(); n > 0 {
				s.tell(notice(locales.BackupRestoredDownloading(n)))
			}
		}
	}
}

// backupDialog is the dialog of a backup by hand: the parts it holds, and
// what no backup holds.
func (s *shell) backupDialog() {
	dialogOf(s.bk().backingUp, func(b *backupChoice, open *ui.Signal[bool]) {
		k := &s.lk
		s.dialog(open, dialogOptions{key: "backup", title: locales.BackupDialogTitle(), width: 600}, func() {
			ui.Text(locales.BackupDialogIntro()).Style(style.FontSize(k.bodySize()), style.MaxWidth(540))
			for _, p := range backup.Parts {
				s.partBox("backup-part-"+string(p), partName(p), partAbout(p), b.parts[p], nil)
			}
			ui.Text(deviceWords(locales.BackupNever, locales.BackupNeverDevice)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(540))
			ui.Text(locales.BackupPrivate()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(540))
		}, func() {
			s.dialogButton("backup-cancel", locales.ShortcutsCancel(), false).OnClick(func() { s.closeDialog(open) })
			// Its name tells it from the row's button of the same words.
			save := s.dialogButton("backup-save", locales.BackupButton(), true).Label(locales.BackupSaveTitle())
			save.Disabled(func() bool { return len(b.parts.on()) == 0 }).AutoFocus().OnClick(func() {
				s.closeDialog(open)
				s.saveBackup(ui.Untrack(b.parts.on))
			})
		})
	})
}

// saveBackup asks where to save a backup of parts, beside the main
// thread, writes it there, and tells how it went.
func (s *shell) saveBackup(parts []backup.Part) {
	if onPhone {
		s.saveBackupPhone(parts)
		return
	}
	win := s.win
	go func() {
		path, err := saveFileDialog(mygo.SaveDialogOptions{Parent: win, Title: locales.BackupSaveTitle(), DefaultPath: backup.FileName(time.Now()),
			ButtonLabel: locales.BackupButton(), Filters: []mygo.FileFilter{{Name: locales.BackupFilter(), Extensions: []string{"zip"}}}, CreateDirectories: true})
		if err == nil && path == "" {
			return
		}
		if err == nil {
			if !strings.EqualFold(filepath.Ext(path), ".zip") {
				path += ".zip"
			}
			s.update(func() { s.tell(notice(locales.BackupSaving())) })
			err = s.a.Backups().Write(path, parts)
		}
		s.update(func() {
			if err != nil {
				s.tell(player.Notice{Message: locales.BackupFailed(errorText(err)), Error: true})
				return
			}
			s.tellAction(actionToast{locales.BackupSaved(filepath.Base(path)), showInFolderLabel(), func() { showInFolder(path) }})
		})
	}()
}

// saveCopy has the user choose where a copy of the file at path goes,
// under name, in the system's picker of places, and returns where it went,
// or "" when canceled, as MyGo's dialog does; tests replace it.
var saveCopy = func(path, name string) (string, error) { return mygo.Dialog.SaveCopy(path, name) }

// saveBackupPhone writes a backup of parts in the app's own temporary
// folder, beside the main thread, and has the user choose where a copy of
// it goes, in the system's picker: Files on iPhone and iPad, the storage
// access framework on Android, which reach the cloud drive the phone has,
// with no sign-in of MixMusic's own (#1229). The temporary file goes as
// the picker answers.
func (s *shell) saveBackupPhone(parts []backup.Part) {
	name := backup.FileName(time.Now())
	go func() {
		s.update(func() { s.tell(notice(locales.BackupSaving())) })
		dir, err := os.MkdirTemp("", "mixmusic-backup-")
		if err == nil {
			defer os.RemoveAll(dir)
			path := filepath.Join(dir, name)
			if err = s.a.Backups().Write(path, parts); err == nil {
				var saved string
				if saved, err = saveCopy(path, name); err == nil && saved == "" {
					return
				}
			}
		}
		s.update(func() {
			if err != nil {
				s.tell(player.Notice{Message: locales.BackupFailed(errorText(err)), Error: true})
				return
			}
			s.tell(notice(locales.BackupSaved(name)))
		})
	}()
}

// chooseRestore asks for a backup to restore, beside the main thread,
// checks it, and opens its dialog, or tells why it can't be restored.
func (s *shell) chooseRestore() {
	b := s.bk()
	if b.opening || b.staging || b.restore.Peek() != nil || s.a.Backups().Status().Staged {
		return
	}
	win := s.win
	go func() {
		paths, err := openFileDialog(mygo.OpenDialogOptions{Parent: win, Title: locales.BackupOpenTitle(),
			Filters: []mygo.FileFilter{{Name: locales.BackupFilter(), Extensions: []string{"zip"}}}})
		if err != nil || len(paths) == 0 {
			if err != nil {
				s.update(func() { s.tell(noticeOf(err)) })
			}
			return
		}
		path := paths[0]
		if onPhone {
			// The picker gave a copy of the file: it goes once the
			// backup is open (unpacked) or refused.
			defer os.Remove(path)
		}
		s.update(func() {
			b.opening = true
			s.touch()
			s.tell(notice(locales.BackupOpening()))
		})
		r, err := s.a.Backups().Open(path)
		s.update(func() {
			b.opening = false
			s.touch()
			if err != nil {
				s.tell(player.Notice{Message: locales.BackupRefused(filepath.Base(path), errorText(err)), Error: true})
				return
			}
			s.showRestore(r)
		})
	}()
}

// showRestore opens the dialog of the restore of r: every part it holds
// ticked, the library replaced, the folders of music matched as their
// names suggest.
func (s *shell) showRestore(r *app.Restore) {
	v := &restoreView{r: r, parts: partTicks{}, merge: ui.NewSignal(0),
		folders: ui.NewSignalFunc(maps.Clone(r.Folders), nil), download: ui.NewSignal(r.Counts.Downloads > 0),
		staging: ui.NewSignal(false), counting: ui.NewSignal(false), added: ui.NewSignal[*backup.Counts](nil)}
	for _, p := range r.Manifest.Parts {
		v.parts[p] = ui.NewSignal(true)
	}
	s.bk().restore.Set(v)
}

// ticks reports whether the dialog restores the part p, its downloads
// apart. Read in a binding, it follows it.
func (v *restoreView) ticks(p backup.Part) bool {
	on := v.parts[p]
	return p != backup.Downloads && on != nil && v.r.Manifest.Has(p) && on.Get()
}

// systemName names the system of a backup, as Go names it.
func systemName(system string) string {
	switch system {
	case "windows":
		return "Windows"
	case "darwin":
		return "macOS"
	case "linux":
		return "Linux"
	}
	return system
}

// restoreDialog is the dialog of a restore: where the backup comes from,
// what it holds, by part, to tick; the library replaced or added to; the
// folders of music matched; and that what's ticked replaces what's here.
func (s *shell) restoreDialog() {
	// Closed, it closes the backup it opened, which a restore staged takes.
	ui.Watch(s.bk().restore.Get, func(_, was *restoreView) {
		if was != nil && !was.staging.Peek() {
			go was.r.Close()
		}
	})
	dialogOf(s.bk().restore, func(v *restoreView, open *ui.Signal[bool]) {
		k, r := &s.lk, v.r
		m, n := r.Manifest, r.Counts
		// What adding the library adds is counted as the user chooses to add
		// it, and again for other folders.
		ui.Watch(func() string {
			if v.merge.Get() != 1 || !v.ticks(backup.Library) {
				return ""
			}
			return "folders " + foldersKey(v.folders.Get())
		}, func(key, _ string) {
			if key != "" {
				s.countAdded(v)
			}
		})
		s.dialog(open, dialogOptions{key: "restore", title: locales.BackupRestoreDialogTitle(), width: 640}, func() {
			ui.Text(locales.BackupRestoreFrom(m.Created.Local(), m.App, systemName(m.System))).Style(style.FontSize(k.bodySize()), style.MaxWidth(580))
			for _, p := range backup.Parts {
				if !m.Has(p) {
					continue
				}
				on := v.parts[p]
				switch p {
				case backup.Library:
					s.partBox("restore-part-library", partName(p),
						locales.BackupRestoreLibraryHolds(n.Liked, n.Disliked, n.Mixes, n.Plays, n.Artists, n.Podcasts), on, func() {
							ui.Show(on, func() {
								s.segmented("restore-merge", locales.BackupPartLibrary(), v.merge, nil, locales.BackupRestoreReplace(), locales.BackupRestoreMerge())
								ui.Show(func() bool { return v.merge.Get() == 1 }, func() {
									ui.Text(func() string {
										if a := v.added.Get(); a != nil && !v.counting.Get() {
											return locales.BackupRestoreAdds(a.Liked, a.Disliked, a.Mixes, a.Plays, a.Artists, a.Podcasts)
										}
										return locales.BackupRestoreCounting()
									}).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
								})
							})
						})
				case backup.Settings:
					s.partBox("restore-part-settings", partName(p), deviceWords(locales.BackupRestoreSettingsAbout, locales.BackupRestoreSettingsAboutDevice), on, nil)
				case backup.Addons:
					s.partBox("restore-part-addons", partName(p), locales.BackupRestoreAddons(n.Addons), on, nil)
				case backup.Queue:
					s.partBox("restore-part-queue", partName(p), locales.BackupRestoreQueue(n.Queue), on, nil)
				case backup.Downloads:
					if n.Downloads > 0 {
						s.partBox("restore-part-downloads", locales.BackupRestoreDownload(n.Downloads), locales.BackupRestoreDownloadAbout(), v.download, nil)
					}
				}
			}
			if len(r.Moved) > 0 && len(r.Here) > 0 {
				ui.Show(func() bool {
					library, queue := v.ticks(backup.Library), v.ticks(backup.Queue)
					return library || queue
				}, func() { s.restoreFolders(v) })
			}
			ui.Text(deviceWords(locales.BackupRestoreWarning, locales.BackupRestoreWarningDevice)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(580))
		}, func() {
			s.dialogButton("restore-cancel", locales.ShortcutsCancel(), false).OnClick(func() { s.closeDialog(open) })
			waits := func() bool {
				some := v.download.Get() && n.Downloads > 0
				for _, p := range backup.Parts {
					some = v.ticks(p) || some
				}
				staging, counting := v.staging.Get(), v.counting.Get()
				return !some || staging || counting
			}
			restore := func(label string) {
				s.dialogButton("restore-go", label, true).Disabled(waits).AutoFocus().OnClick(func() { s.stageRestore(v) })
			}
			ui.Show(func() bool { return v.staging.Get() && !onPhone }, func() { restore(locales.BackupRestarting()) },
				func() { restore(deviceWords(locales.BackupRestoreGo, locales.BackupRestoreGoDevice)) })
		})
	})
}

// restoreFolders matches each folder of music the backup of the dialog v
// came from that isn't here to one here, or none.
func (s *shell) restoreFolders(v *restoreView) {
	k := &s.lk
	ui.Column().Style(style.Gap(8)).Children(func() {
		ui.Text(locales.BackupRestoreFolders()).Style(style.FontSize(k.bodySize()), style.FontWeight(600))
		ui.Text(locales.BackupRestoreFoldersAbout()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(580))
		none := locales.BackupRestoreFolderNone()
		options := append([]string{none}, v.r.Here...)
		for i, from := range v.r.Moved {
			chosen := ui.NewSignal(cmp.Or(v.folders.Peek()[from], none))
			ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
				ui.Text(from).Style(style.FontSize(k.smallSize()), style.Grow(1), style.MinWidth(0), style.MaxLines(2))
				s.selectOf(chosen, options).Key("restore-folder-" + count(i)).Style(style.Width(260)).Label(locales.BackupRestoreFolderFor(from)).OnChange(func() {
					to := chosen.Peek()
					if to == none {
						to = ""
					}
					folders := maps.Clone(v.folders.Peek())
					if folders == nil {
						folders = map[string]string{}
					}
					folders[from] = to
					v.folders.Set(folders)
				})
			})
		}
	})
}

// foldersKey is a key of folders, which tells whether what adding the
// library adds was counted for them.
func foldersKey(folders map[string]string) string {
	var sb strings.Builder
	for _, from := range slices.Sorted(maps.Keys(folders)) {
		fmt.Fprintf(&sb, "%q=%q;", from, folders[from])
	}
	return sb.String()
}

// countAdded counts what adding the library of the backup of v adds, beside
// the main thread, once for each match of the folders; folders matched
// meanwhile are counted after.
func (s *shell) countAdded(v *restoreView) {
	folders := maps.Clone(v.folders.Peek())
	key := foldersKey(folders)
	if v.counting.Peek() || v.added.Peek() != nil && v.addedFor == key {
		return
	}
	v.counting.Set(true)
	go func() {
		added, err := v.r.Added(folders)
		s.update(func() {
			v.counting.Set(false)
			if !showing(s.bk().restore, v) {
				return
			}
			v.addedFor = key
			if err != nil {
				added = backup.Counts{}
			}
			v.added.Set(&added)
			if foldersKey(v.folders.Peek()) != key {
				s.countAdded(v)
			}
		})
	}()
}

// stageRestore stages the restore of what the dialog v ticked, beside the
// main thread, then restarts MixMusic to swap it in.
func (s *shell) stageRestore(v *restoreView) {
	b := s.bk()
	choice := backup.Choice{Merge: v.merge.Peek() == 1, Folders: maps.Clone(v.folders.Peek()), Download: v.download.Peek()}
	for _, p := range backup.Parts {
		if on := v.parts[p]; on != nil && on.Peek() && v.r.Manifest.Has(p) {
			choice.Parts = append(choice.Parts, p)
		}
	}
	b.staging = true
	v.staging.Set(true)
	go func() {
		err := s.a.Backups().Stage(v.r, choice)
		s.update(func() {
			b.staging = false
			if showing(b.restore, v) {
				b.restore.Set(nil)
			}
			s.touch()
			if err != nil {
				s.tell(player.Notice{Message: locales.BackupRestoreFailed(errorText(err)), Error: true})
				return
			}
			s.swapIn()
		})
	}()
}
