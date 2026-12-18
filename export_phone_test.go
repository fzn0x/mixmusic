package main

import (
	"context"
	"errors"
	"os"
	"slices"
	"sync"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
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

// TestPhoneExportStopAsksNoPicker stops a phone's export from its toast
// while a track is being copied, the only time its stop can be tapped, as
// a picker covers the app: no picker comes after it, for that track or
// the next, and the notice counts none saved (#1379).
func TestPhoneExportStopAsksNoPicker(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s, tt, _, _ := exportShell(t)
	// The first track's album page waits for the test, as a slow network
	// would, while its copy is made.
	gate := make(chan struct{})
	var once sync.Once
	exportAlbum = func(_ *shell, _ context.Context, id string) (media.Album, error) {
		once.Do(func() { <-gate })
		return media.Album{ID: id, Year: "2019", Artists: []media.Ref{{Name: "Ola Brine"}}, Tracks: exportTracks}, nil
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
	until(t, s, tt, "the toast", func() bool { return tt.HasText("Exporting 1 of 2") })
	click(t, s, tt, "stop")
	close(gate)
	until(t, s, tt, "the export's end", func() bool { return !s.phoneExport })
	mu.Lock()
	defer mu.Unlock()
	if len(names) > 0 {
		t.Errorf("after stop the picker was asked for %q", names)
	}
	if tt.HasText("Saved 1 track") {
		t.Error("the track stopped counts as saved")
	}
}

// TestHandToPicker hands a copy to the picker, then its .lrc file; a
// cancel of either ends the export, the song saved or not, as does a stop
// before either; a .lrc that can't be saved leaves its song saved (#1379).
func TestHandToPicker(t *testing.T) {
	var (
		asked    []string
		cancelAt int
		failAt   int
	)
	defer func(was func(string, string) (string, error)) { saveCopy = was }(saveCopy)
	saveCopy = func(path, name string) (string, error) {
		asked = append(asked, name)
		switch len(asked) {
		case cancelAt:
			return "", nil
		case failAt:
			return "", errors.New("no room")
		}
		return "/saved/" + name, nil
	}
	song, lrc := "/tmp/x/Ola Brine - Gulls at Dawn.opus", "/tmp/x/Ola Brine - Gulls at Dawn.lrc"
	for _, c := range []struct {
		name               string
		lrcs               []string
		cancel, fail, stop int // the call it comes at, 0 for none
		saved, ended       bool
		asked              int
	}{
		{name: "song then lrc", lrcs: []string{lrc}, saved: true, asked: 2},
		{name: "no lrc", saved: true, asked: 1},
		{name: "song canceled", lrcs: []string{lrc}, cancel: 1, ended: true, asked: 1},
		{name: "lrc canceled", lrcs: []string{lrc}, cancel: 2, saved: true, ended: true, asked: 2},
		{name: "lrc failed", lrcs: []string{lrc}, fail: 2, saved: true, asked: 2},
		{name: "stopped before the song", lrcs: []string{lrc}, stop: 1, ended: true, asked: 0},
		{name: "stopped before the lrc", lrcs: []string{lrc}, stop: 2, saved: true, ended: true, asked: 1},
	} {
		asked, cancelAt, failAt = nil, c.cancel, c.fail
		checks := 0
		stopped := func() bool { checks++; return checks == c.stop }
		saved, ended, err := handToPicker(media.Track{ID: "yt:x"}, song, c.lrcs, stopped)
		if err != nil || saved != c.saved || ended != c.ended || len(asked) != c.asked {
			t.Errorf("%s: saved %v, ended %v, %v, asked %q; want saved %v, ended %v, %d asked", c.name, saved, ended, err, asked, c.saved, c.ended, c.asked)
		}
	}
}
