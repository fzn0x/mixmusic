package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/tags"
)

// exportTracks are the made-up tracks the downloads of these tests hold.
var exportTracks = []media.Track{
	testTrack("yt:expaaaaaaaa", "Lighthouse Keeper", "Ola Brine", "Harbour Lights", media.SourceYouTube),
	testTrack("yt:expbbbbbbbb", "Gulls at Dawn", "Ola Brine", "Harbour Lights", media.SourceYouTube),
}

// exportShell is a shell whose downloads hold exportTracks, which exports
// to a folder of the test's, with the album's page made up, and shows the
// files in a folder as shown records them.
func exportShell(t *testing.T) (s *shell, tt *ui.Tester, dir string, shown *[]string) {
	t.Helper()
	s, _ = newKeptShell(t, exportTracks...)
	dir = t.TempDir()
	shown = new([]string)
	saved, savedAlbum, savedShow := chooseExportFolder, exportAlbum, showInFolder
	t.Cleanup(func() { chooseExportFolder, exportAlbum, showInFolder = saved, savedAlbum, savedShow })
	chooseExportFolder = func(*shell) (string, error) { return dir, nil }
	exportAlbum = func(_ *shell, _ context.Context, id string) (media.Album, error) {
		return media.Album{ID: id, Year: "2019", Artists: []media.Ref{{Name: "Ola Brine"}}, Tracks: exportTracks}, nil
	}
	showInFolder = func(path string) { *shown = append(*shown, path) }
	tt = testerOf(t, s, 1280, 1400)
	show(s, tt, "/library/downloads")
	until(t, s, tt, "the downloads", func() bool { return tt.HasText(exportTracks[1].Title) })
	return s, tt, dir, shown
}

// exportedFiles are the names of the files in dir.
func exportedFiles(dir string) []string {
	entries, _ := os.ReadDir(dir)
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

// TestExportFromMenu exports a download from its menu: a copy named
// "Artist - Title", of its tags and what its album's page tells, and a
// toast whose show shows it.
func TestExportFromMenu(t *testing.T) {
	s, tt, dir, shown := exportShell(t)
	if err := tt.RightClick(exportTracks[1].Title); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Export…"); err != nil {
		t.Fatalf("%v: the menu holds %q", err, tt.Menu())
	}
	msg := "Exported " + exportTracks[1].Title + " to " + dir
	until(t, s, tt, "the export", func() bool { return tt.HasText(msg) })
	want := filepath.Join(dir, "Ola Brine - Gulls at Dawn.opus")
	if got := exportedFiles(dir); !slices.Equal(got, []string{filepath.Base(want)}) {
		t.Fatalf("the folder holds %q", got)
	}
	f, err := os.Open(want)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	tg, err := tags.Read(f)
	if err != nil {
		t.Fatal(err)
	}
	if tg.Title != "Gulls at Dawn" || !slices.Equal(tg.Artists, []string{"Ola Brine"}) || tg.Album != "Harbour Lights" ||
		tg.Year != 2019 || tg.Track != 2 {
		t.Errorf("the copy reads back as %+v", tg)
	}
	click(t, s, tt, "show")
	if !slices.Equal(*shown, []string{want}) {
		t.Errorf("show showed %q", *shown)
	}
}

// TestExportFromBar exports the tracks selected from the bar's Export.
func TestExportFromBar(t *testing.T) {
	s, tt, dir, _ := exportShell(t)
	for _, tr := range exportTracks {
		if err := clickWith(tt, ui.Cmd, tr.Title); err != nil {
			t.Fatal(err)
		}
		drain(s)
		tt.Frame()
	}
	click(t, s, tt, "Export the selected tracks")
	until(t, s, tt, "the export", func() bool { return tt.HasText("Exported 2 tracks to " + dir) })
	got := exportedFiles(dir)
	slices.Sort(got)
	if want := []string{"Ola Brine - Gulls at Dawn.opus", "Ola Brine - Lighthouse Keeper.opus"}; !slices.Equal(got, want) {
		t.Errorf("the folder holds %q, want %q", got, want)
	}
}

// TestExportCountInSpanish tells a computer's export of two tracks in
// words that agree with the count, in Spanish "Exportando 2 pistas a …"
// and "2 pistas exportadas a …", not the messages for a track's title,
// "2 pistas exportado a …" (#1384).
func TestExportCountInSpanish(t *testing.T) {
	s, tt, dir, _ := exportShell(t)
	was := i18n.Locale()
	i18n.SetLocaleFunc(func() string { return "es" })
	t.Cleanup(func() { i18n.SetLocaleFunc(func() string { return was }) })

	s.exportTo(exportTracks, dir, "")
	if got, want := s.keyedToasts[len(s.keyedToasts)-1].Title, "Exportando 2 pistas a "+dir+"…"; got != want {
		t.Errorf("the export starts with %q, want %q", got, want)
	}
	until(t, s, tt, "the export", func() bool { return tt.HasText("2 pistas exportadas a " + dir) })
	if tt.HasText("2 pistas exportado ") {
		t.Error("the toast says 2 pistas exportado")
	}

	// In Czech the start differs too: the title's message reads
	// "Exportování 2 skladby do …".
	i18n.SetLocaleFunc(func() string { return "cs" })
	again := t.TempDir()
	s.exportTo(exportTracks, again, "")
	if got, want := s.keyedToasts[len(s.keyedToasts)-1].Title, "Exportují se 2 skladby do "+again+"…"; got != want {
		t.Errorf("the export starts with %q, want %q", got, want)
	}
	until(t, s, tt, "the export in Czech", func() bool { return tt.HasText("Exportovány 2 skladby do " + again) })
}

