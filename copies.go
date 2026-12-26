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
// song's or a file's; the search of the songs to link; and while a link or
// an unlink is under way, and why the last failed.
type copiesView struct {
	track   media.Track
	query   *ui.Signal[string]
	busy    *ui.Signal[bool]
	problem *ui.Signal[string]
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
		s.submenu(m, locales.CopiesPlayThis(), func(m *ui.Menu) {
			for i, cp := range song.Copies {
				m.Item(labels[i]).OnClick(func() {
					s.p.PlayTracks([]media.Track{cp.Track}, 0)
				})
			}
		})
		if s.mini.win == nil {
			m.Item(copiesLabel(len(song.Copies))).OnClick(func() { s.openCopies(t) })
		}
		return
	}
	if s.mini.win != nil || s.missingFile(t) {
		return
	}
	if _, file := localfiles.PathOf(t.ID); file || ok {
		m.Item(locales.CopiesLink()).OnClick(func() { s.openCopies(t) })
	}
}

// copiesLabel is the item of a song's menu that opens its copies: "2
// copies…".
func copiesLabel(n int) string { return locales.CopiesCount(n) }

// openCopies opens the dialog of the copies of t.
func (s *shell) openCopies(t media.Track) {
	s.copiesSubject().Set(&copiesView{track: t, query: ui.NewSignal(""), busy: ui.NewSignal(false), problem: ui.NewSignal("")})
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

// copiesFound returns the songs of this computer that q finds to link, but
// those of own, the song's.
func (s *shell) copiesFound(q string, own []string) []media.Track {
	var found []media.Track
	if q == "" {
		return nil
	}
	for _, t := range s.svc.LocalFiles.Search(q, 50).Tracks {
		if slices.Contains(own, t.ID) {
			continue
		}
		found = append(found, t)
		if len(found) == copyChoices {
			break
		}
	}
	return found
}

// songCopies are the copies the dialog of copies shows: title is their
// song's, and own the IDs of the song and its copies.
type songCopies struct {
	title  string
	copies []localfiles.Copy
	own    []string
}

// copiesOf returns the copies of the song of t, best first, or t alone, of
// a file without any.
func (s *shell) copiesOf(t media.Track) songCopies {
	c := songCopies{title: t.Title, own: []string{t.ID}}
	song, ok := s.svc.LocalFiles.Song(t.ID)
	if !ok {
		if p, ok := localfiles.PathOf(t.ID); ok {
			c.copies = []localfiles.Copy{{Track: t, Path: p, Best: true}}
		}
		return c
	}
	c.title, c.copies = song.Track.Title, song.Copies
	c.own = append(c.own, song.Track.ID)
	for _, cp := range c.copies {
		c.own = append(c.own, cp.Track.ID)
	}
	return c
}

// copiesDialog shows the copies of a song side by side, best first, the
// one that plays marked, each with Play and Unlink, and a search of the
// songs of this computer to link another.
func (s *shell) copiesDialog() {
	dialogOf(s.copiesSubject(), func(v *copiesView, open *ui.Signal[bool]) {
		k := &s.lk
		now := ui.NewMemoFunc(func() songCopies {
			s.localVer.Get()
			return s.copiesOf(v.track)
		}, nil)
		query := func() string { return strings.TrimSpace(v.query.Get()) }
		found := ui.NewMemoFunc(func() []media.Track { return s.copiesFound(query(), now.Get().own) }, nil)
		s.dialog(open, dialogOptions{key: "copies", title: locales.CopiesTitle(now.Peek().title), width: 600}, func() {
			ui.Text(locales.CopiesAbout()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			ui.Column().Style(style.Gap(8)).Children(func() {
				ui.Dynamic(func() {
					copies := now.Get().copies
					for i, cp := range copies {
						s.copyRow(v, i, cp, len(copies) > 1)
					}
				})
			})
			ui.Text(k.sentence(locales.CopiesLinkAnother())).Style(style.FontSize(k.bodySize()), style.FontWeight(style.Weight(k.leadWeight())), style.Margin(8, 0, 0))
			s.keyboard(ui.TextInput(v.query), fieldFind).Placeholder(k.sentence(deviceWords(locales.CopiesFindPlaceholder, locales.CopiesFindPlaceholderDevice))).
				Key("copies-find").Label(deviceWords(locales.CopiesFindLabel, locales.CopiesFindLabelDevice)).Style(fieldWidth(400))
			ui.Column().Style(style.Gap(4)).Children(func() {
				forEach(found.Get, func(i int, t media.Track) { s.copyChoice(v, i, t) })
			})
			ui.Show(func() bool { return len(found.Get()) == 0 && query() != "" }, func() {
				ui.Text(deviceWords(locales.CopiesNoMatch, locales.CopiesNoMatchDevice)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			})
			s.problemLine(v.problem)
		}, func() {
			s.dialogButton("copies-close", locales.CopiesClose(), true).AutoFocus().OnClick(func() { s.closeDialog(open) })
		})
	})
}

// copyRow is a copy of the dialog of v: what its audio is and where it is,
// marked when it's the one that plays, with Play, and Unlink while its
// song has others.
func (s *shell) copyRow(v *copiesView, i int, cp localfiles.Copy, unlink bool) {
	k := &s.lk
	ui.Row().Key("copy-"+count(i)).Style(style.Gap(12), style.Padding(8, 12), style.Radius(k.radiusSm), style.Background(k.surface2), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Text(copyFormat(cp)).Style(style.FontSize(k.bodySize()), style.SingleLine(true), style.MinWidth(0))
				if cp.Best && unlink {
					ui.Text(locales.CopiesPlays()).Style(style.FontSize(k.captionSize()), style.TextColor(k.accent), style.Padding(0, 6), style.BorderWidth(k.line), style.BorderColor(k.accent), style.Radius(k.radiusSm), style.NoShrink(true))
				}
				if cp.Linked {
					ui.Text(locales.CopiesLinkedByHand()).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.NoShrink(true))
				}
			})
			ui.Text(copyPlace(cp)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
			ui.Text(cp.Path).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted)).Selectable()
		})
		s.button("copy-play-"+count(i), locales.CopiesPlayButton(), false).Label(locales.CopiesPlayThis()).OnClick(func() {
			s.p.PlayTracks([]media.Track{cp.Track}, 0)
		})
		if unlink {
			s.button("copy-unlink-"+count(i), locales.CopiesUnlinkButton(), false).Disabled(v.busy).Label(locales.CopiesUnlinkThis()).OnClick(func() {
				s.copyChange(v, func() error { return s.svc.LocalFiles.Unlink(cp.Track.ID) }, locales.CopiesUnlinked(copyPlace(cp)))
			})
		}
	})
}

