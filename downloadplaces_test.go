package main

import (
	"io"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/downloads"
	"github.com/fzn0x/mixmusic/internal/phonefiles"
	"github.com/fzn0x/mixmusic/locales"
)

// testCards is an Android phone's removable storage, with the volumes the
// test puts in.
type testCards struct {
	mu   sync.Mutex
	vols []phonefiles.Volume
}

func (f *testCards) Volumes() ([]phonefiles.Volume, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.vols), nil
}

func (f *testCards) Free(string) (int64, error) { return 3 << 30, nil }

func (f *testCards) OnChange(func(root string, mounted bool)) io.Closer { return io.NopCloser(nil) }

// cardShell is a phone's window whose phone has an SD card in, or none.
func cardShell(t *testing.T, card bool) (*shell, *testCards, string) {
	t.Helper()
	f := &testCards{}
	folder := filepath.Join(t.TempDir(), "storage", "1234-ABCD", "Android", "data", "mixmusic", "files")
	if card {
		f.vols = []phonefiles.Volume{{ID: "1234-ABCD", Name: "SanDisk SD card", Folder: folder, Free: 8 << 30, Size: 16 << 30}}
	}
	s := newTestShellOf(t, func(o *app.Options) { o.Cards = f })
	return s, f, folder
}

// placesRead waits for the cards to be read, as a window does once Watch
// tells it.
func placesRead(t *testing.T, s *shell) []app.DownloadPlace {
	t.Helper()
	tt := testerOf(t, s, 390, 14000)
	var places []app.DownloadPlace
	until(t, s, tt, "the cards read", func() bool {
		places = s.svc.Downloads.Places()
		return places != nil
	})
	return places
}

// TestDownloadPlaceRow offers a phone with an SD card in to keep the
// downloads on it or on itself, each with its room and no path, moves
// them there and back, and offers nothing without a card (#1440).
func TestDownloadPlaceRow(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s, _, folder := cardShell(t, true)
	places := placesRead(t, s)
	if len(places) != 2 {
		t.Fatalf("places %+v", places)
	}
	device, card := placeLabel(places[0]), placeLabel(places[1])
	if device != locales.DownloadSettingsPlaceFree(locales.DownloadSettingsPlaceDevice(), byteSize(3<<30)) ||
		card != locales.DownloadSettingsPlaceFree("SanDisk SD card", byteSize(8<<30)) {
		t.Errorf("labels %q, %q", device, card)
	}
	tt := testerOf(t, s, 390, 14000)
	show(s, tt, settingsPath("playback", ""))
	if !tt.HasText(locales.DownloadSettingsPlace()) || !tt.HasText(locales.DownloadSettingsPlaceDesc()) {
		t.Fatalf("no place row: %q", tt.Texts())
	}
	if anyContains(tt.Texts(), folder) {
		t.Errorf("a phone shows the card's path: %q", tt.Texts())
	}

	clickRole(t, s, tt, ui.RolePopUpButton, locales.DownloadSettingsPlace())
	click(t, s, tt, card)
	until(t, s, tt, "the downloads on the card", func() bool {
		return s.svc.Preferences.Get().DownloadsFolder == filepath.Join(folder, "downloads")
	})
	if s.svc.Downloads.Folder() != filepath.Join(folder, "downloads") {
		t.Errorf("the downloads are in %s", s.svc.Downloads.Folder())
	}
	until(t, s, tt, "the toast of the move", func() bool { return tt.HasText(locales.DownloadsMovedToCard("SanDisk SD card")) })

	clickRole(t, s, tt, ui.RolePopUpButton, locales.DownloadSettingsPlace())
	click(t, s, tt, device)
	until(t, s, tt, "the downloads back on the phone", func() bool {
		return s.svc.Preferences.Get().DownloadsFolder == "" && s.svc.Downloads.Folder() == s.svc.Downloads.Default()
	})
}

// TestNoDownloadPlaceRow offers no place where there's only one: a phone
// with no card, and a computer, whose downloads take any folder.
func TestNoDownloadPlaceRow(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{true, false} {
		onPhone = phone
		var s *shell
		if phone {
			s, _, _ = cardShell(t, false)
		} else {
			s = newTestShell(t)
		}
		s.svc.Downloads.Places()
		texts := paneTexts(t, s, settingsPath("playback", ""))
		if slices.Contains(texts, locales.DownloadSettingsPlace()) {
			t.Errorf("on a phone %v, a place row without a card: %q", phone, texts)
		}
	}
}

// TestCardOutWords says on a phone that the SD card of the downloads isn't
// in, with no path, and on a computer which folder can't be reached.
func TestCardOutWords(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	dir := filepath.Join("storage", "1234-ABCD", "downloads")
	st := downloads.Status{HoldKind: downloads.HoldFolder, HoldArgs: []string{dir}}
	onPhone = true
	if got := downloadHold(st); got != locales.DownloadsHoldCardOut() || strings.Contains(got, dir) {
		t.Errorf("on a phone: %q", got)
	}
	onPhone = false
	if got := downloadHold(st); got != locales.DownloadsHoldUnreachable(dir) {
		t.Errorf("on a computer: %q", got)
	}
}
