package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/locales"
)

// backupDeviceCases are a computer's texts and a phone's, tablet's or TV's
// twins, where a computer's name the computer and the logs folder (#1401).
var backupDeviceCases = []struct {
	name  string
	phone bool
}{{"computer", false}, {"phone", true}}

// backupSettingsPath is the Settings page with the Backups group: About on
// a phone, a tablet or a TV, Desktop on a computer.
func backupSettingsPath(phone bool) string {
	if phone {
		return settingsPath("about", "")
	}
	return "/settings/desktop"
}

// TestBackupDialogSaysTheDevice has the Back up dialog tell a phone, a
// tablet or a TV what a backup never holds and what a restore keeps
// without a yt-dlp or a folder, where a computer names both (#1401).
func TestBackupDialogSaysTheDevice(t *testing.T) {
	for _, tc := range backupDeviceCases {
		t.Run(tc.name, func(t *testing.T) {
			defer func(was bool) { onPhone = was }(onPhone)
			onPhone = tc.phone
			s := newTestShell(t)
			tt := testerOf(t, s, 390, 4000)
			show(s, tt, backupSettingsPath(tc.phone))
			if !reveal(tt, "Back up…") {
				t.Fatalf("no Back up row: %q", tt.Texts())
			}
			click(t, s, tt, "Back up…")
			never, settings := locales.BackupNever(), locales.BackupPartSettingsAbout()
			otherNever, otherSettings := locales.BackupNeverDevice(), locales.BackupPartSettingsAboutDevice()
			if tc.phone {
				never, otherNever = otherNever, never
				settings, otherSettings = otherSettings, settings
			}
			for _, want := range []string{never, settings} {
				if !tt.HasText(want) {
					t.Errorf("the dialog doesn't show %q: %q", want, tt.Texts())
				}
			}
			for _, other := range []string{otherNever, otherSettings} {
				if tt.HasText(other) {
					t.Errorf("the dialog shows %q: %q", other, tt.Texts())
				}
			}
		})
	}
}

// TestRestoreDialogSaysTheDevice has the Restore dialog tell a phone, a
// tablet or a TV what stays of this device and to close MixMusic and open
// it again, where a computer names itself and says MixMusic restarts
// (#1401).
func TestRestoreDialogSaysTheDevice(t *testing.T) {
	for _, tc := range backupDeviceCases {
		t.Run(tc.name, func(t *testing.T) {
			defer func(was bool) { onPhone = was }(onPhone)
			onPhone = tc.phone
			file := backupOf(t)
			backupDialogs(t, func(mygo.OpenDialogOptions) ([]string, error) { return []string{file}, nil }, nil)
			s := newTestShell(t)
			tt := testerOf(t, s, 390, 4000)
			show(s, tt, backupSettingsPath(tc.phone))
			if !reveal(tt, "Restore…") {
				t.Fatalf("no Restore row: %q", tt.Texts())
			}
			click(t, s, tt, "Restore…")
			until(t, s, tt, "the restore's dialog", func() bool { return tt.HasText("Restore a backup") })
			about, warning := locales.BackupRestoreSettingsAbout(), locales.BackupRestoreWarning()
			otherAbout, otherWarning := locales.BackupRestoreSettingsAboutDevice(), locales.BackupRestoreWarningDevice()
			if tc.phone {
				about, otherAbout = otherAbout, about
				warning, otherWarning = otherWarning, warning
			}
			for _, want := range []string{about, warning} {
				if !tt.HasText(want) {
					t.Errorf("the dialog doesn't show %q: %q", want, tt.Texts())
				}
			}
			for _, other := range []string{otherAbout, otherWarning} {
				if tt.HasText(other) {
					t.Errorf("the dialog shows %q: %q", other, tt.Texts())
				}
			}
		})
	}
}

// TestRestoreRowNamesNoPhoneOnATablet has the Restore row, which a tablet
// and a TV share with a phone, say this device's list of places, not a
// phone's (#1401).
func TestRestoreRowNamesNoPhoneOnATablet(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 4000)
	show(s, tt, settingsPath("about", ""))
	if !reveal(tt, locales.BackupRestoreAboutPhone()) {
		t.Fatalf("no Restore row: %q", tt.Texts())
	}
	if got := locales.BackupRestoreAboutPhone(); strings.Contains(got, "phone") {
		t.Errorf("the Restore row names a phone: %q", got)
	}
}

// TestMemoryRowsSayTheDevice has a phone, a tablet or a TV tell of the
// memory log it can save, in place of a logs folder it can't open, where a
// computer says it writes to the logs folder (#1401).
func TestMemoryRowsSayTheDevice(t *testing.T) {
	for _, tc := range backupDeviceCases {
		t.Run(tc.name, func(t *testing.T) {
			defer func(was bool) { onPhone = was }(onPhone)
			onPhone = tc.phone
			s := newTestShell(t)
			t.Cleanup(func() { _ = s.svc.System.RecordMemory(false) })
			if err := s.svc.System.RecordMemory(true); err != nil {
				t.Fatal(err)
			}
			tt := testerOf(t, s, 390, 6000)
			show(s, tt, settingsPath("about", ""))
			record, heap := locales.MemoryRecordAbout(), locales.MemoryHeapAbout()
			otherRecord, otherHeap := locales.MemoryRecordAboutDevice(), locales.MemoryHeapAboutDevice()
			if tc.phone {
				record, otherRecord = otherRecord, record
				heap, otherHeap = otherHeap, heap
			}
			for _, want := range []string{record, heap} {
				if !reveal(tt, want) && !tt.HasText(want) {
					t.Errorf("Settings › About doesn't show %q: %q", want, tt.Texts())
				}
			}
			for _, other := range []string{otherRecord, otherHeap} {
				if tt.HasText(other) {
					t.Errorf("Settings › About shows %q: %q", other, tt.Texts())
				}
			}
		})
	}
}
