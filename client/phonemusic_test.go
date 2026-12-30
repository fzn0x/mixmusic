package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

// phoneAccess is Android's permission to read the songs, which Ask gives
// as the user answers.
type phoneAccess struct {
	mu              sync.Mutex
	granted, answer bool
}

func (f *phoneAccess) Granted() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.granted
}

func (f *phoneAccess) Ask(context.Context) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.granted = f.answer
	return f.granted, nil
}

// phoneMusicShell is a phone's window whose folder of music holds a song,
// with Android's permission acc, or none, as on iOS, for a nil acc.
func phoneMusicShell(t *testing.T, acc app.MediaAccess) (*shell, *ui.Tester, string) {
	t.Helper()
	was := onPhone
	onPhone = true
	t.Cleanup(func() { onPhone = was })
	dir := filepath.Join(t.TempDir(), "Music")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join("..", "flac", "testdata", "stereo-16.flac"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Slow Tide.flac"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	s := newTestShellOf(t, func(o *app.Options) { o.PhoneMusic = &app.PhoneMusicOptions{Dir: dir, Access: acc} })
	tt := testerOf(t, s, 390, 844)
	show(s, tt, "/library/computer")
	return s, tt, dir
}

// untilText advances the window until it shows text.
func untilText(t *testing.T, s *shell, tt *ui.Tester, text string) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !tt.HasText(text); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("no %q: %q", text, tt.Texts())
		}
		drain(s)
		tt.Frame()
	}
}

