package main

// The review of an import (#613): how many songs were found, are to
// check, are in the library already and weren't found; the songs, each
// ticked to import or not, with what was found of it and a way to
// replace it by a search; the songs not found to save as a CSV file; and
// where the songs go.

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/export"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/playlistio"
	"github.com/fzn0x/mixmusic/locales"
)

// importRowHeight is the height of a song's row in the review.
const importRowHeight = 60

// The songs the review shows, as its segments choose them.
const (
	importShowAll = iota
	importShowFound
	importShowCheck
	importShowMissing
)

// The places the songs of an import go, as the review's choices list
// them.
const (
	importToNew = iota
	importToMix
	importToLiked
)

// importReplace is the dialog that replaces what an import found of a
// song: the song, the search, and what it found.
type importReplace struct {
	open      bool
	list, row int
	title     string
	query     string
	searched  string
	results   []media.Track
	err       error
	searching bool
	seq       int
}

// importReview reviews what an import found, and imports the songs
// ticked.
func (s *shell) importReview(st app.ImportStatus) {
	k := &s.lk
	iv := &s.imports
	imp := s.importsOf()
	if !iv.known || iv.version != st.Version {
		iv.lists, iv.version, iv.known = imp.Lists(), st.Version, true
		iv.shown = nil
	}
	if iv.shown == nil {
		iv.shown = importShown(iv.lists, iv.show)
	}
	var picked []app.ImportList
	pending := 0
	for _, l := range iv.lists {
		if l.Picked {
			picked = append(picked, l)
			for _, r := range l.Rows {
				if r.State == app.ImportPending {
					pending++
				}
			}
		}
	}
	if st.Cut {
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.PlaylistImportCut(playlistio.MaxEntries)).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted))
	}
	if st.Of > st.Read {
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.PlaylistImportReadOf(st.Read, st.Of, st.Of-st.Read)).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted))
	}
	// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(locales.PlaylistImportCounts(st.Counts.Found, st.Counts.Check, st.Counts.InLibrary, st.Counts.Missing)).
		Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())))
	if pending > 0 {
		ui.Row().Style(style.Gap(12), style.Wrap(true), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.PlaylistImportPending(pending)).Style(style.FontSize(k.bodySize()))
			s.button("import-look", locales.PlaylistImportLookAgain(), false).OnClick(func() {
				imp.TryAgain()
			})
		})
	}
	s.importWhere(picked)
	ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
		target, ok := s.importTarget(picked)
		go_ := s.button("import-go", locales.PlaylistImportDo(st.Counts.Ticked), true).Disabled(st.Counts.Ticked == 0 || iv.busy || !ok)
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if go_.Clicked() && st.Counts.Ticked > 0 && !iv.busy && ok {
			s.finishImport(target)
		}
		s.button("import-tick-all", locales.PlaylistImportTickAll(), false).OnClick(func() {
			imp.TickAll(true)
		})
		s.button("import-untick-all", locales.PlaylistImportUntickAll(), false).OnClick(func() {
			imp.TickAll(false)
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if st.Counts.Missing > 0 && s.button("import-misses", locales.PlaylistImportSaveMisses(), false).Clicked() && len(picked) > 0 {
			s.saveImportMisses(picked[0].Name)
		}
		s.importCancel()
	})
	before := iv.show
	s.segmented("import-show", locales.PlaylistImportShowLabel(), &iv.show, locales.PlaylistImportShowAll(),
		locales.PlaylistImportSure(), locales.PlaylistImportToCheck(), locales.PlaylistImportNotFound())
	if iv.show != before {
		iv.shown = importShown(iv.lists, iv.show)
	}
	several := len(picked) > 1
	list := ui.Column().Key("import-rows")
	from, to := s.nearRows("import-rows", list, len(iv.shown), importRowHeight)
	list.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if from > 0 {
			// TODO(mygo 1.0): .Height(float32(from) * importRowHeight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Height(float32(from) * importRowHeight))
		}
		for i := from; i < to; i++ {
			s.importRow(iv.shown[i], several)
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if to < len(iv.shown) {
			// TODO(mygo 1.0): .Height(float32(len(iv.shown)-to) * importRowHeight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Height(float32(len(iv.shown)-to) * importRowHeight))
		}
	})
}

// importShown are the songs of the lists picked the segment show shows.
func importShown(lists []app.ImportList, show int) []importItem {
	out := []importItem{}
	for li, l := range lists {
		if !l.Picked {
			continue
		}
		for ri, r := range l.Rows {
			ok := true
			switch show {
			case importShowFound:
				ok = r.State == app.ImportSure
			case importShowCheck:
				ok = r.State == app.ImportCheck
			case importShowMissing:
				ok = r.State == app.ImportMissing || r.State == app.ImportPending
			}
			if ok {
				out = append(out, importItem{li, ri})
			}
		}
	}
	return out
}