// TestExportOnlyKept offers Export… only of a track downloaded or on this
// computer, and an export the user didn't choose a folder for, or whose
// folder can't be chosen, writes nothing.
func TestExportOnlyKept(t *testing.T) {
	s, tt, dir, _ := exportShell(t)
	other := testTrack("yt:expcccccccc", "Tin Roof Rain", "Tam Reed", "Rooftops", media.SourceYouTube)
	s.loads["album:al-roof"] = &loaded[media.Album]{done: true, value: media.Album{ID: "al-roof", Title: "Rooftops",
		Source: media.SourceYouTube, Tracks: []media.Track{other}}}
	show(s, tt, "/album/al-roof")
	until(t, s, tt, "the album", func() bool { return tt.HasText(other.Title) })
	if err := tt.RightClick(other.Title); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(tt.Menu(), "Export…") {
		t.Errorf("a track not downloaded has Export…: %q", tt.Menu())
	}
	tt.CloseMenu()
	s.exportTracks([]media.Track{other})
	tt.Frame()
	if !tt.HasText("Only tracks downloaded or on this computer export") {
		t.Errorf("the window shows %q", tt.Texts())
	}

	chooseExportFolder = func(*shell) (string, error) { return "", nil }
	s.exportTracks(exportTracks)
	chooseExportFolder = func(*shell) (string, error) { return "", errors.New("the dialog couldn't open") }
	s.exportTracks(exportTracks)
	until(t, s, tt, "the dialog's failure", func() bool { return tt.HasText("the dialog couldn't open") })
	if got := exportedFiles(dir); len(got) != 0 {
		t.Errorf("the folder holds %q", got)
	}
}

// TestPhoneExportToThePicker exports on a phone (#1286): no folder is
// asked for, as MyGo's folder dialog gives Android a tree no file can be
// copied to; each file goes to the system's save picker under its export
// name, from a temporary folder that goes as the picker answers. Canceling
// a picker leaves the others unasked.
func TestPhoneExportToThePicker(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s, tt, _, _ := exportShell(t)
	chooseExportFolder = func(*shell) (string, error) {
		t.Error("the folder dialog is asked on a phone")
		return "", nil
	}
	// The picker is asked beside the main thread: mu guards what it was
	// asked, which the test reads as it goes.
	var (
		mu           sync.Mutex
		names, temps []string
		cancelAt     int
	)
	asked := func() ([]string, []string) {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(names), slices.Clone(temps)
	}
	defer func(was func(string, string) (string, error)) { saveCopy = was }(saveCopy)
	saveCopy = func(path, name string) (string, error) {
		if _, err := os.Stat(path); err != nil {
			t.Error(err)
		}
		mu.Lock()
		defer mu.Unlock()
		names, temps = append(names, name), append(temps, path)
		if len(names) == cancelAt {
			return "", nil
		}
		return "/saved/" + name, nil
	}

	s.exportTracks(exportTracks)
	until(t, s, tt, "the export", func() bool { return tt.HasText("Saved 2 tracks") })
	want := []string{"Ola Brine - Lighthouse Keeper.opus", "Ola Brine - Gulls at Dawn.opus"}
	gotNames, gotTemps := asked()
	if !slices.Equal(gotNames, want) {
		t.Fatalf("the picker was asked for %q, want %q", gotNames, want)
	}
	for _, p := range gotTemps {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("%s stays", p)
		}
	}

	mu.Lock()
	names, temps, cancelAt = nil, nil, 1
	mu.Unlock()
	s.exportTracks(exportTracks)
	until(t, s, tt, "the picker", func() bool { n, _ := asked(); return len(n) > 0 })
	// Nothing tells that no picker comes after the cancel: a picker asked
	// again would come within this wait, as the second did above.
	time.Sleep(300 * time.Millisecond)
	if got, _ := asked(); !slices.Equal(got, want[:1]) {
		t.Errorf("after a cancel the picker was asked for %q", got)
	}
}

// TestPhoneExportSavedCount tells how many tracks a phone's export saved
// in words that agree with the count, in Spanish "2 pistas guardadas", not
// the backup's message for a file's name, "2 pistas guardado" (#1381). One
// saved of two, as the user canceled the second picker, counts one; an
// export of a single track names it, as before.
func TestPhoneExportSavedCount(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s, tt, _, _ := exportShell(t)
	var (
		mu       sync.Mutex
		calls    int
		cancelAt int
	)
	defer func(was func(string, string) (string, error)) { saveCopy = was }(saveCopy)
	saveCopy = func(path, name string) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		if calls++; calls == cancelAt {
			return "", nil
		}
		return "/saved/" + name, nil
	}
	was := i18n.Locale()
	i18n.SetLocaleFunc(func() string { return "es" })
	t.Cleanup(func() { i18n.SetLocaleFunc(func() string { return was }) })

	for _, c := range []struct {
		name   string
		tracks []media.Track
		cancel int
		want   string
	}{
		{"both saved", exportTracks, 0, "2 pistas guardadas"},
		{"the second canceled", exportTracks, 2, "1 pista guardada"},
		{"a single track", exportTracks[:1], 0, exportTracks[0].Title + " guardado"},
	} {
		mu.Lock()
		calls, cancelAt = 0, c.cancel
		mu.Unlock()
		s.exportTracks(c.tracks)
		until(t, s, tt, c.name, func() bool { return tt.HasText(c.want) })
	}
	if tt.HasText("2 pistas guardado") {
		t.Error("the notice says 2 pistas guardado")
	}
}