// copyChoice is a song the search of the dialog of v found to link as a
// copy.
func (s *shell) copyChoice(v *copiesView, i int, t media.Track) {
	k := &s.lk
	b := s.buttonBase().Key("copy-link-"+count(i)).Style(style.Radius(k.radiusSm), style.Padding(8, 12), style.Justify(style.Start), style.Cursor(style.CursorPointer), s.hover(style.Background(k.surface2))).
		Label(locales.CopiesLinkLabel(t.Title, names(t.Artists))).Disabled(v.busy)
	b.OnClick(func() {
		s.copyChange(v, func() error { return s.svc.LocalFiles.Link([]string{v.track.ID, t.ID}) }, locales.CopiesLinked(t.Title))
	})
	b.Children(func() {
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			s.cover("copy-link-art-"+count(i), t.Artwork, 40, false)
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				ui.Text(t.Title).Style(style.FontSize(k.bodySize()), style.MaxLines(1))
				line := names(t.Artists)
				if t.Album != nil && t.Album.Name != "" {
					line += " · " + t.Album.Name
				}
				ui.Text(line).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxLines(1))
			})
		})
	})
}

// copyChange links or unlinks copies with change, beside the main thread,
// as the index keeps its links in the data folder, then tells done, or in
// the dialog of v why it failed.
func (s *shell) copyChange(v *copiesView, change func() error, done string) {
	v.busy.Set(true)
	v.problem.Set("")
	go func() {
		err := change()
		s.update(func() {
			v.busy.Set(false)
			if err != nil {
				v.problem.Set(sentenceOf(errorText(err)))
				return
			}
			v.query.Set("")
			s.tell(notice(done))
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
	ui.Text(k.sentence(locales.CopiesInfoTitle())).Style(style.FontSize(k.smallSize()), style.FontWeight(style.Weight(k.leadWeight())), style.Margin(8, 0, 0))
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
