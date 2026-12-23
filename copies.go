package main

// Copies of one song on this computer (#340): files of the same title and
// artists, a few seconds apart at most, show once in Library › On this
// computer and in the search, and play their best copy. A song's menu
// tells how many copies it has, which open a dialog that shows them side
// by side, the one that plays marked, to play one, take one out of the
// song, or link another; Play this copy plays one of them. A file without
// copies links one in the same dialog. Track info shows them too.
// internal/localfiles groups them, and internal/app has what was played,
// liked and mixed of them follow the song.

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// copiesView is the dialog of a song's copies: the track it opened of, a
// song's or a file's; the search of the songs to link, and what it found
// of the index's version; and while a link or an unlink is under way, and
// why the last failed.
type copiesView struct {
	open    bool
	track   media.Track
	query   string
	shownQ  string
	version uint64
	found   []media.Track
	busy    bool
	problem string
}

// copyChoices is how many songs the dialog offers to link at once.
const copyChoices = 6

// copyItems are the items of the menu of a song on this computer that
// tell of its copies: Play this copy, of each, and how many it has, which
// opens their dialog; of a file without copies, Link a copy…. The mini
// player's menus have the first only: its window is too small for the
// dialog.
func (s *shell) copyItems(m *ui.Menu, t media.Track) {
	if t.Source != media.SourceFile || t.IsEpisode() {
		return
	}
	song, ok := s.svc.LocalFiles.Song(t.ID)
	if ok && len(song.Copies) > 1 {
		labels := copyLabels(song.Copies)
		m.Submenu(locales.CopiesPlayThis(), func(m *ui.Menu) {
			for i, cp := range song.Copies {
				m.Item(labels[i]).OnClick(func() {
					s.p.PlayTracks([]media.Track{cp.Track}, 0)
				})
			}
		})
		// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
		if s.mini.win == nil && m.Item(copiesLabel(len(song.Copies))).Chosen() {
			s.openCopies(t)
		}
		return
	}
	if s.mini.win != nil || s.missingFile(t) {
		return
	}
	// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
	if _, file := localfiles.PathOf(t.ID); (file || ok) && m.Item(locales.CopiesLink()).Chosen() {
		s.openCopies(t)
	}
}

// copiesLabel is the item of a song's menu that opens its copies: "2
// copies…".
func copiesLabel(n int) string { return locales.CopiesCount(n) }

// openCopies opens the dialog of the copies of t.
func (s *shell) openCopies(t media.Track) {
	s.copies = copiesView{open: true, track: t}
}

// copyFormat tells what a copy's audio is: its kind, and of a lossless
// one its bit depth and sample rate, else its bitrate, as "FLAC · 24-bit
// · 96 kHz" or "MP3 · 320 kbit/s · 44.1 kHz".
func copyFormat(cp localfiles.Copy) string {
	parts := []string{codecLabel(cp.Codec, cp.Path)}
	if cp.Lossless() && cp.BitDepth > 0 {
		parts = append(parts, locales.FormatBitDepth(cp.BitDepth))
	}
	if !cp.Lossless() && cp.Bitrate > 0 {
		parts = append(parts, locales.FormatBitrate(cp.Bitrate))
	}
	if cp.SampleRate > 0 {
		parts = append(parts, kilohertz(cp.SampleRate))
	}
	if cp.Lossless() && cp.BitDepth == 0 && cp.SampleRate == 0 && cp.Bitrate > 0 {
		parts = append(parts, locales.CopiesAboutBitrate(cp.Bitrate))
	}
	return strings.Join(parts, " · ")
}

// codecLabel names a codec as people know its files: the PCM of WAV as
// WAV, and of AIFF, by its file's name, as AIFF.
func codecLabel(codec, path string) string {
	switch codec {
	case "PCM":
		switch strings.ToLower(filepath.Ext(path)) {
		case ".aif", ".aiff", ".aifc":
			return "AIFF"
		}
		return "WAV"
	case "":
		return locales.CopiesAudio()
	}
	return codec
}

