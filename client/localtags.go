package main

// Editing the tags of the music on this computer (#339): Edit info… and
// Move to album… in the menu of a song on this computer, and Edit album…
// in the menu of an album of it. Each opens its dialog once MixMusic knows
// it can change the files: a file that is read-only, in a folder it can't
// write in, or of a kind whose tags it doesn't write, as WAV, says so
// instead. internal/app's LocalFiles writes each file safely, has the
// library read it again at once, and the queue show it.

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/tagwrite"
	"github.com/fzn0x/mixmusic/locales"
)

// tagDialogs are the dialogs that change tags, and seq counts their
// openings, so that what a write tells once it's done goes to the dialog
// that asked for it, if it's still open.
type tagDialogs struct {
	edit tagEditor
	move albumMover
	seq  int
}

// tagForm is the text of the fields of Edit info… and Edit album….
type tagForm struct {
	title, artists, album, albumArtists, track, disc, year, genre string
}

// tagInputs are the texts of the form's fields, as the user edits them.
type tagInputs struct {
	title, artists, album, albumArtists, track, disc, year, genre *ui.Signal[string]
}

// inputsOf are the fields of the form f.
func inputsOf(f tagForm) tagInputs {
	text := ui.NewSignal[string]
	return tagInputs{text(f.title), text(f.artists), text(f.album), text(f.albumArtists), text(f.track), text(f.disc), text(f.year), text(f.genre)}
}

// form is what the fields hold.
func (in tagInputs) form() tagForm {
	return tagForm{in.title.Peek(), in.artists.Peek(), in.album.Peek(), in.albumArtists.Peek(), in.track.Peek(), in.disc.Peek(), in.year.Peek(), in.genre.Peek()}
}

// tagCovering is the cover the files of a dialog are to hold, which url
// shows, nil for none, and set once the user chose another or took it
// away.
type tagCovering struct {
	picture *tagwrite.Picture
	url     string
	set     bool
}

// tagEditor is the dialog of Edit info… of a song, or of Edit album…: the
// songs it changes, by their IDs, and the name it gives them; the album
// they were on, which its page may show; the form, and as the files had
// it; the cover; and while it writes, how many songs it wrote, and why the
// last save failed. openTags opens it.
type tagEditor struct {
	album   bool
	ids     []string
	name    string
	from    string
	form    tagInputs
	was     tagForm
	cover   *ui.Signal[tagCovering]
	saving  *ui.Signal[bool]
	done    *ui.Signal[int]
	problem *ui.Signal[string]
}

// openTags opens the dialog of e, whose ids, name, was and the like are
// set, with form in its fields, and the cover the files hold, which
// coverURL shows.
func (s *shell) openTags(e *tagEditor, form tagForm, cover *tagwrite.Picture, coverURL string) {
	e.form = inputsOf(form)
	e.cover = ui.NewSignal(tagCovering{picture: cover, url: coverURL})
	e.saving, e.done, e.problem = ui.NewSignal(false), ui.NewSignal(0), ui.NewSignal("")
	s.tagsSubject().Set(e)
}

// albumMover is the dialog of Move to album…: the song it moves, the
// search of the albums, the one chosen, by its ID, "" while the search
// names a new one, what moving there writes besides, and while it writes,
// why the last move failed.
type albumMover struct {
	track   media.Track
	query   *ui.Signal[string]
	chosen  *ui.Signal[string]
	note    *ui.Signal[string]
	saving  *ui.Signal[bool]
	problem *ui.Signal[string]
}

// moveChoices is how many albums Move to album… shows at once.
const moveChoices = 8

// tagItems are the items of the menu of a song on this computer that
// change its tags. The mini player has none: its window is too small for
// their dialogs.
func (s *shell) tagItems(m *ui.Menu, t media.Track) {
	if s.mini.win != nil || t.Source != media.SourceFile {
		return
	}
	m.Item(locales.LocalTagsEditInfoItem()).OnClick(func() {
		s.editInfo(t)
	})
	m.Item(locales.LocalTagsMoveToAlbumItem()).OnClick(func() {
		s.moveToAlbum(t)
	})
}

