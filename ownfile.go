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

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// ownFileView is the dialog of the file chosen for a track: the track it
// opened of; the search of the files to choose, and what it found of the
// index's version; and while a choice is under way, and why the last
// failed.
type ownFileView struct {
	open    bool
	track   media.Track
	query   string
	shownQ  string
	version uint64
	found   []media.Track
	busy    bool
	problem string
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
	if m.Item(locales.OwnFileMenu()).Chosen() {
		s.ownFile = ownFileView{open: true, track: t}
	}
	switch s.svc.LocalFiles.OwnFile(t.ID).Status {
	case localfiles.OwnReady:
		if m.Item(locales.OwnFileUseStream()).Chosen() {
			s.ownFileStream(t.ID)
		}
	case localfiles.OwnChanged, localfiles.OwnGone:
		if m.Item(locales.OwnFileUseStreamGone()).Chosen() {
			s.ownFileStream(t.ID)
		}
	}
}

// ownFileStream takes the file chosen for the track of id back, beside the
// main thread, as the index keeps the choices in the data folder.
func (s *shell) ownFileStream(id string) {
	s.ownFileChange(func() error { return s.svc.LocalFiles.UseStreamAgain(id) })
}

// ownFileChange changes the choice with change, beside the main thread,
// then closes the dialog, or says in it why the change failed.
func (s *shell) ownFileChange(change func() error) {
	v := &s.ownFile
	v.busy, v.problem = true, ""
	go func() {
		err := change()
		s.update(func() {
			v := &s.ownFile
			v.busy = false
			if err != nil {
				v.problem = sentenceOf(errorText(err))
				s.notes = append(s.notes, noticeOf(err))
				return
			}
			v.open = false
			v.query, v.found = "", nil
		})
	}()
}

// ownFileFound returns the files of this computer the search of the dialog
// finds: searched again only once the search or the library changed, not
// in each frame.
func (s *shell) ownFileFound(v *ownFileView) []media.Track {
	ver := s.svc.LocalFiles.Version()
	q := strings.TrimSpace(v.query)
	if v.found != nil && v.shownQ == q && v.version == ver {
		return v.found
	}
	v.shownQ, v.version, v.found = q, ver, []media.Track{}
	if q == "" {
		return v.found
	}
	v.found = append(v.found, s.svc.LocalFiles.Search(q, ownFileChoices).Tracks...)
	if len(v.found) > ownFileChoices {
		v.found = v.found[:ownFileChoices]
	}
	return v.found
}

// ownFileDialog is the dialog of Play my own file…: the file chosen now,
// with Use the stream again, and a search of the music on this computer.
func (s *shell) ownFileDialog(c *ui.Context) {
	v := &s.ownFile
	if !v.open {
		return
	}
	k := &s.lk
	t := v.track
	s.dialog(c, &v.open, dialogOptions{key: "own-file", title: locales.OwnFileTitle(t.Title), width: 600}, func() {
		ui.Text(c, deviceWords(locales.OwnFileAbout, locales.OwnFileAboutDevice)).FontSize(k.smallSize()).TextColor(k.muted)
		if o := s.svc.LocalFiles.OwnFile(t.ID); o.Status != localfiles.OwnNone {
			s.ownFileChosen(c, o.Path, o.Status)
		}
		keyboard(ui.TextInput(c.Key("own-file-find"), &v.query), fieldFind).Label(deviceWords(locales.CopiesFindLabel, locales.CopiesFindLabelDevice)).
			Placeholder(k.sentence(deviceWords(locales.CopiesFindPlaceholder, locales.CopiesFindPlaceholderDevice))).Width(400).Margin(8, 0, 0)
		found := s.ownFileFound(v)
		ui.Column(c).Gap(4).Children(func() {
			for i, f := range found {
				s.ownFileChoice(c, i, f)
			}
		})
		if len(found) == 0 && strings.TrimSpace(v.query) != "" {
			ui.Text(c, deviceWords(locales.OwnFileNoMatch, locales.OwnFileNoMatchDevice)).FontSize(k.smallSize()).TextColor(k.muted)
		}
		if v.problem != "" {
			ui.Text(c, v.problem).FontSize(k.smallSize()).TextColor(k.danger)
		}
	}, func() {
		if s.dialogButton(c, "own-file-close", locales.CopiesClose(), true).AutoFocus().Clicked() {
			v.open = false
		}
	})
}

