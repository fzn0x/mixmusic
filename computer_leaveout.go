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

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// leaveOutButton is the button of the row of folder, the music folder i,
// that picks folders in it to leave out.
func (s *shell) leaveOutButton(c *ui.Context, i int, folder string) {
	if s.button(c, "computer-folder-leave-"+count(i), locales.ComputerLeaveOut(), false).Label(locales.ComputerLeaveOutLabel(folder)).Clicked() {
		s.leaveOutIn(folder)
	}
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
func (s *shell) leftOutRows(c *ui.Context, st localfiles.Status, folder string) {
	f := folderStatus(st, folder)
	for j, p := range s.set.LeftOutFolders {
		if !settings.Inside(p, folder) {
			continue
		}
		name := p
		if rel, err := filepath.Rel(folder, p); err == nil {
			name = rel
		}
		i := slices.IndexFunc(f.LeftOut, func(l localfiles.LeftOut) bool { return settings.SamePath(l.Path, p) })
		s.rowWith(c, locales.ComputerLeftOutTitle(name), func() {
			switch {
			case i >= 0:
				ui.Text(c, locales.ComputerLeavesOut(f.LeftOut[i].Tracks))
			case st.Scanning:
				ui.Text(c, locales.ComputerSettingsReading())
			default:
				ui.Text(c, locales.ComputerLeavesOut(0))
			}
		}, func() {
			if s.button(c, "computer-left-out-"+count(j), locales.ComputerSettingsRemove(), false).Label(locales.ComputerLeftOutRemoveLabel(p)).Clicked() {
				s.set.LeftOutFolders = slices.DeleteFunc(slices.Clone(s.set.LeftOutFolders), func(q string) bool { return settings.SamePath(p, q) })
				s.save()
			}
		}, p)
	}
}

// leaveOutRows are the rows of what the library leaves out of all its
// music: the tracks shorter than a length, and the files hidden.
func (s *shell) leaveOutRows(c *ui.Context) {
	s.skipShorterRow(c)
	s.hiddenRows(c)
}

// skipShorterRow is Skip files shorter than: Off, or 15 seconds to 3
// minutes, with how many tracks it leaves out, of the lengths the index
// keeps.
func (s *shell) skipShorterRow(c *ui.Context) {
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
	s.row(c, locales.ComputerSkipShorter(), about, func() {
		chosen := labels[max(slices.Index(choices, s.set.SkipShorter), 0)]
		if s.selectOf(c.Key("computer-skip-shorter"), &chosen, labels).Width(120).Label(locales.ComputerSkipShorter()).Changed() {
			if i := slices.Index(labels, chosen); i >= 0 {
				s.set.SkipShorter = choices[i]
				s.save()
			}
		}
	}, "short", "clips", "memos", "length")
}

// hiddenRows are the files hidden from the library, each with a way to
// show it again.
func (s *shell) hiddenRows(c *ui.Context) {
	if len(s.set.HiddenFiles) == 0 {
		return
	}
	s.row(c, locales.ComputerHiddenTitle(), locales.ComputerHiddenAbout(), func() {}, "hidden", "hide")
	for j, p := range s.set.HiddenFiles {
		name := filepath.Base(p)
		// The search of the settings finds them as hidden too.
		s.rowWith(c, name, func() { ui.Text(c, filepath.Dir(p)) }, func() {
			if s.button(c, "computer-hidden-"+count(j), locales.LibraryShowAgain(), false).Label(locales.LibraryShowAgainTitle(name)).Clicked() {
				s.showAgain(p)
			}
		}, p, locales.ComputerHiddenTitle())
	}
}

// hideFileItem is Hide from library, in the menu of t, a track on this
// computer whose file is at path: one of the library's.
func (s *shell) hideFileItem(m *ui.Menu, t media.Track, path string) {
	if !s.svc.LocalFiles.Holds(path) {
		return
	}
	if m.Item(locales.LibraryHideFromLibrary()).Chosen() {
		s.hideFile(path, t.Title)
	}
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