// editAlbumOf is Edit album… in the menu of the page of an album on this
// computer, of its tracks.
func (s *shell) editAlbumOf(m *ui.Menu, source media.Source, tracks []media.Track) {
	if source != media.SourceFile || len(tracks) == 0 || tracks[0].Album == nil {
		return
	}
	s.editAlbumItem(m, media.Album{ID: tracks[0].Album.ID, Source: source})
}

// editAlbumItem is Edit album… in the menu of an album on this computer,
// but one of a cue sheet, which tells its tags.
func (s *shell) editAlbumItem(m *ui.Menu, a media.Album) {
	if s.mini.win != nil || a.Source != media.SourceFile || s.svc.LocalFiles.OfSheet(a.ID) {
		return
	}
	m.Item(locales.LocalTagsEditAlbumItem()).OnClick(func() {
		s.editAlbum(a.ID)
	})
}

// editInfo reads the tags of the file of t, beside the main thread, and
// opens Edit info… with them, or tells why they can't be changed.
func (s *shell) editInfo(t media.Track) {
	go func() {
		ft, err := s.svc.LocalFiles.EditableTags(t.ID)
		s.update(func() {
			if err != nil {
				s.tell(noticeOf(err))
				return
			}
			form := formOf(ft.Tags)
			from := ""
			if t.Album != nil {
				from = t.Album.ID
			}
			s.openTags(&tagEditor{ids: []string{t.ID}, name: t.Title, from: from, was: form}, form, ft.Tags.Cover, ft.CoverURL)
		})
	}()
}

// editAlbum reads the album of id and the tags its songs share, beside
// the main thread, and opens Edit album… with them, or tells why its
// songs can't be changed.
func (s *shell) editAlbum(id string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		a, err := s.svc.Catalog.Album(ctx, id)
		var ids []string
		for _, t := range a.Tracks {
			ids = append(ids, t.ID)
		}
		if err == nil && len(ids) == 0 {
			err = errors.New(locales.LocalTagsNoSongs())
		}
		if err == nil {
			err = s.svc.LocalFiles.Editable(ids)
		}
		var tags tagwrite.Tags
		url := ""
		if err == nil {
			ft, ferr := s.svc.LocalFiles.AlbumTags(a)
			tags, url, err = ft.Tags, ft.CoverURL, ferr
		}
		s.update(func() {
			if err != nil {
				s.tell(noticeOf(err))
				return
			}
			form := formOf(tags)
			s.openTags(&tagEditor{album: true, ids: ids, name: a.Title, from: id, was: form}, form, tags.Cover, url)
		})
	}()
}

// formOf is the form of tags: several artists apart by "; ".
func formOf(t tagwrite.Tags) tagForm {
	number := func(n int) string {
		if n == 0 {
			return ""
		}
		return strconv.Itoa(n)
	}
	return tagForm{title: t.Title, artists: strings.Join(t.Artists, "; "), album: t.Album,
		albumArtists: strings.Join(t.AlbumArtists, "; "), track: number(t.Track), disc: number(t.Disc),
		year: number(t.Year), genre: t.Genre}
}

// tags reads the form back: the tags of the fields that differ from was,
// which a save writes, or why it can't be saved.
func (f tagForm) tags(was tagForm) (tagwrite.Tags, tagwrite.Fields, error) {
	var t tagwrite.Tags
	var fields tagwrite.Fields
	differs := func(a, b string) bool { return strings.TrimSpace(a) != strings.TrimSpace(b) }
	number := func(s string, bad func(least, most int) string, least, most int) (int, error) {
		s = strings.TrimSpace(s)
		if s == "" {
			return 0, nil
		}
		n, err := strconv.Atoi(s)
		if err != nil || n < least || n > most {
			return 0, errors.New(bad(least, most))
		}
		return n, nil
	}
	if differs(f.title, was.title) {
		t.Title, fields = strings.TrimSpace(f.title), fields|tagwrite.Title
	}
	if differs(f.artists, was.artists) {
		t.Artists, fields = splitNames(f.artists), fields|tagwrite.Artists
	}
	if differs(f.album, was.album) {
		t.Album, fields = strings.TrimSpace(f.album), fields|tagwrite.Album
	}
	if differs(f.albumArtists, was.albumArtists) {
		t.AlbumArtists, fields = splitNames(f.albumArtists), fields|tagwrite.AlbumArtists
	}
	var err error
	if differs(f.track, was.track) {
		if t.Track, err = number(f.track, locales.LocalTagsTrackRange, 1, 9999); err != nil {
			return t, 0, err
		}
		fields |= tagwrite.Track
	}
	if differs(f.disc, was.disc) {
		if t.Disc, err = number(f.disc, locales.LocalTagsDiscRange, 1, 9999); err != nil {
			return t, 0, err
		}
		fields |= tagwrite.Disc
	}
	if differs(f.year, was.year) {
		if t.Year, err = number(f.year, locales.LocalTagsYearRange, 1000, 9999); err != nil {
			return t, 0, err
		}
		fields |= tagwrite.Year
	}
	if differs(f.genre, was.genre) {
		t.Genre, fields = strings.TrimSpace(f.genre), fields|tagwrite.Genre
	}
	return t, fields, nil
}

