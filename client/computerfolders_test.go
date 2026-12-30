package main

import (
	"path/filepath"
	"testing"

	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// The songs of these tests are made up, as computer_test.go's.

// TestComputerFolders shows Library › On this computer › Folders: a tile
// of each folder that holds tracks, with its path under its music folder
// and how many tracks it plays; and a folder's page, the folders in it,
// then its tracks.
func TestComputerFolders(t *testing.T) {
	s, music := computerShell(t, settings.LayoutTiles, "mix")
	tt := testerOf(t, s, 1280, 1400)
	show(s, tt, "/library/computer")
	if !tt.HasText("Folders") {
		t.Errorf("no section Folders in %q", tt.Texts())
	}
	s.computer.view.Set(3)
	tt.Frame()
	for _, want := range []string{"Shore", filepath.Join("Harbour Lights", "Shore") + " · 3 tracks", "Kites", music + " · 6 tracks"} {
		if !tt.HasText(want) {
			t.Errorf("no %q in the folders %q", want, tt.Texts())
		}
	}

	// A folder of folders lists them; a folder of tracks its tracks.
	show(s, tt, folderPath(localfiles.FolderID(filepath.Join(music, "Harbour Lights"))))
	if !tt.HasText("Shore") || tt.HasText("Slow Tide") {
		t.Errorf("Harbour Lights' page: %q", tt.Texts())
	}
	show(s, tt, folderPath(localfiles.FolderID(filepath.Join(music, "Harbour Lights", "Shore"))))
	for _, want := range []string{"Slow Tide", "Low Water", "Gulls at Noon", "3 tracks"} {
		if !tt.HasText(want) {
			t.Errorf("no %q in Shore's page %q", want, tt.Texts())
		}
	}
	show(s, tt, folderPath(localfiles.FolderID(filepath.Join(music, "Elsewhere"))))
	if !tt.HasText("This folder holds no music of your library now.") {
		t.Errorf("a folder of no music: %q", tt.Texts())
	}
}
