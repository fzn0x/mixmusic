package app

// The music on a phone (#902). A phone has folders of music, which the
// user doesn't choose: on Android, the shared Music folder, which other
// apps and a computer over USB fill, and the other folders of the shared
// storage, as Download (#1238), which MixMusic reads once the
// user lets it (internal/phonemedia); on iPhone and iPad, MixMusic's own
// folder, which the Files app shows under On My iPhone › MixMusic and
// opens in place, and where Add songs copies the songs the user picks.
// The index scans it as a computer's folders, and Android's inotify
// watches it, as Linux's does.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/phonemedia"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// MediaAccess is Android's permission to read the songs on the phone.
type MediaAccess interface {
	Granted() bool
	Ask(ctx context.Context) (bool, error)
}

// PhoneMusicOptions stand in, in tests, for a phone's folder of music and
// Android's permission to read it.
type PhoneMusicOptions struct {
	// Dir is the folder.
	Dir string
	// Access is Android's permission: nil reads the folder as iOS does,
	// asking nothing.
	Access MediaAccess
	// Storage is the shared storage whose other folders are read too, as
	// Android's /sdcard: "" reads Dir alone.
	Storage string
}

// phoneMusicDir is the phone's folder of music here (phoneMusicDirOn).
func phoneMusicDir() (string, error) {
	return phoneMusicDirOn(runtime.GOOS, os.Getenv, mygo.App.Path)
}

// phoneMusicDirOn is the phone's folder of music on the system goos:
// Android's shared Music folder, or the app's Documents, which the Files
// app shows. MyGo's HOME on Android is the app's own files, so its
// PathMusic there is the app's, out of the user's reach: the shared one is
// in the external storage, which Android names in EXTERNAL_STORAGE,
// /sdcard for the user of the app.
func phoneMusicDirOn(goos string, getenv func(string) string, path func(mygo.PathName) (string, error)) (string, error) {
	switch goos {
	case "android":
		root := getenv("EXTERNAL_STORAGE")
		if root == "" {
			root = "/sdcard"
		}
		return filepath.Join(root, "Music"), nil
	case "ios":
		return path(mygo.PathDocuments)
	}
	return path(mygo.PathMusic)
}

// sharedStorage is the root of the shared storage on Android, whose
// folders hold the songs other apps and the user put there: Download, the
// recordings, a chat app's folder, not only Music (#1238).
func sharedStorage(goos string, getenv func(string) string) string {
	if goos != "android" {
		return ""
	}
	if root := getenv("EXTERNAL_STORAGE"); root != "" {
		return root
	}
	return "/sdcard"
}

// notMusicFolders are the folders of the shared storage that hold no songs
// of the user's: Android's own for the apps' data, which it lets no other
// app read, and those of photos, which the scan would walk for nothing.
var notMusicFolders = []string{"Android", "DCIM", "Pictures"}

// sharedFolders are the folders to read in the shared storage root: music
// first, as the folder the phone's songs are added to, then every other
// folder in it but hidden ones and notMusicFolders. A folder that comes
// later is read at the next scan.
func sharedFolders(root, music string) []string {
	out := []string{music}
	entries, err := os.ReadDir(root)
	if err != nil {
		return out
	}
	for _, e := range entries {
		name := e.Name()
		dir := filepath.Join(root, name)
		if !e.IsDir() || strings.HasPrefix(name, ".") || slices.ContainsFunc(notMusicFolders, func(n string) bool { return strings.EqualFold(n, name) }) || filepath.Clean(dir) == filepath.Clean(music) {
			continue
		}
		out = append(out, dir)
	}
	return out
}

// phoneMedia is what the app keeps of the phone's music: the permission,
// made at its first use, as the module can't load while Go starts.
type phoneMedia struct {
	once   sync.Once
	access MediaAccess
}

// readsPhone reports whether the app reads its music as a phone does: on
// a phone or a tablet, or in tests that stand in for one.
func (a *App) readsPhone() bool { return onPhone || a.opts.PhoneMusic != nil }

// mediaAccess is the permission to read the phone's songs, nil where none
// is needed or it can't be made.
func (a *App) mediaAccess() MediaAccess {
	if o := a.opts.PhoneMusic; o != nil {
		return o.Access
	}
	m := &a.phoneMedia
	m.once.Do(func() {
		if runtime.GOOS != "android" {
			return
		}
		acc, err := phonemedia.NewAccess()
		if err != nil {
			log.Printf("mixmusic: the permission to read the phone's songs: %v", err)
			return
		}
		m.access = acc
	})
	return m.access
}