// copyPlace tells where a copy is: its album, else its folder's name.
func copyPlace(cp localfiles.Copy) string {
	if cp.Track.Album != nil && cp.Track.Album.Name != "" {
		return cp.Track.Album.Name
	}
	return filepath.Base(filepath.Dir(cp.Path))
}

// copyLabels are the labels of copies in a menu, each its format and its
// place, and its file's name where two would read alike.
func copyLabels(copies []localfiles.Copy) []string {
	base := make([]string, len(copies))
	for i, cp := range copies {
		base[i] = copyFormat(cp) + " · " + copyPlace(cp)
	}
	out := slices.Clone(base)
	for i, l := range base {
		if slices.Index(base, l) != i || slices.Index(base[i+1:], l) >= 0 {
			out[i] = l + " · " + filepath.Base(copies[i].Path)
		}
	}
	return out
}

// copiesFound returns the songs of this computer the search of the dialog
// finds to link, but those of song: searched again only once the search
// or the library changed, not in each frame.
func (s *shell) copiesFound(v *copiesView, own []string) []media.Track {
	ver := s.svc.LocalFiles.Version()
	q := strings.TrimSpace(v.query)
	if v.found != nil && v.shownQ == q && v.version == ver {
		return v.found
	}
	v.shownQ, v.version, v.found = q, ver, []media.Track{}
	if q == "" {
		return v.found
	}
	for _, t := range s.svc.LocalFiles.Search(q, 50).Tracks {
		if slices.Contains(own, t.ID) {
			continue
		}
		v.found = append(v.found, t)
		if len(v.found) == copyChoices {
			break
		}
	}
	return v.found
}

// copiesDialog shows the copies of a song side by side, best first, the
// one that plays marked, each with Play and Unlink, and a search of the
// songs of this computer to link another.
func (s *shell) copiesDialog() {
	v := &s.copies
	if !v.open {
		return
	}
	k := &s.lk
	song, isSong := s.svc.LocalFiles.Song(v.track.ID)
	copies := song.Copies
	title, own := v.track.Title, []string{v.track.ID}
	if isSong {
		title = song.Track.Title
		own = append(own, song.Track.ID)
		for _, cp := range copies {
			own = append(own, cp.Track.ID)
		}
	} else if p, ok := localfiles.PathOf(v.track.ID); ok {
		copies = []localfiles.Copy{{Track: v.track, Path: p, Best: true}}
	}
	s.dialog(&v.open, dialogOptions{key: "copies", title: locales.CopiesTitle(title), width: 600}, func() {
		about := locales.CopiesAbout()
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(about).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		ui.Column().Style(style.Gap(8)).Children(func() {
			for i, cp := range copies {
				s.copyRow(i, cp, len(copies) > 1)
			}
		})
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Text(k.sentence(locales.CopiesLinkAnother())).Style(style.FontSize(k.bodySize()), style.FontWeight(style.Weight(k.leadWeight()))).Margin(8, 0, 0)
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep v.query in a *ui.Signal and pass it
		keyboard(ui.TextInput(&v.query).Key("copies-find"), fieldFind).Label(deviceWords(locales.CopiesFindLabel, locales.CopiesFindLabelDevice)).
			Placeholder(k.sentence(deviceWords(locales.CopiesFindPlaceholder, locales.CopiesFindPlaceholderDevice))).Style(style.Width(400))
		found := s.copiesFound(v, own)
		ui.Column().Style(style.Gap(4)).Children(func() {
			for i, t := range found {
				s.copyChoice(i, t)
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(found) == 0 && strings.TrimSpace(v.query) != "" {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(deviceWords(locales.CopiesNoMatch, locales.CopiesNoMatchDevice)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if v.problem != "" {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(v.problem).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger))
		}
	}, func() {
		// TODO(mygo 1.0): this handler changes v.open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.dialogButton("copies-close", locales.CopiesClose(), true).AutoFocus().OnClick(func() {
			v.open = false
		})
	})
}

// copyRow is a copy of the dialog: what its audio is and where it is,
// marked when it's the one that plays, with Play, and Unlink while its
// song has others.
func (s *shell) copyRow(i int, cp localfiles.Copy, unlink bool) {
	k := &s.lk
	v := &s.copies
	// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(k.surface2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("copy-"+count(i)).Style(style.Gap(12), style.Padding(8, 12), style.Radius(k.radiusSm), style.Background(k.surface2), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(copyFormat(cp)).Style(style.FontSize(k.bodySize()), style.SingleLine(true), style.MinWidth(0))
				if cp.Best && unlink {
					// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(locales.CopiesPlays()).Style(style.FontSize(k.captionSize()), style.TextColor(k.accent), style.Padding(0, 6), style.BorderWidth(1), style.BorderColor(k.accent), style.Radius(k.radiusSm), style.NoShrink(true))
				}
				if cp.Linked {
					// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(locales.CopiesLinkedByHand()).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.NoShrink(true))
				}
			})
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(copyPlace(cp)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
			// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(cp.Path).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted)).Selectable()
		})
		s.button("copy-play-"+count(i), locales.CopiesPlayButton(), false).Label(locales.CopiesPlayThis()).OnClick(func() {
			s.p.PlayTracks([]media.Track{cp.Track}, 0)
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if unlink && s.button("copy-unlink-"+count(i), locales.CopiesUnlinkButton(), false).Disabled(v.busy).
			Label(locales.CopiesUnlinkThis()).Clicked() && !v.busy {
			s.copyChange(func() error { return s.svc.LocalFiles.Unlink(cp.Track.ID) }, locales.CopiesUnlinked(copyPlace(cp)))
		}
	})
}

