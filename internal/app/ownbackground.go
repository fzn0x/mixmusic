package app

// The picture of the user's own behind the app (#667): the file they
// choose is copied, as internal/ownbg makes it, into the data folder's
// background folder, where it is one file whatever happens to the original.
// The Settings part of a backup carries the folder (internal/backup).

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/fzn0x/mixmusic/internal/ownbg"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// BackgroundDir is the data folder's background folder, which holds the
// copy of the picture.
const BackgroundDir = "background"

// backgroundDir is the data folder's background folder.
func (a *App) backgroundDir() string { return filepath.Join(a.opts.DataDir, BackgroundDir) }

// BackgroundFile is the path of the copy the settings name, or "" for a
// name that isn't a copy's.
func (s *System) BackgroundFile(name string) string {
	if !settings.ValidBackgroundFile(name) {
		return ""
	}
	return filepath.Join(s.a.backgroundDir(), name)
}

// ChooseBackground copies the picture at path into the background folder,
// scaled to the screen, and returns its name, which is new each time and
// the picture's kind. A file that isn't taken leaves the folder as it was.
func (s *System) ChooseBackground(path string) (string, ownbg.Info, error) {
	name, info, err := ownbg.Import(path, s.a.backgroundDir())
	if err != nil {
		return "", info, backgroundError(err)
	}
	return name, info, nil
}

// KeepBackground removes every copy of the background folder but name's:
// the copies of the pictures the user replaced or removed.
func (s *System) KeepBackground(name string) {
	entries, err := os.ReadDir(s.a.backgroundDir())
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.Name() != name {
			os.Remove(filepath.Join(s.a.backgroundDir(), e.Name()))
		}
	}
}

// errBackgroundNotPicture and its like are the reasons a file was refused,
// worded for the windows.
var (
	errBackgroundNotPicture = wordedLater("the file isn't a PNG, JPEG, WebP or GIF picture", locales.BackgroundNotPicture, ownbg.ErrNotPicture)
	errBackgroundTooLarge   = wordedLater("the file is over 300 MB", locales.BackgroundTooLarge, ownbg.ErrTooLarge)
	errBackgroundPixels     = wordedLater("the picture has more than 80,000,000 pixels", locales.BackgroundTooManyPixels, ownbg.ErrTooManyPixels)
	errBackgroundFrames     = wordedLater("the GIF has too many frames", locales.BackgroundTooManyFrames, ownbg.ErrTooManyFrames)
	errBackgroundAnimated   = wordedLater("an animated WebP can't be read", locales.BackgroundAnimatedWebP, ownbg.ErrAnimated)
)

// backgroundError is err as the windows word it.
func backgroundError(err error) error {
	switch {
	case errors.Is(err, ownbg.ErrNotPicture):
		return errBackgroundNotPicture
	case errors.Is(err, ownbg.ErrTooLarge):
		return errBackgroundTooLarge
	case errors.Is(err, ownbg.ErrTooManyPixels):
		return errBackgroundPixels
	case errors.Is(err, ownbg.ErrTooManyFrames):
		return errBackgroundFrames
	case errors.Is(err, ownbg.ErrAnimated):
		return errBackgroundAnimated
	}
	return err
}
