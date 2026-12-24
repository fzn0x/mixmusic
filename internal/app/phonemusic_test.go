package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/builtin"
	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// fakeAccess is Android's permission to read the songs, which Ask gives
// as the user answers.
type fakeAccess struct {
	granted, answer bool
	asked           int
}

func (f *fakeAccess) Granted() bool { return f.granted }
func (f *fakeAccess) Ask(context.Context) (bool, error) {
	f.asked++
	f.granted = f.answer
	return f.granted, nil
}

// phoneApp is an app that reads its music as a phone does, from a folder
// holding a song, with Android's permission acc, nil for iOS; and with a
// computer's folder of another song in its settings, which a phone never
// reads.
func phoneApp(t *testing.T, acc MediaAccess) (*App, string) {
	t.Helper()
	dir := t.TempDir()
	phone, computer := filepath.Join(dir, "Music"), filepath.Join(dir, "computer")
	for _, d := range []string{phone, computer} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	flacData, err := os.ReadFile(filepath.Join("..", "..", "flac", "testdata", "stereo-16.flac"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{filepath.Join(phone, "Slow Tide.flac"), filepath.Join(computer, "Low Water.flac")} {
		if err := os.WriteFile(p, flacData, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a, err := New(Options{DataDir: filepath.Join(dir, "data"), CacheDir: filepath.Join(dir, "cache"), Builtin: builtin.FS, Version: "test",
		PhoneMusic: &PhoneMusicOptions{Dir: phone, Access: acc}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	st := a.settings.Get()
	st.LocalFiles = settings.LocalFiles{MusicFolders: []string{computer}}
	if err := a.settings.Set(st); err != nil {
		t.Fatal(err)
	}
	return a, phone
}

// titles are the titles of the tracks the index holds, in order.
func titles(l *LocalFiles) []string {
	var out []string
	for _, t := range l.Tracks() {
		out = append(out, t.Title)
	}
	slices.Sort(out)
	return out
}

// untilTitles waits for the index to hold the tracks of titles.
func untilTitles(t *testing.T, l *LocalFiles, want ...string) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !slices.Equal(titles(l), want); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the index holds %q, want %q", titles(l), want)
		}
	}
}

// TestPhoneMusicAllowed reads the phone's own folder alone (#902), and on
// Android only once the user let MixMusic read it: before, the index holds
// nothing, and Allow asks, then reads the folder.
func TestPhoneMusicAllowed(t *testing.T) {
	acc := &fakeAccess{answer: true}
	a, phone := phoneApp(t, acc)
	l := &LocalFiles{a}
	if l.PhoneFolder() != phone || l.PhoneAllowed() {
		t.Fatalf("before asking: folder %q, allowed %v", l.PhoneFolder(), l.PhoneAllowed())
	}
	a.startLocalFiles()
	time.Sleep(100 * time.Millisecond)
	if got := titles(l); len(got) != 0 {
		t.Fatalf("before the user let MixMusic read the songs, the index holds %q", got)
	}
	ok, err := l.AllowPhone(context.Background())
	if !ok || err != nil || acc.asked != 1 || !l.PhoneAllowed() {
		t.Fatalf("AllowPhone = %v, %v; asked %d", ok, err, acc.asked)
	}
	untilTitles(t, l, "Slow Tide")
}

// TestPhoneMusicDenied keeps the index empty while the user turns the
// permission down, and asks again at each Allow.
func TestPhoneMusicDenied(t *testing.T) {
	acc := &fakeAccess{}
	a, _ := phoneApp(t, acc)
	l := &LocalFiles{a}
	a.startLocalFiles()
	for range 2 {
		if ok, err := l.AllowPhone(context.Background()); ok || err != nil {
			t.Fatalf("AllowPhone, turned down = %v, %v", ok, err)
		}
	}
	time.Sleep(100 * time.Millisecond)
	if got := titles(l); len(got) != 0 || acc.asked != 2 || l.PhoneAllowed() {
		t.Errorf("turned down: the index holds %q, asked %d, allowed %v", got, acc.asked, l.PhoneAllowed())
	}
}

// TestPhoneMusicFilesApp reads the folder at once where nothing is asked,
// as on iOS, and copies the songs the user adds into it, beside one of the
// same name, then reads them.
func TestPhoneMusicFilesApp(t *testing.T) {
	a, phone := phoneApp(t, nil)
	l := &LocalFiles{a}
	a.startLocalFiles()
	untilTitles(t, l, "Slow Tide")
	if ok, err := l.AllowPhone(context.Background()); !ok || err != nil {
		t.Errorf("AllowPhone on iOS = %v, %v", ok, err)
	}
	picked := filepath.Join(t.TempDir(), "Slow Tide.flac")
	data, err := os.ReadFile(filepath.Join(phone, "Slow Tide.flac"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(picked, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if n, err := l.AddToPhone([]string{picked, filepath.Join(t.TempDir(), "gone.flac")}); n != 1 || err == nil {
		t.Errorf("AddToPhone = %d, %v; want 1 and the missing file's error", n, err)
	}
	if _, err := os.Stat(filepath.Join(phone, "Slow Tide (2).flac")); err != nil {
		t.Errorf("the song added beside one of its name: %v", err)
	}
	untilTitles(t, l, "Slow Tide", "Slow Tide (2)")
}

// TestComputerMusicFolders reads the settings' folders off phones, as
// before, and says no folder of a phone.
func TestComputerMusicFolders(t *testing.T) {
	a, _ := localApp(t)
	l := &LocalFiles{a}
	if got := a.musicFolders(a.settings.Get()); len(got) != 1 || l.PhoneFolder() != "" || !l.PhoneAllowed() {
		t.Errorf("a computer: folders %q, phone folder %q, allowed %v", got, l.PhoneFolder(), l.PhoneAllowed())
	}
}

// TestPhoneMusicDir finds the phone's folder: on Android the shared Music
// folder of the external storage, not MyGo's PathMusic, which the app's
// own HOME makes private there; on iOS the app's Documents.
func TestPhoneMusicDir(t *testing.T) {
	path := func(name mygo.PathName) (string, error) { return "/home/" + string(name), nil }
	env := map[string]string{}
	getenv := func(k string) string { return env[k] }
	for _, c := range []struct {
		goos, storage, want string
	}{
		{"android", "/sdcard", filepath.Join("/sdcard", "Music")},
		{"android", "/storage/emulated/10", filepath.Join("/storage/emulated/10", "Music")},
		{"android", "", filepath.Join("/sdcard", "Music")},
		{"ios", "/sdcard", "/home/documents"},
	} {
		env["EXTERNAL_STORAGE"] = c.storage
		if got, err := phoneMusicDirOn(c.goos, getenv, path); got != c.want || err != nil {
			t.Errorf("%s with %q: %q, %v; want %q", c.goos, c.storage, got, err, c.want)
		}
	}
}

// TestPhoneMusicSharedStorage reads the songs of the other folders of
// Android's shared storage, as Download, with those of Music (#1238), and
// passes over the folders of the apps' data, of photos and hidden ones,
// and over those the user leaves out, until they take them back (#1585).
func TestPhoneMusicSharedStorage(t *testing.T) {
	root := t.TempDir()
	data, err := os.ReadFile(filepath.Join("..", "..", "flac", "testdata", "stereo-16.flac"))
	if err != nil {
		t.Fatal(err)
	}
	for name, song := range map[string]string{
		"Music":         "Slow Tide.flac",
		"Download":      "Low Water.flac",
		"Notifications": "Bell.flac",
		"Android":       "Data.flac",
		"DCIM":          "Camera.flac",
		".thumbnails":   "Hidden.flac",
	} {
		dir := filepath.Join(root, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, song), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a, err := New(Options{DataDir: filepath.Join(root, "data"), CacheDir: filepath.Join(root, "cache"), Builtin: builtin.FS, Version: "test",
		PhoneMusic: &PhoneMusicOptions{Dir: filepath.Join(root, "Music"), Storage: root}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	l := &LocalFiles{a}
	if got := l.PhoneFolders(); len(got) != 4 || got[0] != filepath.Join(root, "Music") {
		t.Errorf("PhoneFolders = %q, want Music first, then Download, Notifications and data", got)
	}
	a.startLocalFiles()
	untilTitles(t, l, "Bell", "Low Water", "Slow Tide")
	s := a.settings.Get()
	s.LeftOutFolders = []string{filepath.Join(root, "Notifications")}
	a.followLocalFiles(s)
	untilTitles(t, l, "Low Water", "Slow Tide")
	// It isn't read any more, not only hidden.
	bells := filepath.Join(root, "Notifications")
	read := func() bool {
		st := l.Status()
		return st.Scanning || slices.ContainsFunc(st.Folders, func(f localfiles.Folder) bool { return f.Path == bells })
	}
	for deadline := time.Now().Add(10 * time.Second); read(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the folder left out is still read: %+v", l.Status().Folders)
		}
	}
	if got := l.PhoneFolders(); len(got) != 4 {
		t.Errorf("PhoneFolders = %q without the one left out, which the user can't take back", got)
	}
	s.LeftOutFolders = nil
	a.followLocalFiles(s)
	untilTitles(t, l, "Bell", "Low Water", "Slow Tide")
}

// TestSharedStorage finds the shared storage on Android alone.
func TestSharedStorage(t *testing.T) {
	env := map[string]string{}
	getenv := func(k string) string { return env[k] }
	if got := sharedStorage("android", getenv); got != "/sdcard" {
		t.Errorf("android = %q", got)
	}
	env["EXTERNAL_STORAGE"] = "/storage/emulated/0"
	if got := sharedStorage("android", getenv); got != "/storage/emulated/0" {
		t.Errorf("android with EXTERNAL_STORAGE = %q", got)
	}
	if got := sharedStorage("ios", getenv); got != "" {
		t.Errorf("ios = %q", got)
	}
}
