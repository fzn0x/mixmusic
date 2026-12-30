package main

// The review of an import (#613): how many songs were found, are to
// check, are in the library already and weren't found; the songs, each
// ticked to import or not, with what was found of it and a way to
// replace it by a search; the songs not found to save as a CSV file; and
// where the songs go.

import (
	"context"
	"path/filepath"
	"slices"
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

// importRowHeight is the height of a song's row in the review, at the usual
// size of the text, and importRowTall at the user's.
const importRowHeight = 60

func (s *shell) importRowTall() float32 {
	return s.lk.tall(importRowHeight, s.lk.bodySize(), s.lk.smallSize())
}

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
// song: the song, the search, and what it found; seq counts the searches,
// whose last alone shows.
type importReplace struct {
	list, row int
	title     string
	query     *ui.Signal[string]
	found     *ui.Signal[importFound]
	seq       int
}

// importFound is what the search of importReplace found of searched, and
// whether another goes on.
type importFound struct {
	searched  string
	results   []media.Track
	err       error
	searching bool
}

// importItem is a song of the review: its list and its row, and what its
// row shows of what was found of it, but its tick, which the row follows.
type importItem struct {
	importPlace
	state     app.ImportState
	inLibrary bool
	track     string
}

// importPlace is where a song of an import is: its list and its row.
type importPlace struct{ list, row int }

// of returns the song at p of lists, none once the import went.
func (p importPlace) of(lists []app.ImportList) (list app.ImportList, row app.ImportRow) {
	if p.list < len(lists) && p.row < len(lists[p.list].Rows) {
		return lists[p.list], lists[p.list].Rows[p.row]
	}
	return list, row
}

// importReview reviews what an import found, and imports the songs
// ticked.
func (s *shell) importReview(iv *importView) {
	k := &s.lk
	imp, st := s.importsOf(), s.importNow()
	version := ui.NewMemo(func() uint64 { return st.Get().Version })
	lists := ui.NewMemoFunc(func() []app.ImportList {
		version.Get()
		return imp.Lists()
	}, nil)
	// The lists picked stay as they are here: only their songs change.
	var picked []app.ImportList
	for _, l := range lists.Peek() {
		if l.Picked {
			picked = append(picked, l)
		}
	}
	pending := ui.NewMemo(func() int {
		n := 0
		for _, l := range lists.Get() {
			for _, r := range l.Rows {
				if l.Picked && r.State == app.ImportPending {
					n++
				}
			}
		}
		return n
	})
	counts := ui.NewMemo(func() app.ImportCounts { return st.Get().Counts })
	if now := st.Peek(); now.Cut {
		ui.Text(locales.PlaylistImportCut(playlistio.MaxEntries)).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted))
	}
	if now := st.Peek(); now.Of > now.Read {
		ui.Text(locales.PlaylistImportReadOf(now.Read, now.Of, now.Of-now.Read)).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted))
	}
	ui.Text(func() string {
		n := counts.Get()
		return locales.PlaylistImportCounts(n.Found, n.Check, n.InLibrary, n.Missing)
	}).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())))
	ui.Show(func() bool { return pending.Get() > 0 }, func() {
		ui.Row().Style(style.Gap(12), style.Wrap(true), style.Align(style.Center)).Children(func() {
			ui.Text(func() string { return locales.PlaylistImportPending(pending.Get()) }).Style(style.FontSize(k.bodySize()))
			s.button("import-look", locales.PlaylistImportLookAgain(), false).OnClick(imp.TryAgain)
		})
	})
	s.importWhere(iv, picked)
	ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
		ui.DynamicOn(func() int { return counts.Get().Ticked }, func(ticked int) {
			s.button("import-go", locales.PlaylistImportDo(ticked), true).Disabled(func() bool {
				_, ok := s.importTarget(iv, picked)
				return ticked == 0 || iv.busy.Get() || !ok
			}).OnClick(func() {
				if target, ok := s.importTarget(iv, picked); ok {
					s.finishImport(iv, target)
				}
			})
		})
		s.button("import-tick-all", locales.PlaylistImportTickAll(), false).OnClick(func() { imp.TickAll(true) })
		s.button("import-untick-all", locales.PlaylistImportUntickAll(), false).OnClick(func() { imp.TickAll(false) })
		ui.Show(func() bool { return counts.Get().Missing > 0 }, func() {
			s.button("import-misses", locales.PlaylistImportSaveMisses(), false).OnClick(func() {
				if len(picked) > 0 {
					s.saveImportMisses(picked[0].Name)
				}
			})
		})
		s.importCancel()
	})
	s.segmented("import-show", locales.PlaylistImportShowLabel(), iv.show, nil, locales.PlaylistImportShowAll(),
		locales.PlaylistImportSure(), locales.PlaylistImportToCheck(), locales.PlaylistImportNotFound())
	shown := ui.NewMemoFunc(func() []importItem { return importShown(lists.Get(), iv.show.Get()) }, slices.Equal[[]importItem])
	ui.List(shown, func(it importItem) importPlace { return it.importPlace }, func(it importItem, _ ui.ListRow) {
		s.importRow(lists, it.importPlace, len(picked) > 1)
	}).RowHeight(s.importRowTall()).MadeWhileShown(func(importItem) bool { return true }).Key("import-rows").Label(locales.PlaylistImportPasteLabel())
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
				it := importItem{importPlace: importPlace{li, ri}, state: r.State, inLibrary: r.InLibrary}
				if r.Track != nil {
					it.track = r.Track.ID
				}
				out = append(out, it)
			}
		}
	}
	return out
}

