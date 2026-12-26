package main

// The folders of the music on this computer (#645): Library › On this
// computer › Folders shows a tile of each folder that holds tracks, and a
// folder's page the folders in it, then its tracks, as the files are
// kept, however well they're tagged. Play and Shuffle take the tracks of
// the folders in it too. A folder's name names no album: what plays tells
// the services nothing new.

import (
	"net/url"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// folderPath is the page of the folder of id.
func folderPath(id string) string { return "/folder/" + url.PathEscape(id) }

// folderWhere is where a folder is: its path under its music folder, or
// a music folder's own path; a network share's, its name, as its address
// (#925).
func folderWhere(f localfiles.TrackFolder) string {
	switch {
	case f.Under != "":
		return f.Under
	case localfiles.IsShare(f.Path):
		return f.Name
	}
	return f.Path
}

// folderTile is a folder's tile: its first cover, its name, where it is
// and how many tracks it plays. Its circle plays them.
func (s *shell) folderTile(key string, f localfiles.TrackFolder) {
	caption := strings.Join([]string{folderWhere(f), locales.TilesTracks(f.Tracks)}, " · ")
	s.artTileOf(key, f.Artwork, f.Name, caption, media.SourceFile, false, false, true,
		"play", locales.TilesPlay(f.Name), func(m *ui.Menu) {
			m.Item(locales.TilesOpen()).OnClick(func() {
				s.navigate(folderPath(f.ID))
			})
			m.Item(locales.PlayerPlay()).OnClick(func() {
				s.playTrackFolder(f.ID, false)
			})
			m.Item(locales.PlayerShuffle()).OnClick(func() {
				s.playTrackFolder(f.ID, true)
			})
			s.folderFileItems(m, f)
		}, tileExtras{}, func() {
			s.navigate(folderPath(f.ID))
		}, func() {
			s.playTrackFolder(f.ID, false)
		})
}

// playTrackFolder plays the tracks of the folder of id, with those of the
// folders in it, shuffled if shuffle.
func (s *shell) playTrackFolder(id string, shuffle bool) {
	if p, ok := s.svc.LocalFiles.Folder(id); ok && len(p.All) > 0 {
		s.p.PlayAll(p.All, shuffle)
	}
}

// folderFileItems are the items of a folder's menu that reach its files
// on the computer: none of a network share's, which are on its server.
func (s *shell) folderFileItems(m *ui.Menu, f localfiles.TrackFolder) {
	if localfiles.IsShare(f.Path) {
		return
	}
	s.showFolderItem(m, f.Path)
	s.loudnessTagsItem(m, f.ID, f.Name)
}

// showFolderItem shows the folder at path in the file manager, which a
// phone hasn't.
func (s *shell) showFolderItem(m *ui.Menu, path string) {
	if onPhone {
		return
	}
	label := locales.ComputerShowInExplorer()
	switch runtime.GOOS {
	case "darwin":
		label = locales.ComputerShowInFinder()
	case "linux":
		label = locales.ComputerShowInFolder()
	}
	m.Item(label).OnClick(func() {
		mygo.Shell.ShowItemInFolder(path)
	})
}

// folderPage is the page of a folder of the music on this computer: the
// folders in it, then its tracks.
func (s *shell) folderPage(id string) {
	s.pageScroll(func() {
		// Made again as the music on this computer, or the window's width,
		// changes.
		s.island(func() {
			s.localVer.Get()
			s.folderBody(id)
		})
	})
}

func (s *shell) folderBody(id string) {
	p, ok := s.svc.LocalFiles.Folder(id)
	if !ok {
		s.pageHeader(locales.ShellLost(), nil, nil)
		s.nothingHere(locales.ComputerFolderGone())
		return
	}
	s.pageHeader(p.Name, nil, nil)
	facts := texts(folderWhere(p.TrackFolder), locales.LibraryTrackCount(p.Tracks))
	if len(p.All) > 0 && lengthsKnown(p.All) {
		facts = append(facts, fact{text: longDuration(total(p.All))})
	}
	h := headProps{title: p.Name, art: p.Artwork, source: media.SourceFile, facts: facts,
		play:    func() { s.p.PlayAll(p.All, false) },
		shuffle: func() { s.shuffled(p.All) },
	}
	if !onPhone && !localfiles.IsShare(p.Path) {
		h.menu = func(m *ui.Menu) { s.folderFileItems(m, p.TrackFolder) }
	}
	s.collectionHead(h)
	if len(p.Folders) > 0 {
		ui.Column().Style(style.Margin(0, 0, s.lk.sections())).Children(func() {
			s.tileWrap(func() {
				for i, f := range p.Folders {
					s.folderTile("folder-"+count(i), f)
				}
			})
		})
	}
	if len(p.Own) > 0 {
		s.trackList("folder", p.Own, trackListOptions{art: true, album: true, name: locales.TracksOf(p.Name)})
	}
}
