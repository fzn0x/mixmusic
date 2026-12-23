package main

// The music on this computer: Library › On this computer, its folders in
// Settings › Playback, the files the user opens or drops on the window,
// and its tracks as the lists show them, greyed once their file is gone.

import (
	"errors"
	"path/filepath"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// computerViews are the sections of Library › On this computer: Folders
// (computerfolders.go) last.
var computerViews = []string{"songs", "albums", "artists", "folders"}

// computerViewLabels are the labels of the sections, in their order.
func computerViewLabels() []string {
	return []string{locales.SearchSongs(), locales.SearchAlbums(), locales.SearchArtists(), locales.ComputerFolders()}
}

// computerPage is what Library › On this computer keeps between frames:
// the section it shows, and how many tiles of albums and artists; and
// what the search of q found of it, of the index's version.
type computerPage struct {
	view  int
	tiles int

	searched bool
	newest   bool
	q        string
	version  uint64
	found    media.SearchResults
}

// computerTiles is how many tiles of albums or artists a section shows at
// first, and more shows more of: a library of thousands builds those only.
const computerTiles = 120

// computerLibrary is Library › On this computer: the songs, albums and
// artists of the folders of the settings, which play from their files.
func (s *shell) computerLibrary() {
	k := &s.lk
	lf := s.svc.LocalFiles
	st := lf.Status()
	tracks := lf.Tracks()
	if len(tracks) == 0 && onPhone {
		s.phoneMusicEmpty(st)
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(tracks) == 0 {
		title, text := locales.ComputerEmptyTitle(), locales.ComputerEmptyText()
		switch {
		case st.Scanning:
			title, text = locales.ComputerScanningTitle(), scanLine(st)
		case len(s.set.MusicFolders) > 0 || len(s.set.NetworkShares) > 0:
			title, text = locales.ComputerNoMusicTitle(), locales.ComputerNoMusicText()
		}
		// TODO(mygo 1.0): .FontSize(k.bigSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.displayWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(k.words(title)).Style(style.FontSize(k.bigSize()), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.TextColor(k.accent))
		// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Text(text).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())), style.MaxWidth(640)).Margin(0, 0, 24)
		ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
			s.button("computer-add", locales.ComputerSettingsAddFolder(), true).OnClick(func() {
				s.addMusicFolder()
			})
			s.button("computer-open", locales.ComputerOpenFiles(), false).OnClick(func() {
				s.openMusicFiles()
			})
		})
		return
	}
	albums, artists, folders := lf.Albums(), lf.Artists(), lf.Folders()
	page := &s.computer
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Row().Style(style.Gap(16), style.Wrap(true), style.Align(style.Center)).Margin(0, 0, 24).Children(func() {
		s.chips(computerViewLabels(), []int{len(tracks), len(albums), len(artists), len(folders)}, &page.view)
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.RichText(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if st.Scanning {
				ui.Text(scanLine(st) + " · ")
			} else {
				ui.Text(locales.ComputerFromFolders(len(st.Folders)))
			}
			// Settings opens with the folders' group in view, a long way
			// down its section (#1240).
			// TODO(mygo 1.0): this handler changes s.find.reveal, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			s.linkOf(k.sentence(locales.ComputerManage()), "").OnClick(func() {
				s.find.reveal = computerSettingsGroup()
				s.navigate("/settings/playback")
			})
		}).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
	})
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch computerViews[page.view] {
	case "songs":
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Row().Style(style.Gap(8)).Margin(0, 0, 16).Children(func() {
			s.button("computer-play", locales.LibraryPlay(), true).OnClick(func() {
				s.p.PlayAll(tracks, false)
			})
			s.button("computer-shuffle", locales.LibraryShuffle(), false).OnClick(func() {
				s.shuffled(tracks)
			})
			s.button("computer-open-files", locales.ComputerOpenFiles(), false).OnClick(func() {
				s.openMusicFiles()
			})
		})
		// Songs sort by when their files came too, and turn any sort the
		// other way (#645).
		view := s.trackToolsWith("computer", "list", tracks, trackToolsOptions{added: lf.AddedRanks(), reverse: true})
		s.trackList("computer", view.tracks, trackListOptions{art: true, album: true,
			empty: locales.ComputerNoMatch(s.searching("computer"))})
	case "albums":
		page.tiles = max(page.tiles, computerTiles)
		s.tileWrap(func() {
			for i, a := range albums[:min(len(albums), page.tiles)] {
				s.albumTile("computer-album-"+count(i), a)
			}
		})
		s.moreTiles(len(albums))
	case "artists":
		page.tiles = max(page.tiles, computerTiles)
		s.tileWrap(func() {
			for i, a := range artists[:min(len(artists), page.tiles)] {
				s.artistTile("computer-artist-"+count(i), a)
			}
		})
		s.moreTiles(len(artists))
	case "folders":
		page.tiles = max(page.tiles, computerTiles)
		s.tileWrap(func() {
			for i, f := range folders[:min(len(folders), page.tiles)] {
				s.folderTile("computer-folder-"+count(i), f)
			}
		})
		s.moreTiles(len(folders))
	}
}