// phoneFolder is the phone's folder of music, "" off phones or where the
// system tells none.
func (a *App) phoneFolder() string {
	if o := a.opts.PhoneMusic; o != nil {
		return o.Dir
	}
	if !onPhone {
		return ""
	}
	dir, err := phoneMusicDir()
	if err != nil {
		log.Printf("mixmusic: the phone's folder of music: %v", err)
		return ""
	}
	return dir
}

// phoneFolders are the folders of music on the phone: its folder, and on
// Android the other folders of the shared storage too (#1238), as songs
// come to Download and other places, not only to Music.
func (a *App) phoneFolders() []string {
	dir := a.phoneFolder()
	if dir == "" {
		return nil
	}
	root := ""
	if o := a.opts.PhoneMusic; o != nil {
		root = o.Storage
	} else {
		root = sharedStorage(runtime.GOOS, os.Getenv)
	}
	if root == "" {
		return []string{dir}
	}
	return sharedFolders(root, dir)
}

// musicFolders are the folders whose music the library holds: the
// settings' on a computer, and on a phone its own, but those the user
// left out, as Recordings (#1585), once they let MixMusic read them.
func (a *App) musicFolders(s settings.Settings) []string {
	if !a.readsPhone() {
		// The network shares are music folders of their own (#925).
		c := s.Clean()
		return slices.Concat(c.MusicFolders, shareRoots(c.NetworkShares))
	}
	if acc := a.mediaAccess(); acc != nil && !acc.Granted() {
		return nil
	}
	left := s.Clean().LeftOutFolders
	return slices.DeleteFunc(a.phoneFolders(), func(dir string) bool {
		return slices.ContainsFunc(left, func(p string) bool { return settings.SamePath(p, dir) })
	})
}

// PhoneFolder is the phone's folder of music, "" on a computer.
func (l *LocalFiles) PhoneFolder() string { return l.a.phoneFolder() }

// PhoneFolders are the folders of music on the phone, the one songs are
// added to first, with those the settings leave out.
func (l *LocalFiles) PhoneFolders() []string { return l.a.phoneFolders() }

// PhoneAllowed reports whether MixMusic may read the phone's songs:
// Android asks the user first, and iOS and computers never.
func (l *LocalFiles) PhoneAllowed() bool {
	if !l.a.readsPhone() {
		return true
	}
	acc := l.a.mediaAccess()
	return acc == nil || acc.Granted()
}

// AllowPhone asks Android to let MixMusic read the phone's songs, with the
// system's prompt, and reads them once the user does. It reports whether
// the user did.
func (l *LocalFiles) AllowPhone(ctx context.Context) (bool, error) {
	acc := l.a.mediaAccess()
	if !l.a.readsPhone() || acc == nil {
		return true, nil
	}
	ok, err := acc.Ask(ctx)
	if err != nil || !ok {
		return false, err
	}
	l.Rescan()
	return true, nil
}

// AddToPhone copies the music files at paths, as the system's picker gives
// them, into the phone's folder, beside the songs there under a new name
// where one has theirs, and reads them. It returns how many it copied,
// and the first error.
func (l *LocalFiles) AddToPhone(paths []string) (int, error) {
	dir := l.PhoneFolder()
	if dir == "" {
		return 0, errors.New("no folder of music on this phone")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, err
	}
	n := 0
	var first error
	for _, p := range paths {
		if err := copyInto(dir, p); err != nil {
			if first == nil {
				first = err
			}
			continue
		}
		n++
	}
	if n > 0 {
		l.Rescan()
	}
	return n, first
}

// copyInto copies the file at src into dir, under its name, or "name (2)"
// and on where dir has one of that name.
func copyInto(dir, src string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	base := filepath.Base(src)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	var out *os.File
	for i := 1; ; i++ {
		name := base
		if i > 1 {
			name = fmt.Sprintf("%s (%d)%s", stem, i, ext)
		}
		out, err = os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if !errors.Is(err, os.ErrExist) {
			break
		}
	}
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(out.Name())
		return err
	}
	return out.Close()
}
