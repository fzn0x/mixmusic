package main

// Exporting lists (#613): Export the list… in the More menu of a mix, a
// playlist or an album, and on Liked songs, and Export the library… in
// the command palette, which puts every mix and Liked songs in one file:
// CSV, M3U8 or JSON, as the user chooses in the dialog that saves it.
// internal/app's Imports writes them, and a toast tells where, with a
// way to the file. A phone's save dialog leaves its file in the app's own
// temporary folder, out of the user's reach, and offers no format: there
// the menus offer the formats, and the system's save picker takes the
// file (#1285).

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/export"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// exportListItem is Export the list… in a menu of a list of tracks: on a
// phone, the formats to export it as.
func (s *shell) exportListItem(m *ui.Menu, title string, tracks []media.Track) {
	lists := []app.ExportList{{Name: title, Tracks: tracks}}
	if onPhone {
		m.Submenu(locales.PlaylistExportList(), func(m *ui.Menu) { s.exportFormats(m, title, lists) })
		return
	}
	if m.Item(locales.PlaylistExportList()).Chosen() {
		s.exportLists(title, lists)
	}
}

// exportLikedButton is Export the list… on Liked songs: on a phone, its
// menu of the formats to export them as.
func (s *shell) exportLikedButton(c *ui.Context, liked []media.Track) {
	name := locales.RailLikedSongs()
	lists := func() []app.ExportList { return []app.ExportList{{Name: name, Tracks: liked}} }
	b := s.button(c, "liked-export", locales.PlaylistExportList(), false)
	if onPhone {
		s.rowMenu(c, b, "liked-export", func(m *ui.Menu) { s.exportFormats(m, name, lists()) })
		return
	}
	if b.Clicked() {
		s.exportLists(name, lists())
	}
}

// exportFormats fills m with the formats to export lists as, named name,
// on a phone.
func (s *shell) exportFormats(m *ui.Menu, name string, lists []app.ExportList) {
	for _, f := range []struct{ label, ext string }{
		{locales.PlaylistExportCsv(), ".csv"},
		{locales.PlaylistExportM3u(), ".m3u8"},
		{locales.PlaylistExportJson(), ".json"},
	} {
		if m.Item(f.label).Chosen() {
			s.exportListsAs(name, lists, f.ext)
		}
	}
}

// exportLibrary is Export the library…: every mix and Liked songs.
func (s *shell) exportLibrary() {
	s.exportLists(locales.PlaylistExportLibraryName(), s.importsOf().Library())
}

// exportLists asks where to save lists, named name, beside the main
// thread, and saves them there in the format of the file's extension:
// CSV, unless the user chose M3U8 or JSON. A phone saves them as CSV.
func (s *shell) exportLists(name string, lists []app.ExportList) {
	if onPhone {
		s.exportListsAs(name, lists, ".csv")
		return
	}
	win := s.win
	go func() {
		path, err := saveFileDialog(mygo.SaveDialogOptions{Parent: win, Title: locales.PlaylistExportDialog(name),
			DefaultPath: export.Name(nil, name) + ".csv", CreateDirectories: true, Filters: []mygo.FileFilter{
				{Name: locales.PlaylistExportCsv(), Extensions: []string{"csv"}},
				{Name: locales.PlaylistExportM3u(), Extensions: []string{"m3u8"}},
				{Name: locales.PlaylistExportJson(), Extensions: []string{"json"}},
			}})
		if err == nil && path == "" {
			return
		}
		if err == nil {
			switch strings.ToLower(filepath.Ext(path)) {
			case ".csv", ".m3u8", ".m3u", ".json":
			default:
				path += ".csv"
			}
			err = s.importsOf().Export(path, lists)
		}
		s.update(func() {
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
				return
			}
			s.actionToasts = append(s.actionToasts, actionToast{locales.ExportedTo(name, path), locales.ExportShow(),
				func() { showInFolder(path) }})
		})
	}()
}

// exportListsAs saves lists, named name, on a phone, beside the main
// thread, in the format of ext, through the system's save picker.
func (s *shell) exportListsAs(name string, lists []app.ExportList, ext string) {
	file := export.Name(nil, name) + ext
	go func() {
		saved, err := savePhoneCopy(file, func(path string) error { return s.importsOf().Export(path, lists) })
		if err == nil && !saved {
			return
		}
		s.update(func() {
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
				return
			}
			s.notes = append(s.notes, notice(locales.ExportedTo(name, file)))
		})
	}()
}

// savePhoneCopy writes a file named name, as write does, in a temporary
// folder, and has the user choose where a copy of it goes, in the system's
// save picker, as a phone's backup does (#1229): Files on iPhone and iPad,
// the storage access framework on Android. It tells whether the copy was
// saved, not when the user canceled, and removes the temporary file. Call
// it beside the main thread.
func savePhoneCopy(name string, write func(path string) error) (bool, error) {
	dir, err := os.MkdirTemp("", "mixmusic-export-")
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, name)
	if err := write(path); err != nil {
		return false, err
	}
	saved, err := saveCopy(path, name)
	return saved != "", err
}
