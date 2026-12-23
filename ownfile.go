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
	// TODO(mygo 1.0): this handler changes s.ownFile, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	m.Item(locales.OwnFileMenu()).OnClick(func() {
		s.ownFile = ownFileView{open: true, track: t}
	})
	switch s.svc.LocalFiles.OwnFile(t.ID).Status {
	case localfiles.OwnReady:
		m.Item(locales.OwnFileUseStream()).OnClick(func() {
			s.ownFileStream(t.ID)
		})
	case localfiles.OwnChanged, localfiles.OwnGone:
		m.Item(locales.OwnFileUseStreamGone()).OnClick(func() {
			s.ownFileStream(t.ID)
		})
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
func (s *shell) ownFileDialog() {
	v := &s.ownFile
	if !v.open {
		return
	}
	k := &s.lk
	t := v.track
	s.dialog(&v.open, dialogOptions{key: "own-file", title: locales.OwnFileTitle(t.Title), width: 600}, func() {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(deviceWords(locales.OwnFileAbout, locales.OwnFileAboutDevice)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		if o := s.svc.LocalFiles.OwnFile(t.ID); o.Status != localfiles.OwnNone {
			s.ownFileChosen(o.Path, o.Status)
		}
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep v.query in a *ui.Signal and pass it
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		keyboard(ui.TextInput(&v.query).Key("own-file-find"), fieldFind).Label(deviceWords(locales.CopiesFindLabel, locales.CopiesFindLabelDevice)).
			Placeholder(k.sentence(deviceWords(locales.CopiesFindPlaceholder, locales.CopiesFindPlaceholderDevice))).Style(style.Width(400)).Margin(8, 0, 0)
		found := s.ownFileFound(v)
		ui.Column().Style(style.Gap(4)).Children(func() {
			for i, f := range found {
				s.ownFileChoice(i, f)
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(found) == 0 && strings.TrimSpace(v.query) != "" {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(deviceWords(locales.OwnFileNoMatch, locales.OwnFileNoMatchDevice)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if v.problem != "" {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(v.problem).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger))
		}
	}, func() {
		// TODO(mygo 1.0): this handler changes v.open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.dialogButton("own-file-close", locales.CopiesClose(), true).AutoFocus().OnClick(func() {
			v.open = false
		})
	})
}

// ownFileChosen is the file chosen now, where it is, with Use the stream
// again, and in the danger colour why it doesn't play, when it changed or
// is gone.
func (s *shell) ownFileChosen(path string, status localfiles.OwnStatus) {
	k := &s.lk
	v := &s.ownFile
	// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(k.surface2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("own-file-chosen").Style(style.Gap(12), style.Padding(8, 12), style.Radius(k.radiusSm), style.Background(k.surface2), style.Align(style.Center), style.Margin(8, 0)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.TrackInfoOwnFile()).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted))
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(path).Style(style.FontSize(k.smallSize())).Selectable()
			if status != localfiles.OwnReady {
				// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(locales.OwnFileUseStreamGone()).Style(style.FontSize(k.captionSize()), style.TextColor(k.danger))
			}
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if s.button("own-file-stream", locales.OwnFileUseStream(), false).Disabled(v.busy).Clicked() && !v.busy {
			s.ownFileStream(v.track.ID)
		}
	})
}

// ownFileChoice is a file the search found: its tags, its length, which
// warns when it differs from the song's, and a click chooses it.
func (s *shell) ownFileChoice(i int, f media.Track) {
	k := &s.lk
	v := &s.ownFile
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := s.buttonBase().Style(style.Radius(k.radiusSm), style.Padding(8, 12), style.Justify(style.Start), style.Cursor(style.CursorPointer)).Label(locales.OwnFileChoiceLabel(f.Title, names(f.Artists))).Disabled(v.busy)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.surface2)
	}
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if b.Clicked() && !v.busy {
		id, file := v.track.ID, f.ID
		s.ownFileChange(func() error { return s.svc.LocalFiles.ChooseOwnFile(id, file) })
	}
	b.Children(func() {
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			s.cover("own-file-art-"+count(i), f.Artwork, 40, false)
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(f.Title).Style(style.FontSize(k.bodySize()), style.MaxLines(1))
				line := names(f.Artists)
				if f.Album != nil && f.Album.Name != "" {
					line += " · " + f.Album.Name
				}
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(line).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxLines(1))
				s.ownFileLength(f)
			})
		})
	})
}

// ownFileLength is the length of a file, in the danger colour with the
// song's when they differ by more than 2 s or 1%.
func (s *shell) ownFileLength(f media.Track) {
	k := &s.lk
	if f.DurationMs <= 0 {
		return
	}
	length := clockLength(ms(f.DurationMs))
	song := s.ownFile.track
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if localfiles.LengthDiffers(song.DurationMs, f.DurationMs) {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.OwnFileLengthDiffers(length, clockLength(ms(song.DurationMs)))).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger), style.MaxLines(1))
		return
	}
	// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(length).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.FontFeatures("tnum"), style.MaxLines(1))
}

// ownFilesRow is the switch Use my own files when a stream fails, in
// Settings › Playback › Music on this computer, which a phone's music
// settings have too: on, a file of this computer plays when the stream of
// a YouTube Music or Spotify track fails, or the network is gone and the
// track isn't downloaded, but only when exactly one file is that song.
func (s *shell) ownFilesRow() {
	s.row(locales.OwnFilesTitle(), deviceWords(locales.OwnFilesDesc, locales.OwnFilesDescDevice), func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.OwnFiles).Label(locales.OwnFilesTitle()).Changed() {
			s.save()
		}
	}, "own file local music stream fails offline stand in")
}
