package app

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/backup"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// The tests of this package save settings.json as they change the settings,
// but for those of fileApp: most end without closing their app, whose folder
// goes then.
func init() { settingsBehind = false }

// errDiskFull is why a save of these tests fails.
var errDiskFull = errors.New("no space left on device")

// heldSaves are the saves of settings.json, each of which waits for the test.
type heldSaves struct {
	t     *testing.T
	asked chan struct{}
	let   chan error
}

// heldApp is fileApp, whose settings.json is on a disk that waits.
func heldApp(t *testing.T, text string) (*App, *heldSaves) {
	t.Helper()
	a := fileApp(t, text)
	h := &heldSaves{t: t, asked: make(chan struct{}), let: make(chan error)}
	ended := make(chan struct{})
	a.settings.SaveBehind(a.settingsSaved, func() error {
		select {
		case h.asked <- struct{}{}:
		case <-ended:
			return nil
		}
		// A test that failed as a save waited lets it go as it ends.
		select {
		case err := <-h.let:
			return err
		case <-ended:
			return nil
		}
	})
	t.Cleanup(func() { close(ended) })
	return a, h
}

// waits waits for a save to wait on the disk.
func (h *heldSaves) waits() {
	h.t.Helper()
	select {
	case <-h.asked:
	case <-time.After(10 * time.Second):
		h.t.Fatal("settings.json isn't saved")
	}
}

// goes has the save that waits go on, or fail with err.
func (h *heldSaves) goes(err error) { h.let <- err }

func changeSettings(t *testing.T, a *App, fn func(*settings.Settings)) {
	t.Helper()
	if _, err := (&Preferences{a}).Update(fn); err != nil {
		t.Fatal(err)
	}
}

