package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// cueShell is computerShell with an album more, kept as one file of 3 s
// with a cue sheet of two tracks, and two sheets that don't work.
func cueShell(t *testing.T) (*shell, string) {
	t.Helper()
	s, music := computerShell(t, settings.LayoutTiles, "mix")
	dir := filepath.Join(music, "Orin Vale")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Three of the second localWAV makes, in one file.
	wav := localWAV("", "", "", "", 330)
	pcm := bytes.Repeat(wav[44:44+16000], 3)
	wav = append(bytes.Clone(wav[:40]), binary.LittleEndian.AppendUint32(nil, uint32(len(pcm)))...)
	wav = append(wav, pcm...)
	binary.LittleEndian.PutUint32(wav[4:], uint32(len(wav)-8))
	for name, data := range map[string][]byte{
		"Long Shore.wav": wav,
		"Long Shore.cue": []byte("PERFORMER \"Orin Vale\"\nTITLE \"Long Shore\"\nREM GENRE Folk\nFILE \"Long Shore.wav\" WAVE\n" +
			"  TRACK 01 AUDIO\n    TITLE \"Slack Water\"\n    INDEX 01 00:00:00\n  TRACK 02 AUDIO\n    TITLE \"Spring Tide\"\n    INDEX 01 00:02:00\n"),
		"Gone.cue":   []byte("FILE \"Gone.wav\" WAVE\n  TRACK 01 AUDIO\n    INDEX 01 00:00:00\n  TRACK 02 AUDIO\n    INDEX 01 01:00:00\n"),
		"Broken.cue": []byte("FILE \"Broken.wav\" WAVE\n  TRACK 01 AUDIO\n    INDEX 01 00:00:00\n  TRACK 02 AUDIO\n    INDEX 01 59:00:00\n"),
		"Broken.wav": localWAV("Undertow", "Orin Vale", "", "", 440),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	v := s.svc.LocalFiles.Version()
	s.svc.LocalFiles.Rescan()
	for deadline := time.Now().Add(10 * time.Second); s.svc.LocalFiles.Status().Scanning || s.svc.LocalFiles.Version() == v; {
		if time.Now().After(deadline) {
			t.Fatal("the scan didn't end")
		}
		time.Sleep(10 * time.Millisecond)
	}
	return s, filepath.Join(dir, "Long Shore.wav")
}

// TestComputerSheets shows an album kept as one file as the tracks of its
// cue sheet in Library › On this computer, and tells in Settings of the
// sheets that don't work, and why (#1926).
func TestComputerSheets(t *testing.T) {
	s, _ := cueShell(t)
	tt := testerOf(t, s, 1280, 4000)
	show(s, tt, "/library/computer")
	for _, want := range []string{"Slack Water", "Spring Tide", "Undertow"} {
		if !tt.HasText(want) {
			t.Errorf("no %q in %q", want, tt.Texts())
		}
	}
	show(s, tt, "/settings/playback")
	all := strings.Join(tt.Texts(), "\n")
	for _, want := range []string{"9 tracks", locales.ComputerSettingsSheetsNoFile(1), locales.ComputerSettingsSheetsBroken(1)} {
		if !strings.Contains(all, want) {
			t.Errorf("Settings tells no %q", want)
		}
	}
}

// TestComputerSheetMenus offers, for a track of a cue sheet and its album,
// nothing that works on a whole file but the way to it (#1926).
func TestComputerSheetMenus(t *testing.T) {
	s, _ := cueShell(t)
	tt := testerOf(t, s, 1280, 4000)
	files := []string{locales.LocalTagsEditInfoItem(), locales.LocalTagsMoveToAlbumItem(), locales.LibraryHideFromLibrary(), locales.ExportMenu(), locales.CopiesLink()}
	where := []string{locales.ComputerShowInExplorer(), locales.ComputerShowInFinder(), locales.ComputerShowInFolder()}
	show(s, tt, "/library/computer")
	for title, sheet := range map[string]bool{"Slack Water": true, "Undertow": false} {
		items := menuOf(t, tt, title)
		for _, it := range files {
			if slices.Contains(items, it) == sheet {
				t.Errorf("the menu of %s, of a sheet: %v, has %q: %v", title, sheet, it, !sheet)
			}
		}
		if !slices.ContainsFunc(where, func(it string) bool { return slices.Contains(items, it) }) {
			t.Errorf("the menu of %s has no way to its file: %q", title, items)
		}
	}
	s.computer.view.Set(1)
	tt.Frame()
	for album, sheet := range map[string]bool{"Long Shore": true, "Kites": false} {
		if items := menuOf(t, tt, album); slices.Contains(items, locales.LocalTagsEditAlbumItem()) == sheet {
			t.Errorf("the menu of the album %s: %q", album, items)
		}
	}
	for _, t2 := range slices.Concat(s.copiesFound("water", nil), s.ownFileFound("water")) {
		if localfiles.IsPart(t2.ID) {
			t.Errorf("%s is offered as a file", t2.Title)
		}
	}
	// Nor does Move to album… offer the sheet's album, which takes no file.
	var moves []string
	for _, a := range s.moveFound(media.Track{}, "") {
		moves = append(moves, a.Title)
	}
	if !slices.Contains(moves, "Kites") || slices.Contains(moves, "Long Shore") {
		t.Errorf("Move to album… offers %q", moves)
	}
	if n := len(s.ownFileFound("water")); n != 1 {
		t.Errorf("%d files found for water, want Low Water's", n)
	}
}

// TestComputerSheetTold names the file of a track of a cue sheet in a
// failure, its genre in Track info, and the album as a file of it opens
// (#1926).
func TestComputerSheetTold(t *testing.T) {
	s, path := cueShell(t)
	o := s.svc.LocalFiles.Open([]string{path})
	if len(o.Tracks) != 2 || o.Files != 1 {
		t.Fatalf("opened %+v", o)
	}
	if got := openedTitle(o.Tracks); got != "Long Shore" {
		t.Errorf("the file opens as %q", got)
	}
	if got := openedTitle(o.Tracks[:1]); got != "Slack Water" {
		t.Errorf("one track opens as %q", got)
	}
	if got := failureFromSaid(o.Tracks[1], privacy{}); !strings.Contains(got, "Long Shore.wav") {
		t.Errorf("a failure tells %q", got)
	}
	info, err := s.svc.Player.TrackInfo(t.Context(), o.Tracks[1], nil)
	if err != nil {
		t.Fatal(err)
	}
	if rows := tagRows(info); !slices.Contains(rows, infoRow{locales.LocalTagsGenre(), "Folk", false}) || !slices.Contains(rows, infoRow{locales.TrackInfoTagTitle(), "Spring Tide", false}) {
		t.Errorf("Track info tells %+v", rows)
	}
	s.playOpened(app.Opened{Tracks: []media.Track{o.Tracks[0], o.Tracks[1]}, Files: 1})
	if want := locales.ComputerPlaying("Long Shore"); !told(s, want, false) {
		t.Errorf("no toast says %q", want)
	}
}