// importWhere chooses where the songs go: a new mix, named as its list,
// or one of each list; a mix of the user's; or Liked songs.
func (s *shell) importWhere(iv *importView, picked []app.ImportList) {
	mixes := s.svc.Collection.Playlists()
	newTitle := locales.PlaylistImportToNewMix()
	if len(picked) > 1 {
		newTitle = locales.PlaylistImportToNewMixes()
	}
	mixAbout := locales.PlaylistImportToMixAbout()
	if len(mixes) == 0 {
		mixAbout = locales.PlaylistImportNoMixes()
	}
	s.choicesOf("import-where", locales.PlaylistImportWhere(), iv.where, []choice{
		{title: newTitle, description: locales.PlaylistImportToNewMixAbout()},
		{title: locales.PlaylistImportToMix(), description: mixAbout, disabled: len(mixes) == 0},
		{title: locales.PlaylistImportToLiked(), description: locales.PlaylistImportToLikedAbout()},
	}, nil)
	if len(picked) == 1 && iv.named != picked[0].Source {
		iv.named, iv.name = picked[0].Source, ui.NewSignal(picked[0].Name)
	}
	titles := importMixTitles(mixes)
	if len(titles) > 0 && !slices.Contains(titles, iv.mix.Peek()) {
		iv.mix = ui.NewSignal(titles[0])
	}
	ui.DynamicOn(iv.where.Get, func(where int) {
		switch {
		case where == importToNew && len(picked) == 1:
			s.keyboard(ui.TextInput(iv.name), fieldName).Key("import-name").Label(locales.RailName()).Style(s.lk.wideField(360))
		case where == importToMix && len(mixes) > 0:
			s.selectOf(iv.mix, titles).Key("import-mix").Style(s.lk.wideField(360)).Label(locales.PlaylistImportMix())
		}
	})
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

// importTarget is where the user chose the songs go, and whether that's
// a place they can go. Read in a binding, it follows the choice.
func (s *shell) importTarget(iv *importView, picked []app.ImportList) (app.ImportTarget, bool) {
	switch iv.where.Get() {
	case importToLiked:
		return app.ImportTarget{Liked: true}, true
	case importToMix:
		mixes := s.svc.Collection.Playlists()
		for i, t := range importMixTitles(mixes) {
			if t == iv.mix.Get() {
				return app.ImportTarget{Mix: mixes[i].ID}, true
			}
		}
		return app.ImportTarget{}, false
	}
	t := app.ImportTarget{}
	if len(picked) == 1 {
		t.Name = strings.TrimSpace(iv.name.Get())
	}
	return t, true
}

// importRow is the song of the review at p of lists: its tick, what its
// file names, what was found of it, and Replace….
func (s *shell) importRow(lists *ui.Memo[[]app.ImportList], p importPlace, several bool) {
	k := &s.lk
	l, r := p.of(lists.Peek())
	key := "import-row-" + count(p.list) + "-" + count(p.row)
	named := importEntryLine(r)
	ui.Row().Key(key).Style(style.Height(s.importRowTall()), style.Gap(12), style.Padding(0, 8), style.Align(style.Center), style.Radius(k.radiusSm), s.hover(style.Background(k.hover))).Children(func() {
		// The tick follows the import's, which the review's buttons change too.
		on := ui.NewSignal(r.Ticked)
		ui.Watch(func() bool {
			_, r := p.of(lists.Get())
			return r.Ticked
		}, func(ticked, _ bool) { on.Set(ticked) })
		s.checkboxOf(on, "").Key(key + "-tick").Label(locales.PlaylistImportTick(named)).Disabled(r.Track == nil).OnChange(func() {
			s.importsOf().SetTicked(p.list, p.row, on.Peek())
		})
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(named).Style(style.FontSize(k.bodySize()), style.SingleLine(true))
			ui.Row().Style(style.Gap(6), style.MinWidth(0), style.Align(style.Center)).Children(func() {
				ink := k.muted
				if r.State == app.ImportSure {
					ink = k.accent
				}
				ui.Text(importVerdict(r)).Style(style.FontSize(k.smallSize()), style.TextColor(ink), style.NoShrink(true))
				if r.Track != nil {
					s.sourceMark(r.Track.Source, false)
					ui.Text(importTrackLine(*r.Track)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true), style.MinWidth(0))
				}
				if several {
					ui.Text(l.Name).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true), style.NoShrink(true))
				}
			})
		})
		s.link(key+"-replace", locales.PlaylistImportReplace(), func() { s.openImportReplace(p, named, r) })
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
func (s *shell) openImportReplace(p importPlace, named string, r app.ImportRow) {
	q := strings.TrimSpace(r.Entry.Title + " " + strings.Join(r.Entry.Artists, " "))
	if q == "" {
		q = named
	}
	rp := &importReplace{list: p.list, row: p.row, title: named, query: ui.NewSignal(q), found: ui.NewSignalFunc(importFound{}, nil)}
	s.replaceSubject().Set(rp)
	s.searchImportReplace(rp)
}