// ownFileChosen is the file chosen now, where it is, with Use the stream
// again, and in the danger colour why it doesn't play, when it changed or
// is gone.
func (s *shell) ownFileChosen(c *ui.Context, path string, status localfiles.OwnStatus) {
	k := &s.lk
	v := &s.ownFile
	ui.Row(c.Key("own-file-chosen")).Gap(12).Padding(8, 12).Radius(k.radiusSm).Background(k.surface2).AlignItems(ui.Center).Margin(8, 0).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, locales.TrackInfoOwnFile()).FontSize(k.captionSize()).TextColor(k.muted)
			ui.Text(c, path).FontSize(k.smallSize()).Selectable()
			if status != localfiles.OwnReady {
				ui.Text(c, locales.OwnFileUseStreamGone()).FontSize(k.captionSize()).TextColor(k.danger)
			}
		})
		if s.button(c, "own-file-stream", locales.OwnFileUseStream(), false).Disabled(v.busy).Clicked() && !v.busy {
			s.ownFileStream(v.track.ID)
		}
	})
}

// ownFileChoice is a file the search found: its tags, its length, which
// warns when it differs from the song's, and a click chooses it.
func (s *shell) ownFileChoice(c *ui.Context, i int, f media.Track) {
	k := &s.lk
	v := &s.ownFile
	b := s.buttonBase(c.Key("own-file-choice-"+count(i))).Radius(k.radiusSm).Padding(8, 12).Justify(ui.Start).
		Cursor(ui.CursorPointer).Label(locales.OwnFileChoiceLabel(f.Title, names(f.Artists))).Disabled(v.busy)
	if b.Hovered() {
		b.Background(k.surface2)
	}
	if b.Clicked() && !v.busy {
		id, file := v.track.ID, f.ID
		s.ownFileChange(func() error { return s.svc.LocalFiles.ChooseOwnFile(id, file) })
	}
	b.Children(func() {
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			s.cover(c, "own-file-art-"+count(i), f.Artwork, 40, false)
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				ui.Text(c, f.Title).FontSize(k.bodySize()).MaxLines(1)
				line := names(f.Artists)
				if f.Album != nil && f.Album.Name != "" {
					line += " · " + f.Album.Name
				}
				ui.Text(c, line).FontSize(k.smallSize()).TextColor(k.muted).MaxLines(1)
				s.ownFileLength(c, f)
			})
		})
	})
}

// ownFileLength is the length of a file, in the danger colour with the
// song's when they differ by more than 2 s or 1%.
func (s *shell) ownFileLength(c *ui.Context, f media.Track) {
	k := &s.lk
	if f.DurationMs <= 0 {
		return
	}
	length := clockLength(ms(f.DurationMs))
	song := s.ownFile.track
	if localfiles.LengthDiffers(song.DurationMs, f.DurationMs) {
		ui.Text(c, locales.OwnFileLengthDiffers(length, clockLength(ms(song.DurationMs)))).FontSize(k.smallSize()).TextColor(k.danger).MaxLines(1)
		return
	}
	ui.Text(c, length).FontSize(k.smallSize()).TextColor(k.muted).FontFeatures("tnum").MaxLines(1)
}

// ownFilesRow is the switch Use my own files when a stream fails, in
// Settings › Playback › Music on this computer, which a phone's music
// settings have too: on, a file of this computer plays when the stream of
// a YouTube Music or Spotify track fails, or the network is gone and the
// track isn't downloaded, but only when exactly one file is that song.
func (s *shell) ownFilesRow(c *ui.Context) {
	s.row(c, locales.OwnFilesTitle(), deviceWords(locales.OwnFilesDesc, locales.OwnFilesDescDevice), func() {
		if s.switchOf(c.Key("own-files"), &s.set.OwnFiles).Label(locales.OwnFilesTitle()).Changed() {
			s.save()
		}
	}, "own file local music stream fails offline stand in")
}
