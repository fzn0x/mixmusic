package main

// Play my own file… (#680): in the menu of a YouTube Music or Spotify
// track, it opens a search of the music on this computer, to choose the
// file that plays for the song in place of its stream, wherever the song
// shows. Each file shows its length, and a warning when it differs from
// the song's by more than 2 s or 1%. The choice is kept by
// internal/localfiles, which checks the file before it plays: the menu
// says so when it changed or is gone, and Use the stream again takes the
// choice back. On a phone the search is of the phone's own folder of
// music, which its index holds.

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// ownFileView is the dialog of the file chosen for a track: the track it
// opened of; the search of the files to choose; and while a choice is
// under way, and why the last failed.
type ownFileView struct {
	track   media.Track
	query   *ui.Signal[string]
	busy    *ui.Signal[bool]
	problem *ui.Signal[string]
}

// ownFileChoices is how many files the dialog offers at once.
const ownFileChoices = 6

// canOwnFile reports whether a track can play a file of its own: a song of
// YouTube Music or Spotify.
func canOwnFile(t media.Track) bool {
	return (t.Source == media.SourceYouTube || t.Source == media.SourceSpotify) && !t.IsEpisode()
}

// ownFileItems are the items of the menu of a track of a service that
// choose the file that plays for it, and take that choice back: Use the
// stream again says, when the file changed or is gone, that it does. The
// mini player's menus have none: its window is too small for the dialog.
func (s *shell) ownFileItems(m *ui.Menu, t media.Track) {
	if !canOwnFile(t) || s.mini.win != nil {
		return
	}
	m.Item(locales.OwnFileMenu()).OnClick(func() {
		s.ownFileSubject().Set(&ownFileView{track: t, query: ui.NewSignal(""), busy: ui.NewSignal(false), problem: ui.NewSignal("")})
	})
	switch s.svc.LocalFiles.OwnFile(t.ID).Status {
	case localfiles.OwnReady:
		m.Item(locales.OwnFileUseStream()).OnClick(func() {
			s.ownFileStream(nil, t.ID)
		})
	case localfiles.OwnChanged, localfiles.OwnGone:
		m.Item(locales.OwnFileUseStreamGone()).OnClick(func() {
			s.ownFileStream(nil, t.ID)
		})
	}
}

// ownFileStream takes the file chosen for the track of id back, beside the
// main thread, as the index keeps the choices in the data folder. v is the
// dialog that asked, nil for a menu.
func (s *shell) ownFileStream(v *ownFileView, id string) {
	s.ownFileChange(v, func() error { return s.svc.LocalFiles.UseStreamAgain(id) })
}

// ownFileChange changes the choice with change, beside the main thread,
// then closes the dialog of v, or says in it why the change failed.
func (s *shell) ownFileChange(v *ownFileView, change func() error) {
	if v != nil {
		v.busy.Set(true)
		v.problem.Set("")
	}
	go func() {
		err := change()
		s.update(func() {
			if v != nil {
				v.busy.Set(false)
			}
			if err != nil {
				if v != nil {
					v.problem.Set(sentenceOf(errorText(err)))
				}
				s.tell(noticeOf(err))
				return
			}
			if v != nil && showing(s.ownFileSubject(), v) {
				s.ownFileSubject().Set(nil)
			}
		})
	}()
}

// ownFileFound returns the files of this computer that q finds.
func (s *shell) ownFileFound(q string) []media.Track {
	if q == "" {
		return nil
	}
	found := s.svc.LocalFiles.Search(q, ownFileChoices).Tracks
	return found[:min(len(found), ownFileChoices)]
}