// savedSettings are the settings settings.json holds, once the changes made
// are saved.
func savedSettings(t *testing.T, a *App) settings.Settings {
	t.Helper()
	s, err := settings.Decode([]byte(readSaved(t, a)))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// TestSettingsApplyWhileTheDiskWaits changes settings while the disk holds a
// save of settings.json back: they apply at once, and the file holds the last
// ones once the disk goes on, as MixMusic quits then too.
func TestSettingsApplyWhileTheDiskWaits(t *testing.T) {
	a, h := heldApp(t, `{"theme": "mix"}`)
	changeSettings(t, a, func(s *settings.Settings) { s.SpotifyClientID = "one" })
	h.waits()
	changeSettings(t, a, func(s *settings.Settings) { s.SpotifyClientID = "two" })
	changeSettings(t, a, func(s *settings.Settings) { s.Crossfade = 5 })
	if got := a.settings.Get(); got.SpotifyClientID != "two" || got.Crossfade != 5 || a.auth.ClientID() != "two" {
		t.Errorf("while the disk waits, the settings are %q, %d, and Spotify's client ID %q", got.SpotifyClientID, got.Crossfade, a.auth.ClientID())
	}
	quit := make(chan struct{})
	go func() { a.flush(); close(quit) }()
	select {
	case <-quit:
		t.Error("MixMusic quit before the change was saved")
	case <-time.After(20 * time.Millisecond):
	}
	h.goes(nil)
	h.waits()
	h.goes(nil)
	select {
	case <-quit:
	case <-time.After(10 * time.Second):
		t.Fatal("MixMusic doesn't quit")
	}
	if s := savedSettings(t, a); s.SpotifyClientID != "two" || s.Crossfade != 5 {
		t.Errorf("settings.json holds %q, %d", s.SpotifyClientID, s.Crossfade)
	}
}

// TestUnsavedSettingsAreTold tells of a save of settings.json that fails: the
// change stays, and is saved with the next one, or for a backup.
func TestUnsavedSettingsAreTold(t *testing.T) {
	a, h := heldApp(t, `{"theme": "aurora"}`)
	prefs := &Preferences{a}
	n := told(t, a)
	changeSettings(t, a, func(s *settings.Settings) { s.Crossfade = 5 })
	h.waits()
	seq, was := prefs.File().Seq, n.Load()
	h.goes(errDiskFull)
	until(t, "the failure told", func() bool { return prefs.File().Seq == seq+1 && n.Load() > was })
	if f := prefs.File(); f.Notice.Kind != NoticeUnsaved || !errors.Is(f.Notice.Err, errDiskFull) || f.Problem != "" {
		t.Errorf("File = %+v", f)
	}
	if got := prefs.Get().Crossfade; got != 5 {
		t.Errorf("crossfade %d, want 5", got)
	}
	// A backup isn't written without the change.
	backupPath := filepath.Join(t.TempDir(), "mixmusic-backup.zip")
	wrote := make(chan error, 1)
	go func() { wrote <- a.Backups().Write(backupPath, backup.Parts) }()
	h.waits()
	h.goes(errDiskFull)
	select {
	case err := <-wrote:
		if !errors.Is(err, errDiskFull) {
			t.Errorf("the backup = %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the backup didn't end")
	}
	if _, err := os.Stat(backupPath); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a backup was written without the change: %v", err)
	}
	// One that holds no settings is written all the same.
	go func() { wrote <- a.Backups().Write(backupPath, []backup.Part{backup.Library}) }()
	h.waits()
	h.goes(errDiskFull)
	select {
	case err := <-wrote:
		if err != nil {
			t.Errorf("the backup of the library = %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the backup of the library didn't end")
	}
	go a.keepPending(true)
	h.waits()
	h.goes(nil)
	if s := savedSettings(t, a); s.Theme != "aurora" || s.Crossfade != 5 {
		t.Errorf("settings.json holds %q, %d", s.Theme, s.Crossfade)
	}
	if got := prefs.File().Seq; got != seq+1 {
		t.Errorf("a save that went well was told: %+v", prefs.File())
	}
}

// TestUnsavedOverAnEdit tells of a save that fails after it took an edit of
// settings.json in, rather than of the edit, which applies.
func TestUnsavedOverAnEdit(t *testing.T) {
	a, h := heldApp(t, `{"theme": "mix"}`)
	prefs := &Preferences{a}
	changeSettings(t, a, func(s *settings.Settings) { s.Crossfade = 5 })
	h.waits()
	seq := prefs.File().Seq
	writeSettings(t, a.settings.Path(), `{"theme": "aurora", "spotifyClientId": "edited"}`)
	h.goes(nil)
	h.waits()
	h.goes(errDiskFull)
	h.waits() // once more, as the edit changed the settings
	if f := prefs.File(); f.Seq != seq+2 || f.Notice.Kind != NoticeUnsaved {
		t.Errorf("File = %+v, want the failure told last", f)
	}
	if got := prefs.Get(); got.Theme != "aurora" || got.Crossfade != 5 || a.auth.ClientID() != "edited" {
		t.Errorf("the settings are %q, %d, and Spotify's client ID %q", got.Theme, got.Crossfade, a.auth.ClientID())
	}
	h.goes(nil)
	if s := savedSettings(t, a); s.Theme != "aurora" || s.Crossfade != 5 {
		t.Errorf("settings.json holds %q, %d", s.Theme, s.Crossfade)
	}
}

// TestEditAsSettingsAreSaved edits settings.json while the disk holds a save
// back: the edit applies, but for what changed meanwhile, which is newer.
func TestEditAsSettingsAreSaved(t *testing.T) {
	a, h := heldApp(t, `{"theme": "mix"}`)
	prefs := &Preferences{a}
	seq := prefs.File().Seq
	changeSettings(t, a, func(s *settings.Settings) { s.Crossfade = 5 })
	h.waits()
	writeSettings(t, a.settings.Path(), `{"theme": "aurora", "crossfade": 6, "spotifyClientId": "edited", "crosfade": 1}`)
	h.goes(nil)
	h.waits() // over the edit
	// The user goes on: what applied as the save ends is what they chose.
	changeSettings(t, a, func(s *settings.Settings) { s.SpotifyClientID = "chosen" })
	h.goes(nil)
	h.waits()
	h.goes(nil)
	until(t, "the edit told", func() bool { return prefs.File().Seq == seq+1 })
	// Crossfade 6 is in range: that the change waiting goes over it isn't told.
	if f := prefs.File(); f.Notice.Kind != NoticeApplied || len(f.Notice.Unknown) != 1 || len(f.Notice.Adjusted) != 0 {
		t.Errorf("File = %+v", f)
	}
	if s := savedSettings(t, a); s.Theme != "aurora" || s.Crossfade != 5 || s.SpotifyClientID != "chosen" {
		t.Errorf("settings.json holds %q, %d, %q", s.Theme, s.Crossfade, s.SpotifyClientID)
	}
	if got := prefs.Get(); got.Theme != "aurora" || got.Crossfade != 5 || a.auth.ClientID() != "chosen" {
		t.Errorf("the settings are %q, %d, and Spotify's client ID %q", got.Theme, got.Crossfade, a.auth.ClientID())
	}
}
