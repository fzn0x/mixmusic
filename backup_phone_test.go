package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/backup"
	"github.com/fzn0x/mixmusic/locales"
)

// TestPhoneBackupToThePicker backs up on a phone (#1229): Settings › About
// has the Backups group, and Back up writes the backup the system's picker
// of places is handed, a copy of which it keeps; the temporary file goes.
func TestPhoneBackupToThePicker(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	var temp, asked string
	kept := filepath.Join(t.TempDir(), "kept.zip")
	defer func(was func(string, string) (string, error)) { saveCopy = was }(saveCopy)
	saveCopy = func(path, name string) (string, error) {
		temp, asked = path, name
		data, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		return kept, os.WriteFile(kept, data, 0o644)
	}
	backupDialogs(t, nil, func(mygo.SaveDialogOptions) (string, error) {
		t.Error("the save dialog of computers is asked on a phone")
		return "", nil
	})
	s := newTestShell(t)
	tt := testerOf(t, s, 390, 4000)
	show(s, tt, settingsPath("about", ""))
	if !reveal(tt, locales.BackupAboutPhone()) {
		t.Fatalf("no Backups group: %q", tt.Texts())
	}
	if tt.HasText(locales.BackupAutoTitle()) {
		t.Error("a phone shows the automatic backups")
	}
	click(t, s, tt, "Back up…")
	clickRole(t, s, tt, ui.RoleButton, "Save the backup")
	until(t, s, tt, "the backup", func() bool { return tt.HasText(locales.BackupSaved(asked)) })
	b, err := backup.Open(kept, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if len(b.Manifest.Parts) == 0 {
		t.Error("the backup holds no part")
	}
	// It goes just after the notice comes.
	until(t, s, tt, "the temporary backup to go", func() bool { return gone(temp) })
}

// gone reports whether no file is at path.
func gone(path string) bool {
	_, err := os.Stat(path)
	return errors.Is(err, fs.ErrNotExist)
}

// TestPhoneRestoreFromThePicker restores on a phone: the picker's copy of
// the backup opens, is removed, and a restore tells to close MixMusic and
// open it again, as a phone's app never quits itself.
func TestPhoneRestoreFromThePicker(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	file := backupOf(t)
	restarts, _ := backupDialogs(t, func(mygo.OpenDialogOptions) ([]string, error) { return []string{file}, nil }, nil)
	s := newTestShell(t)
	tt := testerOf(t, s, 390, 4000)
	show(s, tt, settingsPath("about", ""))
	click(t, s, tt, "Restore…")
	until(t, s, tt, "the restore's dialog", func() bool { return tt.HasText("Restore a backup") })
	// It goes just after the dialog opens.
	until(t, s, tt, "the picker's copy to go", func() bool { return gone(file) })
	clickRole(t, s, tt, ui.RoleButton, locales.BackupRestoreGoDevice())
	until(t, s, tt, "the notice", func() bool { return tt.HasText(locales.BackupPhoneRestart()) })
	if *restarts != 0 {
		t.Error("a phone restarts itself")
	}
	if !backup.Staged(s.svc.System.Info().DataDir) {
		t.Error("nothing is staged")
	}
}