// importWhere chooses where the songs go: a new mix, named as its list,
// or one of each list; a mix of the user's; or Liked songs.
func (s *shell) importWhere(picked []app.ImportList) {
	iv := &s.imports
	mixes := s.svc.Collection.Playlists()
	newTitle := locales.PlaylistImportToNewMix()
	if len(picked) > 1 {
		newTitle = locales.PlaylistImportToNewMixes()
	}
	mixAbout := locales.PlaylistImportToMixAbout()
	if len(mixes) == 0 {
		mixAbout = locales.PlaylistImportNoMixes()
	}
	s.choicesOf("import-where", locales.PlaylistImportWhere(), &iv.where, []choice{
		{title: newTitle, description: locales.PlaylistImportToNewMixAbout()},
		{title: locales.PlaylistImportToMix(), description: mixAbout, disabled: len(mixes) == 0},
		{title: locales.PlaylistImportToLiked(), description: locales.PlaylistImportToLikedAbout()},
	})
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case iv.where == importToNew && len(picked) == 1:
		if iv.named != picked[0].Source {
			iv.named, iv.name = picked[0].Source, picked[0].Name
		}
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep iv.name in a *ui.Signal and pass it
		keyboard(ui.TextInput(&iv.name).Key("import-name"), fieldName).Label(locales.RailName()).Style(style.Width(360))
	case iv.where == importToMix && len(mixes) > 0:
		titles := importMixTitles(mixes)
		if !containsString(titles, iv.mix) {
			iv.mix = titles[0]
		}
		// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
		s.selectOf(&iv.mix, titles).Style(style.Width(360)).Label(locales.PlaylistImportMix())
	}
}

// importMixTitles are the titles of the mixes, each told from the others
// of its title by its place among them.
func importMixTitles(mixes []media.Playlist) []string {
	out := make([]string, len(mixes))
	seen := map[string]int{}
	for i, p := range mixes {
		seen[p.Title]++
		out[i] = p.Title
		if n := seen[p.Title]; n > 1 {
			out[i] = p.Title + " (" + count(n) + ")"
		}
	}
	return out
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// importTarget is where the user chose the songs go, and whether that's
// a place they can go.
func (s *shell) importTarget(picked []app.ImportList) (app.ImportTarget, bool) {
	iv := &s.imports
	switch iv.where {
	case importToLiked:
		return app.ImportTarget{Liked: true}, true
	case importToMix:
		mixes := s.svc.Collection.Playlists()
		for i, t := range importMixTitles(mixes) {
			if t == iv.mix {
				return app.ImportTarget{Mix: mixes[i].ID}, true
			}
		}
		return app.ImportTarget{}, false
	}
	t := app.ImportTarget{}
	if len(picked) == 1 {
		t.Name = strings.TrimSpace(iv.name)
	}
	return t, true
}

// importRow is a song of the review: its tick, what its file names, what
// was found of it, and Replace….
func (s *shell) importRow(it importItem, several bool) {
	k := &s.lk
	iv := &s.imports
	l := iv.lists[it.list]
	r := l.Rows[it.row]
	key := "import-row-" + count(it.list) + "-" + count(it.row)
	named := importEntryLine(r)
	// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	row := ui.Row().Key(key).Style(style.Height(importRowHeight), style.Gap(12), style.Padding(0, 8), style.Align(style.Center), style.Radius(k.radiusSm))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if row.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(k.hover)
	}
	row.Children(func() {
		on := r.Ticked
		// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep on in a *ui.Signal and pass it
		box := s.pointerKeys(ui.Checkbox(&on, "").Key(key + "-tick")).Label(locales.PlaylistImportTick(named)).Disabled(r.Track == nil)
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if box.Changed() {
			s.importsOf().SetTicked(it.list, it.row, on)
		}
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(named).Style(style.FontSize(k.bodySize()), style.SingleLine(true))
			ui.Row().Style(style.Gap(6), style.MinWidth(0), style.Align(style.Center)).Children(func() {
				verdict, ink := importVerdict(r), k.muted
				if r.State == app.ImportSure {
					ink = k.accent
				}
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(verdict).Style(style.FontSize(k.smallSize()), style.TextColor(ink), style.NoShrink(true))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if r.Track != nil {
					s.sourceMark(r.Track.Source, false)
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(importTrackLine(*r.Track)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true), style.MinWidth(0))
				}
				if several {
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(l.Name).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true), style.NoShrink(true))
				}
			})
		})
		if s.link(key+"-replace", locales.PlaylistImportReplace()) {
			s.openImportReplace(it.list, it.row, named, r)
		}
	})
}

// importEntryLine names a song as its file does: "Artist - Title", or its
// link or ID when it has no title.
func importEntryLine(r app.ImportRow) string {
	e := r.Entry
	switch {
	case e.Title != "":
		return e.String()
	case e.URL != "":
		return e.URL
	case e.VideoID != "":
		return e.VideoID
	case e.SpotifyID != "":
		return "spotify:track:" + e.SpotifyID
	}
	return e.Path
}

