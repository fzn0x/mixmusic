package app

// Editing the tags of the songs other apps put on an Android phone
// (#1237). Android lets only the app that made a file in the shared
// storage change it, unless the user allows it, once, in the system's own
// prompt (MediaStore's write request). So MixMusic writes the new file
// from a copy in its own folder, as it does anywhere, then has the system
// put the copy in the song's place (internal/phonemedia): one prompt for
// all the songs an edit changes. Without the module, or when the user
// says no, the song can't be changed, and the dialog says so before it
// opens.

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/phonemedia"
	"github.com/fzn0x/mixmusic/internal/tagwrite"
	"github.com/fzn0x/mixmusic/locales"
)

// MediaEdits is Android's leave to change the songs of other apps.
type MediaEdits interface {
	// Ask has the system ask the user to let MixMusic change the songs
	// at paths, and reports whether they do.
	Ask(ctx context.Context, paths []string) (bool, error)
	// Replace puts the file at from in the place of the song at path,
	// which Ask got the leave to change.
	Replace(ctx context.Context, path, from string) error
}

// phoneEdits is what the app keeps of that leave: the module, made at its
// first use, as the module can't load while Go starts.
type phoneEdits struct {
	once  sync.Once
	edits MediaEdits
}

// mediaEdits is the leave to change the phone's songs, nil where the
// system has none to ask.
func (a *App) mediaEdits() MediaEdits {
	if a.opts.PhoneEdits != nil {
		return a.opts.PhoneEdits
	}
	m := &a.phoneEdits
	m.once.Do(func() {
		if runtime.GOOS != "android" {
			return
		}
		e, err := phonemedia.NewEdits()
		if err != nil {
			log.Printf("mixmusic: the leave to change the phone's songs: %v", err)
			return
		}
		m.edits = e
	})
	return m.edits
}

// ownedByOthers reports whether the song at path is in the phone's shared
// storage, where other apps own the files: the folder that holds the
// phone's music folder, as Android's /sdcard holds Music and Download.
func (a *App) ownedByOthers(path string) bool {
	if !a.readsPhone() {
		return false
	}
	music := a.phoneFolder()
	if music == "" {
		return false
	}
	root := filepath.Dir(filepath.Clean(music))
	rel, err := filepath.Rel(root, filepath.Clean(path))
	return err == nil && rel != "." && !strings.HasPrefix(rel, "..")
}

// canChange tells why the tags of the song at path can't be written, nil
// when they can: a song of another app on a phone is written with the
// system's leave, so only its kind counts, as long as the module is
// there to ask.
func (a *App) canChange(path string) error {
	if a.ownedByOthers(path) {
		if a.mediaEdits() == nil {
			return tagwrite.ErrNotAllowed
		}
		return tagwrite.Rewritable(path)
	}
	return tagwrite.Writable(path)
}

// allowChanges has the system ask the user, once, to let MixMusic change
// the songs at paths that other apps own, and returns the error that says
// they didn't. Songs the app may change itself need no leave.
func (a *App) allowChanges(paths []string) error {
	var others []string
	for _, p := range paths {
		if a.ownedByOthers(p) {
			others = append(others, p)
		}
	}
	if len(others) == 0 {
		return nil
	}
	e := a.mediaEdits()
	if e == nil {
		return tagwrite.ErrNotAllowed
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	ok, err := e.Ask(ctx, others)
	if err != nil {
		log.Printf("mixmusic: asking to change the phone's songs: %v", err)
		return tagwrite.ErrNotAllowed
	}
	if !ok {
		return tagwrite.ErrNotAllowed
	}
	return nil
}

// writeTags writes the tags of t at fields to the song at path: itself,
// or for a song of another app, a copy of it in MixMusic's own temporary
// folder, which the system then puts in the song's place. The system
// writes in place, and a write that stops halfway would leave a broken
// song of the listener's, so the original is kept first, as a copy in the
// cache folder (not in memory: songs are tens of megabytes, and an edit
// may hold many), the song is read back once written and must match the
// copy, and if it doesn't, or the write failed, the original is written
// back and checked in turn. The backup goes only then; if the song can't
// be put back, it stays, and the error says where.
func (a *App) writeTags(path string, t tagwrite.Tags, fields tagwrite.Fields) error {
	if !a.ownedByOthers(path) {
		return tagwrite.Write(path, t, fields, writeOptions)
	}
	e := a.mediaEdits()
	if e == nil {
		return tagwrite.ErrNotAllowed
	}
	tmp, err := copyForEdit("", path)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	if err := tagwrite.Write(tmp, t, fields, writeOptions); err != nil {
		return err
	}
	dir := filepath.Join(a.opts.CacheDir, "song-backups")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	backup, err := copyForEdit(dir, path)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	err = replaceChecked(ctx, e, path, tmp)
	if err == nil {
		os.Remove(backup)
		return nil
	}
	log.Printf("mixmusic: changing %s: %v", filepath.Base(path), err)
	if rerr := replaceChecked(ctx, e, path, backup); rerr != nil {
		log.Printf("mixmusic: putting %s back: %v", filepath.Base(path), rerr)
		return wordedLater(fmt.Sprintf("%s may be damaged: a copy of the original is at %s", filepath.Base(path), backup),
			func() string { return locales.ErrorTagsBackupKept(backup) }, rerr)
	}
	os.Remove(backup)
	return tagwrite.ErrNotAllowed
}

// replaceChecked has the system write the file at from over the song at
// path, then reads the song back: it must be the same size and bytes.
func replaceChecked(ctx context.Context, e MediaEdits, path, from string) error {
	if err := e.Replace(ctx, path, from); err != nil {
		return err
	}
	want, err := sumOf(from)
	if err != nil {
		return err
	}
	got, err := sumOf(path)
	if err != nil {
		return err
	}
	if got != want {
		return errors.New("the song written doesn't match the file given")
	}
	return nil
}

// fileSum is a file's size and the SHA-256 of its bytes.
type fileSum struct {
	size int64
	hash [sha256.Size]byte
}

// sumOf reads the file at path.
func sumOf(path string) (fileSum, error) {
	f, err := os.Open(path)
	if err != nil {
		return fileSum{}, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return fileSum{}, err
	}
	var s fileSum
	s.size = n
	copy(s.hash[:], h.Sum(nil))
	return s, nil
}

// copyForEdit copies the file at path into dir, MixMusic's own temporary
// folder when "", with its extension, and returns the copy's path.
func copyForEdit(dir, path string) (string, error) {
	src, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer src.Close()
	dst, err := os.CreateTemp(dir, "edit-*"+filepath.Ext(path))
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(dst, src); err != nil {
		dst.Close()
		os.Remove(dst.Name())
		return "", err
	}
	if err := dst.Close(); err != nil {
		os.Remove(dst.Name())
		return "", err
	}
	return dst.Name(), nil
}
