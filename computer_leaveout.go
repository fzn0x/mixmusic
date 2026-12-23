package main

// What the library leaves out of the music on this computer (#645), in
// Settings › Playback › Music on this computer: under each music folder,
// the folders in it left out, as one of samples, each with how many
// tracks it leaves out; the tracks shorter than a length, as voice memos;
// and the files hidden one by one, with Hide from library in a song's
// menu, each with a way to show it again.

import (
	"errors"
	"path/filepath"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// leaveOutButton is the button of the row of folder, the music folder i,
// that picks folders in it to leave out.
func (s *shell) leaveOutButton(i int, folder string) {
	s.button("computer-folder-leave-"+count(i), locales.ComputerLeaveOut(), false).Label(locales.ComputerLeaveOutLabel(folder)).OnClick(func() {
		s.leaveOutIn(folder)
	})
}

// leaveOutIn asks for folders in the music folder folder, as many as the
// user wants, and leaves them out of the library, which scans them out.
func (s *shell) leaveOutIn(folder string) {
	go func() {
		paths, err := s.svc.LocalFiles.ChooseLeftOut(s.win, folder)
		s.update(func() {
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
				return
			}
			left := slices.Clone(s.set.LeftOutFolders)
			for _, p := range paths {
				switch {
				case !settings.Inside(p, folder):
					s.notes = append(s.notes, noticeOf(errors.New(locales.ComputerLeaveOutOutside(folder))))
				case !slices.ContainsFunc(left, func(q string) bool { return settings.SamePath(p, q) }):
					left = append(left, p)
				}
			}
			if len(left) > len(s.set.LeftOutFolders) {
				s.set.LeftOutFolders = left
				s.save()
			}
		})
	}()
}

// leftOutRows are the rows of the folders left out of folder, a music
// folder, under its row: each with how many tracks it leaves out, as the
// last scan counted them, and a way to take it back in.
func (s *shell) leftOutRows(st localfiles.Status, folder string) {
	f := folderStatus(st, folder)
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for j, p := range s.set.LeftOutFolders {
		if !settings.Inside(p, folder) {
			continue
		}
		name := p
		if rel, err := filepath.Rel(folder, p); err == nil {
			name = rel
		}
		i := slices.IndexFunc(f.LeftOut, func(l localfiles.LeftOut) bool { return settings.SamePath(l.Path, p) })
		s.rowWith(locales.ComputerLeftOutTitle(name), func() {
			switch {
			case i >= 0:
				ui.Text(locales.ComputerLeavesOut(f.LeftOut[i].Tracks))
			case st.Scanning:
				ui.Text(locales.ComputerSettingsReading())
			default:
				ui.Text(locales.ComputerLeavesOut(0))
			}
		}, func() {
			// TODO(mygo 1.0): this handler changes s.set.LeftOutFolders, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			s.button("computer-left-out-"+count(j), locales.ComputerSettingsRemove(), false).Label(locales.ComputerLeftOutRemoveLabel(p)).OnClick(func() {
				s.set.LeftOutFolders = slices.DeleteFunc(slices.Clone(s.set.LeftOutFolders), func(q string) bool { return settings.SamePath(p, q) })
				s.save()
			})
		}, p)
	}
}

// leaveOutRows are the rows of what the library leaves out of all its
// music: the tracks shorter than a length, and the files hidden.
func (s *shell) leaveOutRows() {
	s.skipShorterRow()
	s.hiddenRows()
}

// skipShorterRow is Skip files shorter than: Off, or 15 seconds to 3
// minutes, with how many tracks it leaves out, of the lengths the index
// keeps.
func (s *shell) skipShorterRow() {
	choices := settings.SkipShorterChoices
	labels := make([]string, len(choices))
	for i, sec := range choices {
		labels[i] = locales.ComputerSkipShorterSeconds(sec)
		if sec == 0 {
			labels[i] = locales.ComputerSkipShorterOff()
		}
	}
	about := locales.ComputerSkipShorterAbout()
	if s.set.SkipShorter > 0 {
		about = locales.ComputerLeavesOut(s.svc.LocalFiles.Short())
	}
	s.row(locales.ComputerSkipShorter(), about, func() {
		chosen := labels[max(slices.Index(choices, s.set.SkipShorter), 0)]
		// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.selectOf(&chosen, labels).Style(style.Width(120)).Label(locales.ComputerSkipShorter()).Changed() {
			if i := slices.Index(labels, chosen); i >= 0 {
				s.set.SkipShorter = choices[i]
				s.save()
			}
		}
	}, "short", "clips", "memos", "length")
}

// hiddenRows are the files hidden from the library, each with a way to
// show it again.
func (s *shell) hiddenRows() {
	if len(s.set.HiddenFiles) == 0 {
		return
	}
	s.row(locales.ComputerHiddenTitle(), locales.ComputerHiddenAbout(), func() {}, "hidden", "hide")
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for j, p := range s.set.HiddenFiles {
		name := filepath.Base(p)
		// The search of the settings finds them as hidden too.
		s.rowWith(name, func() { ui.Text(filepath.Dir(p)) }, func() {
			s.button("computer-hidden-"+count(j), locales.LibraryShowAgain(), false).Label(locales.LibraryShowAgainTitle(name)).OnClick(func() {
				s.showAgain(p)
			})
		}, p, locales.ComputerHiddenTitle())
	}
}

// hideFileItem is Hide from library, in the menu of t, a track on this
// computer whose file is at path: one of the library's.
func (s *shell) hideFileItem(m *ui.Menu, t media.Track, path string) {
	if !s.svc.LocalFiles.Holds(path) {
		return
	}
	m.Item(locales.LibraryHideFromLibrary()).OnClick(func() {
		s.hideFile(path, t.Title)
	})
}

// hideFile leaves the file at path, of the track title, out of the
// library, and offers to undo it.
func (s *shell) hideFile(path, title string) {
	if !slices.ContainsFunc(s.set.HiddenFiles, func(q string) bool { return settings.SamePath(path, q) }) {
		s.set.HiddenFiles = append(slices.Clone(s.set.HiddenFiles), path)
		s.save()
	}
	s.notes = append(s.notes, player.Notice{Message: locales.ComputerHidden(title), Undo: func() { s.showAgain(path) }})
}

// showAgain takes the file at path out of those hidden from the library.
func (s *shell) showAgain(path string) {
	s.set.HiddenFiles = slices.DeleteFunc(slices.Clone(s.set.HiddenFiles), func(q string) bool { return settings.SamePath(path, q) })
	s.save()
}