// moreTiles shows more of n tiles, past those shown.
func (s *shell) moreTiles(n int) {
	page := &s.computer
	if n <= page.tiles {
		return
	}
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Row().Margin(24, 0, 0).Children(func() {
		// TODO(mygo 1.0): this handler changes page.tiles, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.button("computer-more", locales.ComputerShowMore(page.tiles, n), false).OnClick(func() {
			page.tiles += computerTiles
		})
	})
}

// computerResults shows what the music on this computer holds of a
// search, of the pivot of the search page, in a section of its own above
// the services' results: its songs, of all its pivot the first few, its
// albums or its artists.
func (s *shell) computerResults(q, pivot string) {
	found := s.computerSearch(q, false)
	switch pivot {
	case "all", "songs":
		tracks := found.Tracks
		if len(tracks) == 0 {
			return
		}
		if pivot == "all" {
			tracks = tracks[:min(len(tracks), 5)]
		}
		s.sectionTitle(onThisDevice())
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Column().Margin(0, 0, 48).Children(func() {
			s.trackList("computer-results", tracks, trackListOptions{art: true, album: true})
		})
	case "albums":
		if len(found.Albums) > 0 {
			s.shelf("computer-albums", onThisDevice(), func() {
				for i, a := range found.Albums {
					s.albumTile("computer-album-"+count(i), a)
				}
			})
		}
	case "artists":
		if len(found.Artists) > 0 {
			s.shelf("computer-artists", onThisDevice(), func() {
				for i, a := range found.Artists {
					s.artistTile("computer-artist-"+count(i), a)
				}
			})
		}
	}
}

// computerSearch is what the music on this computer holds of q: searched
// again only once q or the index changed, not in each frame.
func (s *shell) computerSearch(q string, newest bool) media.SearchResults {
	p := &s.computer
	v := s.svc.LocalFiles.Version()
	if !p.searched || p.q != q || p.version != v || p.newest != newest {
		if newest {
			p.found = s.svc.LocalFiles.SearchNewest(q, 50)
		} else {
			p.found = s.svc.LocalFiles.Search(q, 50)
		}
		p.q, p.version, p.searched, p.newest = q, v, true, newest
	}
	return p.found
}

// scanLine tells how far a scan of the folders came.
func scanLine(st localfiles.Status) string {
	if st.Found == 0 {
		return locales.ComputerScanStarting()
	}
	return locales.ComputerScanReading(st.Read, st.Found)
}

func init() { addSettings("playback", 85, (*shell).computerSettings) }

// computerSettingsGroup is the title of the group of the folders of music,
// as the platform names it.
func computerSettingsGroup() string {
	if onPhone {
		return locales.PhoneMusicSettingsGroup()
	}
	return locales.ComputerSettingsGroup()
}

