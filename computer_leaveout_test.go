package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/settings"
)

// The songs of these tests are made up, as computer_test.go's: each plays
// for a second.

// waitScanned rescans the music on this computer, and waits for the scan.
func waitScanned(t *testing.T, s *shell) {
	t.Helper()
	v := s.svc.LocalFiles.Version()
	s.svc.LocalFiles.Rescan()
	for deadline := time.Now().Add(10 * time.Second); s.svc.LocalFiles.Status().Scanning || s.svc.LocalFiles.Version() == v; {
		if time.Now().After(deadline) {
			t.Fatal("the scan didn't end")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestComputerLeaveOut lists, in Settings › Playback › Music on this
// computer, a folder left out under its music folder, with how many tracks
// it leaves out; the tracks too short; and the files hidden with Hide from
// library, which shows them again.
func TestComputerLeaveOut(t *testing.T) {
	s, music := computerShell(t, settings.LayoutTiles, "mix")
	tt := testerOf(t, s, 1280, 4000)
	show(s, tt, "/settings/playback")
	for _, want := range []string{"Skip files shorter than", "Leaves voice memos and sound effects out of the library, by the lengths it knows.", "leave out a folder"} {
		if !tt.HasText(want) {
			t.Errorf("no %q in Settings", want)
		}
	}
	if tt.HasText("Hidden from library") {
		t.Error("a list of files hidden, of none")
	}

	s.setPref(func(st *settings.Settings) { st.LeftOutFolders = []string{filepath.Join(music, "Ada Field")} })
	s.save()
	waitScanned(t, s)
	tt.Frame()
	for _, want := range []string{"Left out: Ada Field", "Leaves out 2 tracks", "4 tracks"} {
		if !tt.HasText(want) {
			t.Errorf("no %q in Settings: %q", want, tt.Texts())
		}
	}

	// Hidden from its menu, a song leaves the library, until shown again.
	show(s, tt, "/library/computer")
	if err := tt.RightClick("Slow Tide"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Hide from library"); err != nil {
		t.Fatalf("%v: the menu holds %q", err, tt.Menu())
	}
	tt.Frame()
	slow := filepath.Join(music, "Harbour Lights", "Shore", "01.wav")
	if !slices.ContainsFunc(s.set.HiddenFiles, func(p string) bool { return settings.SamePath(p, slow) }) {
		t.Fatalf("files hidden %q", s.set.HiddenFiles)
	}
	if !tt.HasText("Slow Tide is hidden from the library") {
		t.Errorf("no toast of the song hidden in %q", tt.Texts())
	}
	for _, tr := range s.svc.LocalFiles.Tracks() {
		if tr.Title == "Slow Tide" {
			t.Error("the song hidden is still in the library")
		}
	}
	show(s, tt, "/settings/playback?q=hidden")
	for _, want := range []string{"Hidden from library", "01.wav", "show again"} {
		if !tt.HasText(want) {
			t.Errorf("no %q in Settings", want)
		}
	}
	if err := tt.Click("show again"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(s.set.HiddenFiles) != 0 || tt.HasText("Hidden from library") {
		t.Errorf("shown again, files hidden %q", s.set.HiddenFiles)
	}

	// Each file plays a second: all of them are short of 15 seconds.
	s.setPref(func(st *settings.Settings) { st.SkipShorter = 15 })
	s.save()
	show(s, tt, "/settings/playback?q=shorter")
	if !tt.HasText("Leaves out 4 tracks") {
		t.Errorf("no count of the tracks too short in %q", tt.Texts())
	}
	if _, err := os.Stat(slow); err != nil {
		t.Errorf("a file left out was touched: %v", err)
	}
}
