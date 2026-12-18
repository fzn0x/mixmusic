package main

import (
	"os"
	"slices"
	"sync"
	"testing"

	"github.com/fzn0x/mixmusic/internal/settings"
)

// TestPhoneExportNamesAsOneFolder hands the picker each copy named as one
// folder names it, "Artist - Title", while Export layout asks for folders
// by artist and album, which a phone's picker can't make: their name
// alone, "01 - Title", would leave the artist out (#1379).
func TestPhoneExportNamesAsOneFolder(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s, tt, _, _ := exportShell(t)
	if _, err := s.svc.Preferences.Update(func(st *settings.Settings) { st.ExportLayout = settings.ExportByAlbum }); err != nil {
		t.Fatal(err)
	}
	var (
		mu    sync.Mutex
		names []string
	)
	defer func(was func(string, string) (string, error)) { saveCopy = was }(saveCopy)
	saveCopy = func(path, name string) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		names = append(names, name)
		return "/saved/" + name, nil
	}
	s.exportTracks(exportTracks)
	until(t, s, tt, "the export", func() bool { return tt.HasText("Saved 2 tracks") })
	mu.Lock()
	defer mu.Unlock()
	if want := []string{"Ola Brine - Lighthouse Keeper.opus", "Ola Brine - Gulls at Dawn.opus"}; !slices.Equal(names, want) {
		t.Errorf("the picker was asked for %q, want %q", names, want)
	}
}

// TestPhoneExportOnceAtATime tells how far a phone's export is, in a toast,
// while a picker waits for the user, and does nothing on Export while one
// runs: a second tap would have each picker asked twice. The toast goes
// as the export ends (#1379).
func TestPhoneExportOnceAtATime(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s, tt, _, _ := exportShell(t)
	var (
		mu    sync.Mutex
		names []string
	)
	asked := func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(names)
	}
	answer := make(chan struct{})
	defer func(was func(string, string) (string, error)) { saveCopy = was }(saveCopy)
	saveCopy = func(path, name string) (string, error) {
		if _, err := os.Stat(path); err != nil {
			t.Error(err)
		}
		mu.Lock()
		names = append(names, name)
		mu.Unlock()
		<-answer
		return "/saved/" + name, nil
	}

	s.exportTracks(exportTracks)
	until(t, s, tt, "the first picker", func() bool { return len(asked()) == 1 })
	until(t, s, tt, "the toast of its progress", func() bool { return tt.HasText("Exporting 1 of 2") })
	s.exportTracks(exportTracks) // a second tap, while the first runs
	answer <- struct{}{}
	until(t, s, tt, "the second picker", func() bool { return len(asked()) == 2 })
	until(t, s, tt, "the toast of its progress", func() bool { return tt.HasText("Exporting 2 of 2") })
	answer <- struct{}{}
	until(t, s, tt, "the export's end", func() bool { return tt.HasText("Saved 2 tracks") && !tt.HasText("Exporting 2 of 2") })
	if s.phoneExport {
		t.Error("the export still counts as running once it ended")
	}

	// A picker the second tap asked for would be asked by now, as the
	// export's end came after it: the export ran once.
	if got, want := asked(), []string{"Ola Brine - Lighthouse Keeper.opus", "Ola Brine - Gulls at Dawn.opus"}; !slices.Equal(got, want) {
		t.Errorf("the picker was asked for %q, want %q", got, want)
	}
}