// computerSettings are Settings › Playback › Music on this computer: the
// folders of music the library holds, with how many tracks each holds, how
// many files MixMusic skipped and how many of the folders in it can't be
// read, a way to add one, to remove one, and to read them again.
func (s *shell) computerSettings() {
	if onPhone {
		// A phone's one folder, which the user doesn't choose (#902).
		s.phoneMusicSettings()
		return
	}
	st := s.svc.LocalFiles.Status()
	s.group(computerSettingsGroup(), func() {
		about := locales.ComputerSettingsAbout()
		if st.Scanning {
			about = scanLine(st)
		}
		s.row(locales.ComputerSettingsFolders(), about, func() {
			s.button("computer-folder-add", locales.ComputerSettingsAddFolder(), false).Label(locales.ComputerSettingsAddFolderLabel()).OnClick(func() {
				s.addMusicFolder()
			})
			// A folder of a WebDAV server or of Nextcloud (#925).
			s.addShareButton()
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if len(s.set.MusicFolders)+len(s.set.NetworkShares) > 0 && s.button("computer-rescan", locales.ComputerSettingsRescan(), false).Disabled(st.Scanning).
				Label(locales.ComputerSettingsRescanLabel()).Clicked() {
				s.svc.LocalFiles.Rescan()
			}
		}, "local", "files", "library", "music", "mp3", "flac", "webdav", "nextcloud", "nas")
		for i, folder := range s.set.MusicFolders {
			f := folderStatus(st, folder)
			s.rowWith(folder, func() { s.folderLine(st, f) }, func() {
				s.leaveOutButton(i, folder)
				s.button("computer-folder-remove-"+count(i), locales.ComputerSettingsRemove(), false).Label(locales.ComputerSettingsRemoveLabel(folder)).OnClick(func() {
					s.removeMusicFolder(folder)
				})
			}, folder)
			s.leftOutRows(st, folder)
		}
		s.shareRows(st)
		s.unwatchedFolders()
		s.leaveOutRows()
		s.ownFilesRow()
	})
}

// folderLine tells what the last scan found of the folder of music f: why
// it can't be read, or how many tracks it holds, how many files MixMusic
// skipped, as of kinds it can't play or broken, and how many of the
// folders in it it couldn't read.
func (s *shell) folderLine(st localfiles.Status, f localfiles.Folder) {
	k := &s.lk
	switch {
	case f.Problem == localfiles.ProblemRefused:
		// A network folder that refused the password isn't asked again
		// by itself (#925).
		// TODO(mygo 1.0): .TextColor(k.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.ComputerShareRefusedProblem(s.problemWords(f))).Style(style.TextColor(k.danger))
	case f.Problem != "":
		// TODO(mygo 1.0): .TextColor(k.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.ComputerSettingsProblem(s.problemWords(f))).Style(style.TextColor(k.danger))
	case st.Scanning && f.Tracks == 0:
		ui.Text(locales.ComputerSettingsReading())
	default:
		line := locales.ComputerSettingsTracks(f.Tracks)
		if f.Skipped > 0 {
			line = locales.ComputerSettingsTracksSkipped(f.Tracks, f.Skipped)
		}
		ui.Text(line)
		if len(f.Unread) > 0 {
			// TODO(mygo 1.0): unreadLine reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
			// TODO(mygo 1.0): .TextColor(k.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(" · " + unreadLine()).Style(style.TextColor(k.danger))
		}
	}
}

// unreadLine tells of the n folders in a folder of music that the last
// scan couldn't read, whose tracks the library keeps as they were.
func unreadLine(n int) string {
	return locales.ComputerSettingsUnread(n)
}

// folderStatus is what the last scan found of folder.
func folderStatus(st localfiles.Status, folder string) localfiles.Folder {
	for _, f := range st.Folders {
		if settings.SamePath(f.Path, folder) {
			return f
		}
	}
	return localfiles.Folder{Path: folder}
}

// addMusicFolder asks for a folder of music, and adds it to the library,
// which reads it.
func (s *shell) addMusicFolder() {
	go func() {
		dir, err := s.svc.LocalFiles.ChooseFolder(s.win)
		s.update(func() {
			switch {
			case err != nil:
				s.notes = append(s.notes, noticeOf(err))
			case dir != "":
				for _, f := range s.set.MusicFolders {
					if settings.SamePath(f, dir) {
						s.notes = append(s.notes, notice(locales.ComputerInLibrary(filepath.Base(dir))))
						return
					}
				}
				s.set.MusicFolders = append(append([]string{}, s.set.MusicFolders...), dir)
				s.save()
				s.notes = append(s.notes, notice(locales.ComputerReadingFolder(filepath.Base(dir))))
			}
		})
	}()
}