// splitNames are the names of a field of several, apart by ";".
func splitNames(s string) []string {
	var out []string
	for _, n := range strings.Split(s, ";") {
		if n = strings.TrimSpace(n); n != "" {
			out = append(out, n)
		}
	}
	return out
}

// tagDialog shows Edit info… or Edit album…, over the window. A click
// outside it does nothing while it writes.
func (s *shell) tagDialog() {
	dialogOf(s.tagsSubject(), func(e *tagEditor, open *ui.Signal[bool]) {
		k := &s.lk
		title, about := locales.LocalTagsEditInfoTitle(), locales.LocalTagsAboutSong(e.name)
		if e.album {
			title, about = locales.LocalTagsEditAlbumTitle(), locales.LocalTagsAboutAlbum(len(e.ids), e.name)
		}
		save := func() {
			if !e.saving.Peek() {
				s.saveTags(e)
			}
		}
		s.dialog(open, dialogOptions{key: "tags", title: title, width: 560, busy: e.saving.Get}, func() {
			ui.Text(about).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted))
			ui.Column().Style(style.Gap(12)).Children(func() {
				field := func(key, label string, value *ui.Signal[string], width float32, focus bool) {
					ui.Row().Style(style.Gap(16), style.Align(style.Center), s.stacked(4)).Children(func() {
						ui.Text(label).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Width(k.wide(112)), style.NoShrink(true))
						in := ui.TextInput(value).OnSubmit(save)
						s.field(in.Element).Key("tags-"+key).Label(label).Style(style.Width(width), style.Shrink(1), style.MinWidth(0))
						if focus {
							in.AutoFocus()
						}
					})
				}
				if !e.album {
					field("title", locales.LocalTagsTitle(), e.form.title, 360, true)
					field("artists", locales.LocalTagsArtists(), e.form.artists, 360, false)
				}
				field("album", locales.LocalTagsAlbum(), e.form.album, 360, e.album)
				field("album-artists", locales.LocalTagsAlbumArtist(), e.form.albumArtists, 360, false)
				ui.Text(locales.LocalTagsSeparate()).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.MarginStart(128))
				if !e.album {
					field("track", locales.LocalTagsTrack(), e.form.track, 96, false)
					field("disc", locales.LocalTagsDisc(), e.form.disc, 96, false)
				}
				field("year", locales.LocalTagsYear(), e.form.year, 96, false)
				if !e.album {
					field("genre", locales.LocalTagsGenre(), e.form.genre, 360, false)
				}
				s.tagCover(e)
			})
			s.problemLine(e.problem)
		}, func() {
			s.dialogButton("tags-cancel", locales.LibraryCancel(), false).Disabled(e.saving).OnClick(func() { s.closeDialog(open) })
			// The button names what it does: how far the writing came.
			ui.DynamicOn(func() string {
				switch {
				case !e.saving.Get():
					return locales.LibrarySave()
				case len(e.ids) > 1:
					return locales.LocalTagsSavingCount(e.done.Get()+1, len(e.ids))
				}
				return locales.LocalTagsSaving()
			}, func(label string) {
				s.dialogButton("tags-save", label, true).Disabled(e.saving).OnClick(save)
			})
		})
	})
}