// searchImportReplace searches what the box of the dialog of rp holds,
// beside the main thread.
func (s *shell) searchImportReplace(rp *importReplace) {
	rp.seq++
	now := rp.found.Peek()
	now.searching = true
	rp.found.Set(now)
	seq, q := rp.seq, strings.TrimSpace(rp.query.Peek())
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		res, err := s.importsOf().Search(ctx, q)
		s.update(func() {
			if rp.seq == seq {
				rp.found.Set(importFound{searched: q, results: res, err: err})
			}
		})
	}()
}

// importReplaceDialog is the dialog that replaces what was found of a
// song: a search, and the tracks it found, one of which replaces it.
func (s *shell) importReplaceDialog() {
	dialogOf(s.replaceSubject(), func(rp *importReplace, open *ui.Signal[bool]) {
		k := &s.lk
		s.dialog(open, dialogOptions{key: "import-replace", title: locales.PlaylistImportReplaceTitle(rp.title), width: 560}, func() {
			s.keyboard(ui.TextInput(rp.query), fieldFind).OnSubmit(func() {
				if strings.TrimSpace(rp.query.Peek()) != "" {
					s.searchImportReplace(rp)
				}
			}).Key("import-replace-query").AutoFocus().Label(locales.RailSearch()).Style(fieldWidth(480))
			ui.Dynamic(func() {
				switch now := rp.found.Get(); {
				case now.searching:
					s.loading()
				case now.err != nil:
					s.alertText(errorText(now.err)).Style(style.FontSize(k.bodySize()), style.TextColor(k.danger))
				case len(now.results) == 0 && now.searched != "":
					s.emptyLine(locales.PlaylistImportReplaceNone(now.searched))
				}
			})
			ui.Column().Style(style.Gap(2)).Children(func() {
				forEach(func() []media.Track { return rp.found.Get().results }, func(i int, t media.Track) {
					b := s.buttonBase().Key("import-replace-"+count(i)).Style(style.Padding(8, 10), style.Radius(k.radiusSm), style.Cursor(style.CursorPointer), s.hover(style.Background(k.hover))).
						Label(importTrackLine(t))
					b.OnClick(func() {
						s.importsOf().Replace(rp.list, rp.row, t)
						s.closeDialog(open)
					})
					b.Children(func() {
						ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
							s.cover("import-replace-cover-"+count(i), t.Artwork, 40, false)
							s.sourceMark(t.Source, false)
							ui.Text(importTrackLine(t)).Style(style.FontSize(k.bodySize()), style.SingleLine(true), style.MinWidth(0))
						})
					})
				})
			})
		}, func() {
			s.dialogButton("import-replace-cancel", locales.LibraryCancel(), false).OnClick(func() { s.closeDialog(open) })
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
					s.tell(noticeOf(err))
					return
				}
				s.tell(notice(locales.PlaylistImportMissesSaved(file)))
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
				s.tell(noticeOf(err))
				return
			}
			s.tellAction(actionToast{locales.PlaylistImportMissesSaved(filepath.Base(path)),
				locales.ExportShow(), func() { showInFolder(path) }})
		})
	}()
}
