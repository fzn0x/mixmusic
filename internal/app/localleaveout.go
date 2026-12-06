package app

// What the library leaves out of the music folders, as the settings say
// (#645): folders in them, the tracks shorter than a length, and files
// hidden one by one (internal/localfiles/leaveout.go).

import (
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// leaveOutOf is what the settings s leave out of the music folders.
func leaveOutOf(s settings.Settings) localfiles.LeaveOut {
	c := s.Clean()
	return localfiles.LeaveOut{Folders: c.LeftOutFolders, Shorter: time.Duration(c.SkipShorter) * time.Second, Files: c.HiddenFiles}
}

// leaveOut has the index leave out what the settings s say, and reports
// whether the folders it leaves out changed, which a scan takes in.
func (a *App) leaveOut(s settings.Settings) bool {
	return a.localFiles.SetLeaveOut(leaveOutOf(s))
}

// Short counts the tracks the library leaves out as shorter than the
// settings' length.
func (l *LocalFiles) Short() int { return l.a.localFiles.Short() }

// Holds reports whether the file at path is one of the library's: Hide
// from library hides it.
func (l *LocalFiles) Holds(path string) bool {
	_, ok := l.a.localFiles.Entry(path)
	return ok
}

// ChooseLeftOut asks for folders in the music folder in to leave out of
// the library.
func (l *LocalFiles) ChooseLeftOut(parent *mygo.Window, in string) ([]string, error) {
	return mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: parent, Title: locales.ComputerLeaveOutDialog(), DefaultPath: in,
		Directory: true, Multiple: true, ButtonLabel: locales.ComputerLeaveOutDialogButton()})
}