// tagCover is the cover of the dialog of e: the one the files are to
// hold, a way to choose another, and one to take it away.
func (s *shell) tagCover(e *tagEditor) {
	k := &s.lk
	some := func() bool { return e.cover.Get().picture != nil }
	ui.Row().Style(style.Gap(16), style.Align(style.Center)).Children(func() {
		ui.Text(locales.LocalTagsCover()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Width(k.wide(112)), style.NoShrink(true))
		ui.DynamicOn(e.cover.Get, func(cv tagCovering) {
			if cv.picture != nil {
				s.cover("tags-cover-art", []media.Image{{URL: cv.url}}, 72, false)
			} else {
				ui.Text(locales.LocalTagsNone()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			}
		})
		ui.Column().Style(style.Gap(8)).Children(func() {
			s.dialogButton("tags-cover-choose", locales.LocalTagsChooseImage(), false).Disabled(e.saving).OnClick(func() { s.chooseTagCover(e) })
			ui.Show(some, func() {
				s.dialogButton("tags-cover-remove", locales.LocalTagsRemoveCover(), false).Disabled(e.saving).OnClick(func() {
					e.cover.Set(tagCovering{set: true})
				})
			})
		})
	})
}

// chooseTagCover asks for an image file, beside the main thread, which the
// dialog of e then shows as the cover to write: a JPEG or PNG image of at
// most 10 MB.
func (s *shell) chooseTagCover(e *tagEditor) {
	win := s.win
	go func() {
		paths, err := openFileDialog(mygo.OpenDialogOptions{Parent: win, Title: locales.LocalTagsChooseCoverTitle(),
			Filters: []mygo.FileFilter{{Name: locales.LocalTagsImages(), Extensions: []string{"jpg", "jpeg", "png"}}}})
		if err == nil && len(paths) == 0 {
			return
		}
		var pic tagwrite.Picture
		url := ""
		if err == nil {
			pic, url, err = s.svc.LocalFiles.CoverOf(paths[0])
		}
		s.update(func() {
			if !showing(s.tagsSubject(), e) {
				return
			}
			if err != nil {
				e.problem.Set(locales.LocalTagsBadImage(errorText(err)))
				return
			}
			e.cover.Set(tagCovering{picture: &pic, url: url, set: true})
			e.problem.Set("")
		})
	}()
}

// saveTags writes what the dialog of e changed, beside the main thread:
// the fields that differ from those the files had.
func (s *shell) saveTags(e *tagEditor) {
	t, fields, err := e.form.form().tags(e.was)
	if err != nil {
		e.problem.Set(errorText(err))
		return
	}
	if cv := e.cover.Peek(); cv.set {
		t.Cover, fields = cv.picture, fields|tagwrite.Cover
	}
	if fields == 0 {
		s.tagsSubject().Set(nil)
		return
	}
	e.saving.Set(true)
	e.done.Set(0)
	e.problem.Set("")
	ids, name := e.ids, e.name
	go func() {
		n, err := s.svc.LocalFiles.EditTags(ids, t, fields, func(done int) {
			s.update(func() { e.done.Set(done) })
		})
		s.update(func() {
			mine := showing(s.tagsSubject(), e)
			e.saving.Set(false)
			if n > 0 {
				s.retagged(ids, e.from)
			}
			switch {
			case err != nil && mine:
				problem := sentenceOf(errorText(err))
				if n > 0 {
					problem = locales.LocalTagsSavedSome(n, len(ids), problem)
				}
				e.problem.Set(problem)
				return
			case err != nil:
				s.tell(noticeOf(err))
				return
			}
			if mine {
				s.tagsSubject().Set(nil)
			}
			if e.album {
				s.tell(notice(locales.LocalTagsSavedAlbum(name, n)))
			} else {
				s.tell(notice(locales.LocalTagsSavedTags(name)))
			}
		})
	}()
}

// sentenceOf is text as a sentence: its first letter capital, and a full
// stop at its end.
func sentenceOf(text string) string {
	if text == "" {
		return text
	}
	r, n := utf8.DecodeRuneInString(text)
	text = string(unicode.ToUpper(r)) + text[n:]
	if !strings.HasSuffix(text, ".") {
		text += "."
	}
	return text
}

// retagged has the pages shown take in the songs of ids whose tags
// changed: the albums and artists of this computer ask the library again,
// and the page of the album from, which they were on, shows the album
// they're on now, should it have gone.
func (s *shell) retagged(ids []string, from string) {
	for key := range s.shownKeys() {
		if strings.HasPrefix(key, "album:"+string(media.SourceFile)+":") || strings.HasPrefix(key, "artist:"+string(media.SourceFile)+":") {
			s.refetch(key)
		}
	}
	if from == "" || s.router.Path() != albumPath(from) {
		return
	}
	if slices.ContainsFunc(s.svc.LocalFiles.Albums(), func(a media.Album) bool { return a.ID == from }) {
		return
	}
	for _, t := range s.svc.LocalFiles.Tracks() {
		if t.ID == ids[0] && t.Album != nil {
			s.navigate(albumPath(t.Album.ID))
			return
		}
	}
}

// moveToAlbum opens Move to album… of t, once MixMusic knows it can
// change its file, beside the main thread, or tells why it can't.
func (s *shell) moveToAlbum(t media.Track) {
	go func() {
		err := s.svc.LocalFiles.Editable([]string{t.ID})
		s.update(func() {
			if err != nil {
				s.tell(noticeOf(err))
				return
			}
			text := ui.NewSignal[string]
			s.moveSubject().Set(&albumMover{track: t, query: text(""), chosen: text(""), note: text(""), problem: text(""), saving: ui.NewSignal(false)})
		})
	}()
}

// moveFound returns the albums of the library that query finds, but the one
// t is on, and those of cue sheets alone, which a file can't join.
func (s *shell) moveFound(t media.Track, query string) []media.Album {
	var found []media.Album
	words := strings.Fields(fold(query))
	for _, a := range s.svc.LocalFiles.Albums() {
		if t.Album != nil && a.ID == t.Album.ID {
			continue
		}
		text := fold(a.Title + " " + names(a.Artists))
		if !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(text, w) }) && s.svc.LocalFiles.HoldsFiles(a.ID) {
			found = append(found, a)
			if len(found) == moveChoices {
				break
			}
		}
	}
	return found
}