// importVerdict is what became of a song of an import, in words.
func importVerdict(r app.ImportRow) string {
	switch {
	case r.State == app.ImportSure && r.InLibrary:
		return locales.PlaylistImportInLibrary()
	case r.State == app.ImportSure:
		return locales.PlaylistImportSure()
	case r.State == app.ImportCheck:
		return locales.PlaylistImportToCheck()
	case r.State == app.ImportMissing:
		return locales.PlaylistImportNotFound()
	}
	return locales.PlaylistImportNotLookedFor()
}

// openImportReplace opens the dialog that replaces what was found of a
// song, searching for it at once by its title and artists.
func (s *shell) openImportReplace(list, row int, named string, r app.ImportRow) {
	q := strings.TrimSpace(r.Entry.Title + " " + strings.Join(r.Entry.Artists, " "))
	if q == "" {
		q = named
	}
	s.imports.replace = importReplace{open: true, list: list, row: row, title: named, query: q, seq: s.imports.replace.seq}
	s.searchImportReplace()
}

// searchImportReplace searches what the dialog's box holds, beside the
// main thread.
func (s *shell) searchImportReplace() {
	rp := &s.imports.replace
	rp.seq++
	rp.searching = true
	seq, q := rp.seq, strings.TrimSpace(rp.query)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		res, err := s.importsOf().Search(ctx, q)
		s.update(func() {
			rp := &s.imports.replace
			if rp.seq != seq {
				return
			}
			rp.results, rp.err, rp.searching, rp.searched = res, err, false, q
		})
	}()
}

// importReplaceDialog is the dialog that replaces what was found of a
// song: a search, and the tracks it found, one of which replaces it.
func (s *shell) importReplaceDialog() {
	k := &s.lk
	rp := &s.imports.replace
	if !rp.open {
		return
	}
	s.dialog(&rp.open, dialogOptions{key: "import-replace", title: locales.PlaylistImportReplaceTitle(rp.title), width: 560}, func() {
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep rp.query in a *ui.Signal and pass it
		in := keyboard(ui.TextInput(&rp.query).Key("import-replace-query"), fieldFind).AutoFocus().Label(locales.RailSearch()).Style(style.Width(480))
		// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
		if in.Submitted() && strings.TrimSpace(rp.query) != "" {
			s.searchImportReplace()
		}
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case rp.searching:
			s.loading()
		case rp.err != nil:
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(errorText(rp.err)).Style(style.FontSize(k.bodySize()), style.TextColor(k.danger))
		case len(rp.results) == 0 && rp.searched != "":
			s.emptyLine(locales.PlaylistImportReplaceNone(rp.searched))
		}
		ui.Column().Style(style.Gap(2)).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for i, t := range rp.results {
				// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
				// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				b := s.buttonBase().Style(style.Padding(8, 10), style.Radius(k.radiusSm), style.Cursor(style.CursorPointer)).Label(importTrackLine(t))

				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if b.Hovered() {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					b.Background(k.hover)
				}
				// TODO(mygo 1.0): this handler changes rp.open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				b.OnClick(func() {
					s.importsOf().Replace(rp.list, rp.row, t)
					rp.open = false
				})
				b.Children(func() {
					ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
						s.cover("import-replace-cover-"+count(i), t.Artwork, 40, false)
						s.sourceMark(t.Source, false)
						// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(importTrackLine(t)).Style(style.FontSize(k.bodySize()), style.SingleLine(true), style.MinWidth(0))
					})
				})
			}
		})
	}, func() {
		s.dialogButton("import-replace-cancel", locales.LibraryCancel(), false).OnClick(func() {
			rp.open = false
		})
	})
}

// saveImportMisses asks where to save the songs an import didn't find,
// beside the main thread, and saves them there as CSV. A phone hands the
// file to the system's save picker (#1285).
func (s *shell) saveImportMisses(name string) {
	file := export.Name(nil, locales.PlaylistImportMissesFile(name)) + ".csv"
	if onPhone {
		go func() {
			saved, err := savePhoneCopy(file, s.importsOf().SaveMisses)
			if err == nil && !saved {
				return
			}
			s.update(func() {
				if err != nil {
					s.notes = append(s.notes, noticeOf(err))
					return
				}
				s.notes = append(s.notes, notice(locales.PlaylistImportMissesSaved(file)))
			})
		}()
		return
	}
	win := s.win
	go func() {
		path, err := saveFileDialog(mygo.SaveDialogOptions{Parent: win, Title: locales.PlaylistImportMissesDialog(),
			DefaultPath: file, CreateDirectories: true,
			Filters: []mygo.FileFilter{{Name: locales.PlaylistExportCsv(), Extensions: []string{"csv"}}}})
		if err == nil && path == "" {
			return
		}
		if err == nil {
			if !strings.EqualFold(filepath.Ext(path), ".csv") {
				path += ".csv"
			}
			err = s.importsOf().SaveMisses(path)
		}
		s.update(func() {
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
				return
			}
			s.actionToasts = append(s.actionToasts, actionToast{locales.PlaylistImportMissesSaved(filepath.Base(path)),
				locales.ExportShow(), func() { showInFolder(path) }})
		})
	}()
}
