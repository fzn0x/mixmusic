package main

// Exporting tracks (#341): Export… in the menu of a track downloaded or on
// this computer, and in the bar of the tracks selected, asks for a folder
// and writes copies of them there, named "Artist - Title", with their
// tags and cover, beside the main thread, laid out as Export layout asks
// (#550). internal/app's Downloads.Export makes the copies. A toast tells
// how far it came, with Stop, and then how it went, with a way to the
// files. A phone, where no folder can be chosen, has the system's picker
// save each copy instead (exportToPicker).

import (
	"context"
	"errors"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// chooseExportFolder asks the user for the folder to export to, "" when
// they chose none; tests replace it.
var chooseExportFolder = func(s *shell) (string, error) { return s.svc.Downloads.ChooseExportFolder(s.win) }

// exportAlbum reads the page of an album, for the year and the track
// numbers the copies tell; tests replace it.
var exportAlbum = func(s *shell, ctx context.Context, id string) (media.Album, error) {
	return s.svc.Catalog.Album(ctx, id)
}

// exportMemo is whether the tracks selected had any to export, as found
// for the selection of seq, the downloads of kept and the music on this
// computer of local: once for each change, not in each frame.
type exportMemo struct {
	seq, kept, local uint64
	known, any       bool
}

// exportItem is Export… in the menu of a track downloaded or on this
// computer.
func (s *shell) exportItem(m *ui.Menu, t media.Track) {
	// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
	if s.svc.Downloads.Exportable(t) && m.Item(locales.ExportMenu()).Chosen() {
		s.exportTracks([]media.Track{t})
	}
}

func init() { addPickAction(40, (*shell).exportPicked) }

// exportPicked is the bar's Export, while some of the tracks selected are
// downloaded or on this computer.
func (s *shell) exportPicked(tracks []media.Track) {
	e := &s.exports
	if kept, local := s.kept.Version(), s.svc.LocalFiles.Version(); !e.known || e.seq != s.picks.seq || e.kept != kept || e.local != local {
		e.any = false
		for _, t := range tracks {
			if s.svc.Downloads.Exportable(t) {
				e.any = true
				break
			}
		}
		e.seq, e.kept, e.local, e.known = s.picks.seq, kept, local, true
	}
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if e.any && s.button("picks-export", locales.ExportButton(), false).Label(locales.ExportSelected()).Clicked() {
		s.exportTracks(tracks)
	}
}

// exportTracks asks for a folder, and exports there those of tracks that
// are downloaded or on this computer: from the page of a playlist or a
// mix, in a folder of its name while Export layout lays them out by
// playlist. A phone has the picker save each instead, one export at a
// time.
func (s *shell) exportTracks(tracks []media.Track) {
	var out []media.Track
	for _, t := range tracks {
		if s.svc.Downloads.Exportable(t) {
			out = append(out, t)
		}
	}
	if len(out) == 0 {
		s.notes = append(s.notes, notice(deviceWords(locales.ExportOnlyDownloaded, locales.ExportOnlyDownloadedDevice)))
		return
	}
	playlist := s.exportPlaylist()
	if onPhone {
		if !s.phoneExport {
			s.exportToPicker(out, playlist)
		}
		return
	}
	go func() {
		dir, err := chooseExportFolder(s)
		s.update(func() {
			switch {
			case err != nil:
				s.notes = append(s.notes, noticeOf(err))
			case dir != "":
				s.exportTo(out, dir, playlist)
			}
		})
	}()
}

// exportPlaylist is the name of the playlist or the mix whose page shows,
// once it came, or "".
func (s *shell) exportPlaylist() string {
	escaped, ok := strings.CutPrefix(s.router.Path(), "/playlist/")
	id, err := url.PathUnescape(escaped)
	if !ok || err != nil || id == "" {
		return ""
	}
	if p, ok := s.loads["playlist:"+id].(*loaded[media.Playlist]); ok && p.done && p.err == nil {
		return p.value.Title
	}
	return ""
}

// exports numbers the toasts of the exports.
var exports atomic.Int64

// exportNoun names what an export writes: a track by its title, or how
// many.
func exportNoun(tracks []media.Track) string {
	if len(tracks) == 1 {
		return tracks[0].Title
	}
	return locales.ExportTracks(len(tracks))
}

// exportTo writes copies of tracks to dir, beside the main thread, from
// the page of playlist, if any, and tells how it goes: its toast says
// how many tracks were done, with Stop, which ends it before the next.
func (s *shell) exportTo(tracks []media.Track, dir, playlist string) {
	id := "export-" + count(int(exports.Add(1)))
	var stopped atomic.Bool
	stop := func() { stopped.Store(true) }
	// A count has a message of its own, whose words agree with it
	// (#1384); a single track is named by its title.
	title := locales.ExportingTracksTo(len(tracks), dir)
	if len(tracks) == 1 {
		title = locales.ExportingTo(tracks[0].Title, dir)
	}
	s.keyedToasts = append(s.keyedToasts, ui.Toast{ID: id, Title: title, Timeout: -1,
		Action: locales.ExportStop(), OnAction: stop})
	go func() {
		res := s.svc.Downloads.Export(context.Background(), tracks, dir, app.ExportOptions{
			Album:    func(ctx context.Context, id string) (media.Album, error) { return exportAlbum(s, ctx, id) },
			Playlist: playlist,
			Stopped:  stopped.Load,
			Progress: func(done, total int) {
				if done < total {
					s.update(func() {
						s.keyedToasts = append(s.keyedToasts, ui.Toast{ID: id, Title: locales.ExportProgress(done, total), Timeout: -1,
							Action: locales.ExportStop(), OnAction: stop})
					})
				}
			},
		})
		s.update(func() { s.exported(id, tracks, dir, res) })
	}()
}

// exported tells, in the toast of id, how an export of tracks to dir
// went, with a way to the files: how many were exported, there already
// and failed, when some were there, none was exported, or it was
// stopped. A note tells why those that failed did.
func (s *shell) exported(id string, tracks []media.Track, dir string, res app.ExportResult) {
	toast := ui.Toast{ID: id}
	switch {
	case res.Left > 0:
		toast.Title = locales.ExportStoppedSummary(dir, len(res.Files), len(res.There), len(res.Failed))
	case len(res.There) > 0 || len(res.Files) == 0:
		toast.Title = locales.ExportSummary(dir, len(res.Files), len(res.There), len(res.Failed))
	case len(res.Failed) > 0:
		toast.Title = locales.ExportedPartial(len(res.Files), len(tracks), dir)
	case len(tracks) == 1:
		toast.Title = locales.ExportedTo(tracks[0].Title, dir)
	default:
		toast.Title = locales.ExportedTracksTo(len(tracks), dir)
	}
	if files := append(append([]string(nil), res.Files...), res.There...); len(files) > 0 {
		first := files[0]
		toast.Action, toast.OnAction = locales.ExportShow(), func() { showInFolder(first) }
	}
	s.keyedToasts = append(s.keyedToasts, toast)
	switch n := len(res.Failed); {
	case n == 1:
		f := res.Failed[0]
		s.notes = append(s.notes, player.Notice{Message: locales.ExportFailed(f.Track.Title, errorText(f.Err)), Error: true})
	case n > 1:
		f := res.Failed[0]
		s.notes = append(s.notes, player.Notice{Message: locales.ExportFailedSeveral(n, f.Track.Title, errorText(f.Err)), Error: true})
	}
}

// exportToPicker exports tracks on a phone, where no folder can be chosen
// to write to (#1286): each is written, under its export file name, in
// the app's own temporary folder, beside the main thread, and has the
// user choose where a copy of it goes, in the system's picker of places,
// as the backup does (#1229). Once the user cancels a picker, the others
// aren't asked for. The temporary files go as each answer comes. The
// exports share their lookups, so an album's page is asked for once, and
// none after two failed in a row, as when a computer exports them all.
// One runs at a time, and a toast tells which track it is at, with Stop,
// which ends it before the next, as on a computer (#1379).
func (s *shell) exportToPicker(tracks []media.Track, playlist string) {
	s.phoneExport = true
	id := "export-" + count(int(exports.Add(1)))
	var stopped atomic.Bool
	stop := func() { stopped.Store(true) }
	go func() {
		var saved int
		var failed []app.ExportFailure
		lookups := &app.ExportLookups{}
		for i, t := range tracks {
			if stopped.Load() {
				break
			}
			s.update(func() {
				s.keyedToasts = append(s.keyedToasts, ui.Toast{ID: id, Title: locales.ExportProgress(i+1, len(tracks)), Timeout: -1,
					Action: locales.ExportStop(), OnAction: stop})
			})
			kept, canceled, err := s.exportOnePhone(t, playlist, lookups, stopped.Load)
			if err != nil {
				failed = append(failed, app.ExportFailure{Track: t, Err: err})
				continue
			}
			if kept {
				saved++
			}
			if canceled {
				break
			}
		}
		s.update(func() {
			s.phoneExport = false
			s.closeToasts = append(s.closeToasts, id)
			if saved > 0 {
				// A count has a message of its own, whose words agree
				// with it (#1381); a single track is named by its title.
				msg := locales.ExportSavedTracks(saved)
				if len(tracks) == 1 {
					msg = locales.BackupSaved(exportNoun(tracks))
				}
				s.notes = append(s.notes, notice(msg))
			}
			switch n := len(failed); {
			case n == 1:
				f := failed[0]
				s.notes = append(s.notes, player.Notice{Message: locales.ExportFailed(f.Track.Title, errorText(f.Err)), Error: true})
			case n > 1:
				f := failed[0]
				s.notes = append(s.notes, player.Notice{Message: locales.ExportFailedSeveral(n, f.Track.Title, errorText(f.Err)), Error: true})
			}
		})
	}()
}

// exportOnePhone writes the export of t in a temporary folder, going on
// with lookups, hands it to the system's picker, then its .lrc file when
// the settings ask for one (handToPicker), and removes them: whether the
// song was saved, and whether the export ends there, as the user canceled
// a picker or stopped it. Its copy is named as one folder names it,
// "Artist - Title", whatever Export layout asks: the picker saves a file,
// without the folders a layout puts it in (#1379).
func (s *shell) exportOnePhone(t media.Track, playlist string, lookups *app.ExportLookups, stopped func() bool) (saved, canceled bool, err error) {
	dir, err := os.MkdirTemp("", "mixmusic-export-")
	if err != nil {
		return false, false, err
	}
	defer os.RemoveAll(dir)
	res := s.svc.Downloads.Export(context.Background(), []media.Track{t}, dir, app.ExportOptions{
		Album:     func(ctx context.Context, id string) (media.Album, error) { return exportAlbum(s, ctx, id) },
		Playlist:  playlist,
		Lookups:   lookups,
		OneFolder: true,
	})
	if len(res.Failed) > 0 {
		return false, false, res.Failed[0].Err
	}
	files := append(res.Files, res.There...)
	if len(files) == 0 {
		return false, false, errors.New("nothing was written")
	}
	return handToPicker(t, files[0], res.LRC, stopped)
}

// handToPicker hands the copy of t at song to the system's picker, then
// each of its .lrc files: whether the song was saved, and whether the
// export ends there, as the user canceled a picker. A stop, which the
// toast takes while a track is copied, as a picker covers the app, asks
// for no picker after it.
func handToPicker(t media.Track, song string, lrcs []string, stopped func() bool) (saved, ended bool, err error) {
	if stopped() {
		return false, true, nil
	}
	where, err := saveCopy(song, filepath.Base(song))
	if err != nil || where == "" {
		return false, err == nil, err
	}
	for _, lrc := range lrcs {
		if stopped() {
			return true, true, nil
		}
		where, err := saveCopy(lrc, filepath.Base(lrc))
		if err != nil {
			// The song is saved: its lyrics are in its tags all the same.
			log.Printf("mixmusic: saving the .lrc file of %s: %v", t.ID, err)
			continue
		}
		if where == "" {
			return true, true, nil
		}
	}
	return true, false, nil
}