// moveDialog shows Move to album…: a search of the library's albums, those
// it finds, of which the user chooses one, or a new album the search
// names. A click outside it does nothing while it writes.
func (s *shell) moveDialog() {
	dialogOf(s.moveSubject(), func(mv *albumMover, open *ui.Signal[bool]) {
		k := &s.lk
		found := ui.NewMemoFunc(func() []media.Album {
			s.localVer.Get()
			return s.moveFound(mv.track, mv.query.Get())
		}, nil)
		// The album chosen goes once the search finds it no more.
		ui.WatchFunc(found.Get, func(now, _ []media.Album) {
			if id := mv.chosen.Peek(); id != "" && !slices.ContainsFunc(now, func(a media.Album) bool { return a.ID == id }) {
				mv.chosen.Set("")
				mv.note.Set("")
			}
		}, nil)
		named := func() bool { return strings.TrimSpace(mv.query.Get()) != "" }
		ready := func() bool { return !mv.saving.Get() && (mv.chosen.Get() != "" || named()) }
		move := func() {
			if ui.Untrack(ready) {
				s.moveSong(mv, found.Peek())
			}
		}
		s.dialog(open, dialogOptions{key: "move-album", title: locales.LocalTagsMoveTitle(), width: 520, busy: mv.saving.Get}, func() {
			ui.Text(deviceWords(func() string { return locales.LocalTagsMoveAbout(mv.track.Title) }, func() string { return locales.LocalTagsMoveAboutDevice(mv.track.Title) })).
				Style(style.FontSize(k.bodySize()), style.TextColor(k.muted))
			s.keyboard(ui.TextInput(mv.query), fieldFind).Placeholder(k.sentence(locales.LocalTagsFindAlbum())).OnSubmit(move).
				Key("move-album-find").AutoFocus().Label(locales.LocalTagsAlbum()).Style(fieldWidth(400))
			s.asChoices(ui.Column().Style(style.Gap(4)), locales.LocalTagsAlbum(), ui.Vertical).Children(func() {
				forEach(found.Get, func(i int, a media.Album) { s.moveChoice(mv, i, a) })
			})
			ui.Show(func() bool { return len(found.Get()) == 0 && named() }, func() {
				ui.Text(deviceWords(locales.LocalTagsNoAlbum, locales.LocalTagsNoAlbumDevice)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			})
			ui.Show(func() bool { return mv.note.Get() != "" }, func() {
				ui.Text(mv.note).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			})
			s.problemLine(mv.problem)
		}, func() {
			s.dialogButton("move-album-cancel", locales.LibraryCancel(), false).Disabled(mv.saving).OnClick(func() { s.closeDialog(open) })
			ui.DynamicOn(func() string {
				switch {
				case mv.saving.Get():
					return locales.LocalTagsMoving()
				case mv.chosen.Get() == "":
					return locales.LocalTagsMoveNew()
				}
				return locales.LocalTagsMove()
			}, func(label string) {
				s.dialogButton("move-album-ok", label, true).Disabled(func() bool { return !ready() }).OnClick(move)
			})
		})
	})
}

// moveChoice is an album the search of the dialog of mv found, which a
// click chooses.
func (s *shell) moveChoice(mv *albumMover, i int, a media.Album) {
	k := &s.lk
	chosen := func() bool { return mv.chosen.Get() == a.ID }
	b := s.buttonBase().Key("move-album-"+count(i)).Style(style.Radius(k.radiusSm), style.Padding(8, 12), style.Justify(style.Start), style.Cursor(style.CursorPointer),
		style.BorderWidth(2), style.BorderColor(style.Transparent), s.hover(style.Background(k.surface2)),
		style.When(chosen, style.Background(k.surface2), style.BorderColor(k.accent))).
		Label(a.Title + ", " + names(a.Artists))
	s.asChoice(b, chosen, func() {
		if !mv.saving.Peek() {
			mv.chosen.Set(a.ID)
			mv.note.Set(s.moveNote(mv.track, a))
		}
	})
	b.Children(func() {
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			s.cover("move-album-art-"+count(i), a.Artwork, 40, false)
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				ui.Text(a.Title).Style(style.FontSize(k.bodySize()), style.MaxLines(1))
				ui.Text(names(a.Artists)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxLines(1))
			})
		})
	})
}

