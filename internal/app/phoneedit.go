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
// or for a song of another app, a copy of it in MixMusic's own folder,
// which the system then puts in the song's place.
func (a *App) writeTags(path string, t tagwrite.Tags, fields tagwrite.Fields) error {
	if !a.ownedByOthers(path) {
		return tagwrite.Write(path, t, fields, writeOptions)
	}
	e := a.mediaEdits()
	if e == nil {
		return tagwrite.ErrNotAllowed
	}
	tmp, err := copyForEdit(path)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	if err := tagwrite.Write(tmp, t, fields, writeOptions); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if err := e.Replace(ctx, path, tmp); err != nil {
		log.Printf("mixmusic: changing %s: %v", filepath.Base(path), err)
		return tagwrite.ErrNotAllowed
	}
	return nil
}

// copyForEdit copies the file at path into MixMusic's own temporary
// folder, with its extension, and returns the copy's path.
func copyForEdit(path string) (string, error) {
	src, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer src.Close()
	dst, err := os.CreateTemp("", "edit-*"+filepath.Ext(path))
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
