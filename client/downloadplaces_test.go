package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/downloads"
	"github.com/fzn0x/mixmusic/internal/phonefiles"
	"github.com/fzn0x/mixmusic/internal/stream"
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

// TestCardOutWords says on a phone that the SD card or USB drive of the
// downloads isn't in, with no path, for a folder other than its own, and
// that its own can't be reached, with no path either, and on a computer
// which folder can't be reached; an index that can't be read shows no
// path on a phone either (#1401, #1440).
func TestCardOutWords(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	dir := filepath.Join("storage", "1234-ABCD", "downloads")
	card := downloads.Status{HoldKind: downloads.HoldFolder, HoldArgs: []string{dir}, Chosen: true}
	own := downloads.Status{HoldKind: downloads.HoldFolder, HoldArgs: []string{dir}}
	unreadable := downloads.Status{HoldKind: downloads.HoldFolder, HoldArgs: []string{dir, "a later version"}, Chosen: true}
	onPhone = true
	if got := downloadHold(card); got != locales.DownloadsHoldCardOut() {
		t.Errorf("on a phone: %q", got)
	}
	if got := downloadHold(own); got != locales.DownloadsHoldUnreachableDevice() || strings.Contains(got, "storage") {
		t.Errorf("on a phone, its own folder: %q", got)
	}
	if got := downloadHold(unreadable); got != locales.DownloadsHoldUnreadableDevice("a later version") || strings.Contains(got, dir) {
		t.Errorf("on a phone, unreadable: %q", got)
	}
	onPhone = false
	if got := downloadHold(card); got != locales.DownloadsHoldUnreachable(dir) {
		t.Errorf("on a computer: %q", got)
	}
	if got := downloadHold(unreadable); got != locales.DownloadsHoldUnreadable(dir, "a later version") {
		t.Errorf("on a computer, unreadable: %q", got)
	}
}

// TestUnreadableIndexNoPath shows no path on a phone for an index the
// system can't read, whose error names the file (#1401, #1440).
func TestUnreadableIndexNoPath(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	dir := filepath.Join(t.TempDir(), "storage", "1234-ABCD", "Android", "data", "mixmusic", "files", "downloads")
	// A folder where the index is: reading it fails, as on a card that
	// fails, with the path in the error.
	if err := os.MkdirAll(filepath.Join(dir, "index.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	m := downloads.Open(dir, downloads.Options{Exists: true})
	defer m.Close()
	st := m.Status()
	if len(st.HoldArgs) < 2 || !strings.Contains(st.HoldArgs[1], "storage") {
		t.Fatalf("the index reads, or its error names no file: %+v", st)
	}
	onPhone = true
	if got := downloadHold(st); strings.Contains(got, "storage") || !strings.HasPrefix(got, locales.DownloadsHoldUnreadableDevice("")) {
		t.Errorf("on a phone: %q", got)
	}
	onPhone = false
	if got := downloadHold(st); !strings.Contains(got, dir) {
		t.Errorf("on a computer: %q", got)
	}
}

// TestLeaveCardOut asks before new downloads go elsewhere while the card
// the downloads are on isn't in, by the place chosen, and says where new
// ones go, as those on the card stay (#1440).
func TestLeaveCardOut(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	for _, toCard := range []bool{false, true} {
		f := &testCards{}
		other := filepath.Join(t.TempDir(), "storage", "5678-EF01", "Android", "data", "mixmusic", "files")
		if toCard {
			f.vols = []phonefiles.Volume{{ID: "5678-EF01", Name: "USB drive", Folder: other, Free: 8 << 30, Size: 16 << 30}}
		}
		out := filepath.Join(t.TempDir(), "storage", "1234-ABCD", "Android", "data", "mixmusic", "files", "downloads")
		s := newTestShellOf(t, func(o *app.Options) {
			o.Cards = f
			settings := `{"layout": "tiles", "downloadsFolder": ` + strconv.Quote(out) + `}`
			if err := os.WriteFile(filepath.Join(o.DataDir, "settings.json"), []byte(settings), 0o644); err != nil {
				t.Fatal(err)
			}
		})
		places := placesRead(t, s)
		here := slices.IndexFunc(places, func(p app.DownloadPlace) bool { return p.Here })
		if here < 0 || !places[here].Away {
			t.Fatalf("places %+v", places)
		}
		to, question, toast := places[0], locales.DownloadsLeaveCardQuestion(), locales.DownloadsNewOnDevice()
		if toCard {
			to = places[1]
			question, toast = locales.DownloadsLeaveCardForCardQuestion("USB drive"), locales.DownloadsNewOnCard("USB drive")
		}
		tt := testerOf(t, s, 390, 14000)
		show(s, tt, settingsPath("playback", ""))
		clickRole(t, s, tt, ui.RolePopUpButton, locales.DownloadSettingsPlace())
		click(t, s, tt, placeLabel(to))
		until(t, s, tt, "the question", func() bool { return tt.HasText(question) })
		click(t, s, tt, locales.DownloadsMove())
		until(t, s, tt, "the toast", func() bool { return tt.HasText(toast) })
		if got := s.svc.Downloads.Folder(); got != to.Folder {
			t.Errorf("to a card %v: the downloads are in %s", toCard, got)
		}
	}
}

// TestCacheMoveCardWent says the card went for a move of the offline cache
// an eject stopped, though it landed as the move checked the folder it
// writes to (#1440).
func TestCacheMoveCardWent(t *testing.T) {
	write := &stream.CacheWriteError{Folder: filepath.Join("storage", "1234-ABCD", "downloads", "audio"), Err: os.ErrNotExist}
	if got := cacheMoveError(fmt.Errorf("%w: %w", app.ErrCardWent, write)); got != locales.CacheMoveCardWent() {
		t.Errorf("cacheMoveError = %q", got)
	}
}

// TestDownloadsMoveCardWent says the card went for a move of the downloads
// an eject stopped, though it landed as the move checked the folder it
// writes to (#1440).
func TestDownloadsMoveCardWent(t *testing.T) {
	write := &downloads.WriteError{Folder: filepath.Join("storage", "1234-ABCD", "downloads"), Err: os.ErrNotExist}
	if got := downloadMoveError(fmt.Errorf("%w: %w", app.ErrCardWent, write)); got != locales.DownloadsMoveCardWent() {
		t.Errorf("downloadMoveError = %q", got)
	}
}