// moveNote tells what moving t to the album a writes besides its album:
// of an album its folder groups, whose songs have no album artist, from
// another folder, the album artist they all take.
func (s *shell) moveNote(t media.Track, a media.Album) string {
	plan, err := s.svc.LocalFiles.MovePlan(t.ID, a.ID)
	if err != nil || len(plan.Others) == 0 {
		return ""
	}
	return locales.LocalTagsMoveNote(a.Title, strings.Join(plan.AlbumArtists, ", "))
}

// moveSong moves the song of the dialog of mv, beside the main thread, to
// the album chosen of found, or to a new one of the search's name.
func (s *shell) moveSong(mv *albumMover, found []media.Album) {
	mv.saving.Set(true)
	mv.problem.Set("")
	t, chosen, title := mv.track, mv.chosen.Peek(), strings.TrimSpace(mv.query.Peek())
	for _, a := range found {
		if a.ID == chosen {
			title = a.Title
		}
	}
	from := ""
	if t.Album != nil {
		from = t.Album.ID
	}
	go func() {
		var err error
		if chosen != "" {
			err = s.svc.LocalFiles.MoveToAlbum(t.ID, chosen)
		} else {
			err = s.svc.LocalFiles.MoveToNewAlbum(t.ID, title)
		}
		s.update(func() {
			mine := showing(s.moveSubject(), mv)
			mv.saving.Set(false)
			switch {
			case err != nil && mine:
				mv.problem.Set(sentenceOf(errorText(err)))
			case err != nil:
				s.tell(noticeOf(err))
			default:
				if mine {
					s.moveSubject().Set(nil)
				}
				s.retagged([]string{t.ID}, from)
				s.tell(notice(locales.LocalTagsMoved(t.Title, title)))
			}
		})
	}()
}