// copyChoice is a song the search found to link as a copy.
func (s *shell) copyChoice(i int, t media.Track) {
	k := &s.lk
	v := &s.copies
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := s.buttonBase().Style(style.Radius(k.radiusSm), style.Padding(8, 12), style.Justify(style.Start), style.Cursor(style.CursorPointer)).Label(locales.CopiesLinkLabel(t.Title, names(t.Artists))).Disabled(v.busy)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.surface2)
	}
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if b.Clicked() && !v.busy {
		from := v.track.ID
		s.copyChange(func() error { return s.svc.LocalFiles.Link([]string{from, t.ID}) }, locales.CopiesLinked(t.Title))
	}
	b.Children(func() {
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			s.cover("copy-link-art-"+count(i), t.Artwork, 40, false)
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(t.Title).Style(style.FontSize(k.bodySize()), style.MaxLines(1))
				line := names(t.Artists)
				if t.Album != nil && t.Album.Name != "" {
					line += " · " + t.Album.Name
				}
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(line).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxLines(1))
			})
		})
	})
}

// copyChange links or unlinks copies with change, beside the main thread,
// as the index keeps its links in the data folder, then tells done, or in
// the dialog why it failed.
func (s *shell) copyChange(change func() error, done string) {
	v := &s.copies
	v.busy, v.problem = true, ""
	go func() {
		err := change()
		s.update(func() {
			v := &s.copies
			v.busy = false
			if err != nil {
				v.problem = sentenceOf(errorText(err))
				return
			}
			v.query, v.found = "", nil
			s.notes = append(s.notes, notice(done))
		})
	}()
}

// trackCopies shows, in Track info, the copies of a song on this computer
// side by side, the one that plays marked.
func (s *shell) trackCopies(t media.Track, _ app.TrackInfo) {
	if t.Source != media.SourceFile {
		return
	}
	song, ok := s.svc.LocalFiles.Song(t.ID)
	if !ok || len(song.Copies) < 2 {
		return
	}
	k := &s.lk
	// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Text(k.sentence(locales.CopiesInfoTitle())).Style(style.FontSize(k.smallSize()), style.FontWeight(style.Weight(k.leadWeight()))).Margin(8, 0, 0)
	rows := make([]infoRow, len(song.Copies))
	for i, cp := range song.Copies {
		label := locales.CopiesCopyLabel()
		if cp.Best {
			label = locales.CopiesPlays()
		}
		rows[i] = infoRow{label, copyFormat(cp) + " · " + copyPlace(cp) + "\n" + cp.Path, false}
	}
	s.infoRows(rows)
}