// ownFileDialog is the dialog of Play my own file…: the file chosen now,
// with Use the stream again, and a search of the music on this computer.
func (s *shell) ownFileDialog() {
	dialogOf(s.ownFileSubject(), func(v *ownFileView, open *ui.Signal[bool]) {
		k := &s.lk
		t := v.track
		query := func() string { return strings.TrimSpace(v.query.Get()) }
		found := ui.NewMemoFunc(func() []media.Track {
			s.localVer.Get()
			return s.ownFileFound(query())
		}, nil)
		s.dialog(open, dialogOptions{key: "own-file", title: locales.OwnFileTitle(t.Title), width: 600}, func() {
			ui.Text(deviceWords(locales.OwnFileAbout, locales.OwnFileAboutDevice)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			ui.Dynamic(func() {
				s.localVer.Get()
				if o := s.svc.LocalFiles.OwnFile(t.ID); o.Status != localfiles.OwnNone {
					s.ownFileChosen(v, o.Path, o.Status)
				}
			})
			s.keyboard(ui.TextInput(v.query), fieldFind).Placeholder(k.sentence(deviceWords(locales.CopiesFindPlaceholder, locales.CopiesFindPlaceholderDevice))).
				Key("own-file-find").Label(deviceWords(locales.CopiesFindLabel, locales.CopiesFindLabelDevice)).Style(fieldWidth(400), style.Margin(8, 0, 0))
			ui.Column().Style(style.Gap(4)).Children(func() {
				forEach(found.Get, func(i int, f media.Track) { s.ownFileChoice(v, i, f) })
			})
			ui.Show(func() bool { return len(found.Get()) == 0 && query() != "" }, func() {
				ui.Text(deviceWords(locales.OwnFileNoMatch, locales.OwnFileNoMatchDevice)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			})
			s.problemLine(v.problem)
		}, func() {
			s.dialogButton("own-file-close", locales.CopiesClose(), true).AutoFocus().OnClick(func() { s.closeDialog(open) })
		})
	})
}

// ownFileChosen is the file chosen now, where it is, with Use the stream
// again, and in the danger colour why it doesn't play, when it changed or
// is gone.
func (s *shell) ownFileChosen(v *ownFileView, path string, status localfiles.OwnStatus) {
	k := &s.lk
	ui.Row().Key("own-file-chosen").Style(style.Gap(12), style.Padding(8, 12), style.Radius(k.radiusSm), style.Background(k.surface2), style.Align(style.Center), style.Margin(8, 0)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(locales.TrackInfoOwnFile()).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted))
			ui.Text(path).Style(style.FontSize(k.smallSize())).Selectable()
			if status != localfiles.OwnReady {
				ui.Text(locales.OwnFileUseStreamGone()).Style(style.FontSize(k.captionSize()), style.TextColor(k.danger))
			}
		})
		s.button("own-file-stream", locales.OwnFileUseStream(), false).Disabled(v.busy).OnClick(func() { s.ownFileStream(v, v.track.ID) })
	})
}

// ownFileChoice is a file the search of the dialog of v found: its tags,
// its length, which warns when it differs from the song's, and a click
// chooses it.
func (s *shell) ownFileChoice(v *ownFileView, i int, f media.Track) {
	k := &s.lk
	b := s.buttonBase().Key("own-file-choice-"+count(i)).Style(style.Radius(k.radiusSm), style.Padding(8, 12), style.Justify(style.Start), style.Cursor(style.CursorPointer), s.hover(style.Background(k.surface2))).
		Label(locales.OwnFileChoiceLabel(f.Title, names(f.Artists))).Disabled(v.busy)
	b.OnClick(func() {
		s.ownFileChange(v, func() error { return s.svc.LocalFiles.ChooseOwnFile(v.track.ID, f.ID) })
	})
	b.Children(func() {
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			s.cover("own-file-art-"+count(i), f.Artwork, 40, false)
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				ui.Text(f.Title).Style(style.FontSize(k.bodySize()), style.MaxLines(1))
				line := names(f.Artists)
				if f.Album != nil && f.Album.Name != "" {
					line += " · " + f.Album.Name
				}
				ui.Text(line).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxLines(1))
				s.ownFileLength(v.track, f)
			})
		})
	})
}

// ownFileLength is the length of a file, in the danger colour with that of
// song when they differ by more than 2 s or 1%.
func (s *shell) ownFileLength(song, f media.Track) {
	k := &s.lk
	if f.DurationMs <= 0 {
		return
	}
	length := clockLength(ms(f.DurationMs))
	if localfiles.LengthDiffers(song.DurationMs, f.DurationMs) {
		ui.Text(locales.OwnFileLengthDiffers(length, clockLength(ms(song.DurationMs)))).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger), style.MaxLines(1))
		return
	}
	ui.Text(length).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.FontFeatures("tnum"), style.MaxLines(1))
}

// ownFilesRow is the switch Use my own files when a stream fails, in
// Settings › Playback › Music on this computer, which a phone's music
// settings have too: on, a file of this computer plays when the stream of
// a YouTube Music or Spotify track fails, or the network is gone and the
// track isn't downloaded, but only when exactly one file is that song.
func (s *shell) ownFilesRow() {
	s.row(locales.OwnFilesTitle(), deviceWords(locales.OwnFilesDesc, locales.OwnFilesDescDevice), func() {
		s.toggle(func(p *settings.Settings) *bool { return &p.OwnFiles }, locales.OwnFilesTitle()).Key("own-files")
	}, "own file local music stream fails offline stand in")
}
