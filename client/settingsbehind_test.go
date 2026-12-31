package main

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/locales"
)

// diskSaves are the saves of settings.json, each of which waits for the test.
type diskSaves struct {
	asked chan struct{}
	let   chan error
}

// savesShell is the main window of an app whose settings.json is on a disk
// that waits, and whose player reads the settings as they are.
func savesShell(t *testing.T) (*shell, *diskSaves) {
	t.Helper()
	d := &diskSaves{asked: make(chan struct{}), let: make(chan error)}
	ended := make(chan struct{})
	s := newTestShellWith(t, func(o *app.Options) {
		o.BeforeSettingsSave = func() error {
			select {
			case d.asked <- struct{}{}:
			case <-ended:
				return nil
			}
			// A test that failed as a save waited lets it go as it ends.
			select {
			case err := <-d.let:
				return err
			case <-ended:
				return nil
			}
		}
	}, func(a *app.App) player.Services { return savedSettings{testPlayer{a: a}} }, player.Saved{})
	// Before the app closes, which saves what waits.
	t.Cleanup(func() { close(ended) })
	s.main = true
	return s, d
}

// waits waits for a save to wait on the disk.
func (d *diskSaves) waits(t *testing.T) {
	t.Helper()
	select {
	case <-d.asked:
	case <-time.After(10 * time.Second):
		t.Fatal("settings.json isn't saved")
	}
}

// goes has the save that waits go on, or fail with err.
func (d *diskSaves) goes(err error) { d.let <- err }

// keptSettings are the settings settings.json holds once those chosen are
// saved, behind the choice.
func keptSettings(t *testing.T, s *shell) settings.Settings {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(time.Millisecond) {
		file, now := kept(t, s).Clean(), s.svc.Preferences.Get()
		if reflect.DeepEqual(file, now) {
			return file
		}
		if time.Now().After(deadline) {
			t.Fatal("settings.json doesn't hold what was chosen")
		}
	}
}

// kept are the settings settings.json holds.
func kept(t *testing.T, s *shell) settings.Settings {
	t.Helper()
	data, err := store.ReadFile(s.svc.Preferences.File().Path)
	if err != nil {
		t.Fatal(err)
	}
	st, err := settings.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

// TestSettingsWhileTheDiskWaits turns switches while the disk holds a save of
// settings.json back: each shows and applies at once, and the music goes on.
// The file then holds the last choices.
func TestSettingsWhileTheDiskWaits(t *testing.T) {
	s, d := savesShell(t)
	tt := testerOf(t, s, 1280, 2400) // tall enough for both switches
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	show(s, tt, "/settings/appearance")
	sidebar := locales.AppearanceIconsOnlySidebar()
	artwork := locales.AppearanceFollowArtwork()
	isOn := func(name string) bool {
		t.Helper()
		a, ok := tt.AccessByRole(ui.RoleSwitch, name)
		if !ok {
			t.Fatalf("no switch %q", name)
		}
		return a.Checked
	}
	folded, followed := isOn(sidebar), isOn(artwork)
	clickRole(t, s, tt, ui.RoleSwitch, sidebar)
	d.waits(t)
	clickRole(t, s, tt, ui.RoleSwitch, artwork)
	if isOn(sidebar) == folded || isOn(artwork) == followed {
		t.Error("a switch doesn't show what was chosen while the disk waits")
	}
	if s.railFolded() == folded {
		t.Error("the sidebar doesn't follow its switch while the disk waits")
	}
	if got := s.svc.Preferences.Get(); got.SidebarCollapsed == folded || got.DynamicAccent == followed {
		t.Errorf("the settings while the disk waits: %v, %v", got.SidebarCollapsed, got.DynamicAccent)
	}
	s.p.Next()
	s.settle(t, func(st player.State) bool {
		cur, ok := st.Current()
		return ok && st.Playing && cur.Track.ID == testTracks[1].ID
	})
	if got := kept(t, s); got.SidebarCollapsed != folded {
		t.Error("settings.json was saved while the disk waited")
	}
	d.goes(nil)
	d.waits(t) // what changed meanwhile
	d.goes(nil)
	if got := keptSettings(t, s); got.SidebarCollapsed == folded || got.DynamicAccent == followed {
		t.Errorf("settings.json holds %v, %v", got.SidebarCollapsed, got.DynamicAccent)
	}
	tt.Frame()
	if len(notesSeen[s]) != 0 || len(keyedSeen[s]) != 0 {
		t.Errorf("told %+v, %+v", notesSeen[s], keyedSeen[s])
	}
}

// TestUnsavedSettingsToast tells, in one toast, that settings.json can't be
// saved: what was chosen stays, and is saved with the next choice.
func TestUnsavedSettingsToast(t *testing.T) {
	s, d := savesShell(t)
	tt := testerOf(t, s, 1280, 2400) // tall enough for both switches
	show(s, tt, "/settings/appearance")
	sidebar := locales.AppearanceIconsOnlySidebar()
	folded := s.set.SidebarCollapsed
	full := errors.New("no space left on device")
	clickRole(t, s, tt, ui.RoleSwitch, sidebar)
	seq := s.svc.Preferences.File().Seq
	for i := range 2 {
		if i > 0 {
			clickRole(t, s, tt, ui.RoleSwitch, locales.AppearanceFollowArtwork())
		}
		d.waits(t)
		d.goes(full)
		waitFor(t, s, func() bool { return s.svc.Preferences.File().Seq == seq+i+1 })
		s.refresh()
		drain(s)
		tt.Frame()
		n := 0
		for _, text := range tt.Texts() {
			if text == full.Error() {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%d toasts tell the failure: %q", n, tt.Texts())
		}
	}
	if s.set.SidebarCollapsed == folded || s.svc.Preferences.Get().SidebarCollapsed == folded {
		t.Error("the choice went as its save failed")
	}
	clickRole(t, s, tt, ui.RoleSwitch, locales.AppearanceFollowArtwork())
	d.waits(t)
	d.goes(nil)
	if keptSettings(t, s).SidebarCollapsed == folded {
		t.Error("the choice whose save failed isn't saved with the next")
	}
}