// removeMusicFolder takes a folder out of the library, after asking: its
// files stay where they are.
func (s *shell) removeMusicFolder(folder string) {
	s.ask(locales.ComputerRemoveFolderTitle(), locales.ComputerRemoveFolderQuestion(folder),
		locales.LibraryRemove(), func() {
			var keep []string
			for _, f := range s.set.MusicFolders {
				if !settings.SamePath(f, folder) {
					keep = append(keep, f)
				}
			}
			s.set.MusicFolders = append([]string{}, keep...)
			s.save()
		})
}

// openMusicFiles asks for music files, and plays them.
func (s *shell) openMusicFiles() {
	go func() {
		paths, err := s.svc.LocalFiles.ChooseFiles(s.win)
		if err != nil {
			s.update(func() { s.notes = append(s.notes, noticeOf(err)) })
			return
		}
		s.playFiles(paths)
	}()
}

// dropFiles plays the music files dropped on the window, and those of the
// folders dropped, from its goroutine, and imports the playlists dropped.
func (s *shell) dropFiles(e *mygo.FileDropEvent) {
	paths := s.dropPlaylists(append([]string{}, e.Paths...))
	go s.playFiles(paths)
}

// playFiles reads files, beside the main thread, and plays those that
// play, as a queue, telling of those that don't.
func (s *shell) playFiles(paths []string) {
	if len(paths) == 0 {
		return
	}
	opened := s.svc.LocalFiles.Open(paths)
	s.update(func() { s.playOpened(opened) })
}

// playOpened plays what opening files found.
func (s *shell) playOpened(o app.Opened) {
	switch {
	case len(o.Tracks) == 0 && o.Skipped == 1:
		s.notes = append(s.notes, noticeOf(errors.New(locales.ComputerCantPlayFile())))
		return
	case len(o.Tracks) == 0 && o.Skipped > 1:
		s.notes = append(s.notes, noticeOf(errors.New(locales.ComputerCantPlayFiles())))
		return
	case len(o.Tracks) == 0:
		return
	}
	s.p.PlayAll(o.Tracks, false)
	var msg string
	switch {
	case len(o.Tracks) > 1 && o.Skipped > 0:
		msg = locales.ComputerPlayingFilesSkipped(len(o.Tracks), o.Skipped)
	case len(o.Tracks) > 1:
		msg = locales.ComputerPlayingFiles(len(o.Tracks))
	case o.Skipped > 0:
		msg = locales.ComputerPlayingSkipped(o.Tracks[0].Title, o.Skipped)
	default:
		msg = locales.ComputerPlaying(o.Tracks[0].Title)
	}
	s.notes = append(s.notes, notice(msg))
}

// missingFile reports whether t is a track on this computer whose file is
// gone, which its row shows greyed, as "File not found".
func (s *shell) missingFile(t media.Track) bool {
	return t.Source == media.SourceFile && s.svc.LocalFiles.Missing(t.ID)
}

// localItems are the items of a track's menu of a track on this computer:
// a way to its file.
func (s *shell) localItems(m *ui.Menu, t media.Track) {
	path, ok := s.svc.LocalFiles.FileOf(t.ID)
	if !ok || s.missingFile(t) {
		return
	}
	// A phone has no file manager: it shares the file (#893).
	label := locales.ComputerShowInExplorer()
	switch {
	case onPhone:
		label = locales.ShareMenu()
	case runtime.GOOS == "darwin":
		label = locales.ComputerShowInFinder()
	case runtime.GOOS == "linux":
		label = locales.ComputerShowInFolder()
	}
	m.Item(label).OnClick(func() {
		mygo.Shell.ShowItemInFolder(path)
	})
	s.hideFileItem(m, t, path)
	s.tagItems(m, t)
}

// localArt is the covers of the music on this computer, which show from
// their files, as the downloads' do.
func (s *shell) localArt(url string) (string, bool) {
	if p, ok := s.mixCoverFile(url); ok {
		return p, true
	}
	if localfiles.IsArt(url) {
		return s.svc.LocalFiles.ArtworkFile(url)
	}
	return s.svc.Downloads.ArtworkFile(url)
}

// folderProblem is why a music folder can't be read, as the window says it.
func folderProblem(problem string) string {
	switch problem {
	case localfiles.ProblemMissing:
		return locales.ComputerFolderMissing()
	case localfiles.ProblemDenied:
		return locales.ComputerFolderDenied()
	case localfiles.ProblemUnreadable:
		return locales.ComputerFolderUnreadable()
	}
	return problem
}