// TestPhoneMusicAllow shows Library › On this device of an Android phone
// that hasn't let MixMusic read its songs (#902): what Allow does, which
// asks, then shows the song of its Music folder.
func TestPhoneMusicAllow(t *testing.T) {
	s, tt, _ := phoneMusicShell(t, &phoneAccess{answer: true})
	for _, want := range []string{s.lk.words(locales.LibraryOnThisDevice()), s.lk.words(locales.PhoneMusicEmptyTitle()), locales.PhoneMusicAllowText()} {
		if !tt.HasText(want) {
			t.Errorf("no %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText(locales.ComputerSettingsAddFolder()) {
		t.Error("a phone offers to add a folder")
	}
	if tt.HasText(s.lk.words(locales.LibraryOnThisComputer())) {
		t.Error("a phone's library says on this computer")
	}
	click(t, s, tt, locales.PhoneMusicAllow())
	untilText(t, s, tt, "Slow Tide")
}

// TestPhoneMusicTurnedDown says where to allow it once the user turned the
// permission down.
func TestPhoneMusicTurnedDown(t *testing.T) {
	s, tt, _ := phoneMusicShell(t, &phoneAccess{})
	click(t, s, tt, locales.PhoneMusicAllow())
	untilText(t, s, tt, locales.PhoneMusicDenied())
}

// TestPhoneMusicFilesApp shows, as on iPhone and iPad, the song of
// MixMusic's folder at once, and Settings › Playback shows that folder,
// with Add songs, and no way to add or remove a folder.
func TestPhoneMusicFilesApp(t *testing.T) {
	defer func(was bool) { phoneFilesApp = was }(phoneFilesApp)
	phoneFilesApp = true
	s, tt, dir := phoneMusicShell(t, nil)
	// As MixMusic reads its folders as it starts, which test windows don't.
	// The song shows before the scan ends, as it saves the index, and while
	// it runs, Settings › Playback tells of it in place of the folder's text.
	waitScanned(t, s)
	untilText(t, s, tt, "Slow Tide")
	show(s, tt, "/settings/playback")
	reveal(tt, s.lk.words(locales.PhoneMusicSettingsGroup()))
	for _, want := range []string{s.lk.words(locales.PhoneMusicSettingsGroup()), locales.PhoneMusicFilesText(), dir, locales.PhoneMusicAddSongs()} {
		if _, ok := tt.Find(want); !ok {
			t.Errorf("Settings › Playback shows no %q", want)
		}
	}
	for _, gone := range []string{locales.ComputerSettingsAddFolder(), locales.ComputerSettingsRemove()} {
		if _, ok := tt.Find(gone); ok {
			t.Errorf("Settings › Playback shows %q on a phone", gone)
		}
	}
	if _, ok := tt.AccessByRole(ui.RoleSwitch, dir); ok {
		t.Error("the phone's one folder has a switch")
	}
}

// TestPhoneMusicLeavesFoldersOut leaves a folder of an Android phone's
// storage out of the library with its switch in Settings › Playback, as
// Recordings, whose calls are no music, and takes it back (#1585).
func TestPhoneMusicLeavesFoldersOut(t *testing.T) {
	was := onPhone
	onPhone = true
	t.Cleanup(func() { onPhone = was })
	root := t.TempDir()
	data, err := os.ReadFile(filepath.Join("..", "flac", "testdata", "stereo-16.flac"))
	if err != nil {
		t.Fatal(err)
	}
	for dir, song := range map[string]string{"Music": "Slow Tide", "Recordings": "Call with the shop"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, dir, song+".flac"), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s := newTestShellOf(t, func(o *app.Options) {
		o.PhoneMusic = &app.PhoneMusicOptions{Dir: filepath.Join(root, "Music"), Storage: root, Access: &phoneAccess{granted: true}}
	})
	tt := testerOf(t, s, 390, 844)
	s.svc.LocalFiles.Rescan()
	show(s, tt, "/library/computer")
	untilText(t, s, tt, "Call with the shop")

	recordings := filepath.Join(root, "Recordings")
	turn := func() {
		t.Helper()
		show(s, tt, "/settings/playback")
		reveal(tt, recordings)
		clickRole(t, s, tt, ui.RoleSwitch, recordings)
	}
	turn()
	untilText(t, s, tt, locales.PhoneMusicLeftOut())
	if got := s.svc.Preferences.Get().LeftOutFolders; len(got) != 1 || got[0] != recordings {
		t.Errorf("the settings leave out %q", got)
	}
	show(s, tt, "/library/computer")
	untilText(t, s, tt, "Slow Tide")
	if tt.HasText("Call with the shop") {
		t.Error("the library shows a song of the folder left out")
	}
	// With no song left, the library names the folders left out.
	music := filepath.Join(root, "Music")
	show(s, tt, "/settings/playback")
	reveal(tt, music)
	clickRole(t, s, tt, ui.RoleSwitch, music)
	show(s, tt, "/library/computer")
	untilText(t, s, tt, s.lk.words(locales.PhoneMusicEmptyTitle()))
	for _, folder := range []string{music, recordings} {
		if !strings.Contains(strings.Join(tt.Texts(), "\n"), locales.ComputerLeftOutTitle(folder)) {
			t.Errorf("the empty library doesn't say %q is left out: %q", folder, tt.Texts())
		}
	}
	show(s, tt, "/settings/playback")
	reveal(tt, music)
	clickRole(t, s, tt, ui.RoleSwitch, music)
	turn()
	if got := s.svc.Preferences.Get().LeftOutFolders; len(got) != 0 {
		t.Errorf("the settings still leave out %q", got)
	}
	show(s, tt, "/library/computer")
	untilText(t, s, tt, "Call with the shop")
}

// TestPhoneMusicSkipped tells, in Settings › Playback › Music on this
// device, of the file in the phone's folder that MixMusic can't play, as
// a computer's folder does, beside its tracks (#1107): a file of no track
// is no longer passed over without a word.
func TestPhoneMusicSkipped(t *testing.T) {
	s, tt, dir := phoneMusicShell(t, &phoneAccess{granted: true})
	if err := os.WriteFile(filepath.Join(dir, "Voice note.mp3"), []byte("a shopping list, not a song"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.svc.LocalFiles.Rescan()
	untilText(t, s, tt, "Slow Tide")
	show(s, tt, "/settings/playback")
	reveal(tt, dir)
	if want := locales.ComputerSettingsTracksSkipped(1, 1); !tt.HasText(want) {
		t.Errorf("Settings › Playback shows no %q: %q", want, tt.Texts())
	}
}
