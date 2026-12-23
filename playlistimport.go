package main

// Importing playlists (#613): Import a playlist… opens its page, from its
// tile beside New mix in Library › Mixes, from the command palette, and
// as playlist files are dropped on the window, which today play only
// music. The page follows the import's steps as internal/app's Imports
// keeps them: a table's columns to name, the lists to pick, the songs
// looked for, then what was found to review (playlistimport_review.go),
// and where the songs go.

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/playlistio"
	"github.com/fzn0x/mixmusic/locales"
)

// importPagePath is the page that imports playlists.
const importPagePath = "/import"

// importHelp is where the docs tell how to download the data of Spotify
// and Google.
const importHelp = "https://fzn0x.github.io/mixmusic/docs/import-export/#data-downloads"

// importExtensions are those of the files a drop imports, rather than
// plays.
var importExtensions = map[string]bool{".csv": true, ".tsv": true, ".m3u": true, ".m3u8": true, ".json": true,
	".txt": true, ".zip": true, ".xml": true}

// importView is what the page that imports playlists keeps between
// frames.
type importView struct {
	watching bool
	pasted   string
	// table is the table whose columns the user names, fields what they
	// chose each holds, and header whether its first row names them.
	table  *playlistio.Table
	fields []string
	header bool
	// picks are the lists the user picks.
	picks []bool
	// The review: the lists as of version, the rows shown, what shows,
	// where the songs go, the mix chosen, the new mix's name.
	lists   []app.ImportList
	version uint64
	known   bool
	shown   []importItem
	show    int
	where   int
	mix     string
	name    string
	named   string
	busy    bool
	replace importReplace
}

// importItem is a song of the review: its list and its row.
type importItem struct{ list, row int }

// imports is the imports of playlists.
func (s *shell) importsOf() *app.Imports { return s.svc.Collection.Imports() }

// openImport shows the page that imports playlists, unless it shows.
func (s *shell) openImport() {
	if s.router.Path() != importPagePath {
		s.navigate(importPagePath)
	}
}

// importTile opens the page that imports playlists, as New mix's tile,
// beside it, makes a mix.
func (s *shell) importTile() {
	k := &s.lk
	about := k.sentence(locales.PlaylistImportTileAbout())
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): .Width(k.tileWidth()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	t := s.buttonBase().Style(style.Width(k.tileWidth()), style.NoShrink(true), style.Direction(style.Vertical), style.Align(style.Start), style.Cursor(style.CursorPointer)).Label(locales.PlaylistImportTitle())
	t.OnClick(func() {
		s.openImport()
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !k.cards {
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Justify is an attribute now: put s.Justify(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
		t.Height(k.tileWidth()).Justify(style.SpaceBetween).Padding(16).Background(k.tile(3)).Radius(k.radius).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.size(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontWeight(k.titleWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.tileText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(k.words(locales.PlaylistImportTitle())).Style(style.FontSize(k.size(1.5)), style.FontWeight(style.Weight(k.titleWeight())), style.Font(k.display), style.TextColor(k.tileText))
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.tileText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(about).Style(style.FontSize(k.smallSize()), style.TextColor(k.tileText))
		})
		return
	}
	fill := k.surface
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if t.Hovered() {
		fill = k.surface2
	}
	pad := k.cardPad()
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
	t.Gap(8).Padding(pad, pad, pad+4).Radius(k.radiusSm + pad).Background(fill).Children(func() {
		// TODO(mygo 1.0): .Size(k.cover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(k.tile(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(k.cover), style.Height(k.cover), style.Radius(k.radiusSm), style.Background(k.tile(3)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.cover / 4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.tileText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(icon("download")).Style(style.FontSize(k.cover/4), style.TextColor(k.tileText))
		})
		// TODO(mygo 1.0): .Width(k.cover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(k.cover), style.Gap(2)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			k.labelWeight(ui.Text(locales.PlaylistImportTitle()).Style(style.FontSize(k.bodySize()), style.SingleLine(true)))
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(about).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
		})
	})
}

// dropPlaylists imports the playlist files among paths, dropped on the
// window, and returns the others, which play.
func (s *shell) dropPlaylists(paths []string) []string {
	var lists, rest []string
	for _, p := range paths {
		if importExtensions[strings.ToLower(filepath.Ext(p))] {
			lists = append(lists, p)
		} else {
			rest = append(rest, p)
		}
	}
	if len(lists) > 0 {
		s.update(func() { s.importFiles(lists) })
	}
	return rest
}

// chooseImportFiles asks for the files to import, beside the main thread,
// and imports them.
func (s *shell) chooseImportFiles() {
	win := s.win
	go func() {
		paths, err := openFileDialog(mygo.OpenDialogOptions{Parent: win, Title: locales.PlaylistImportFilesDialog(), Multiple: true,
			Filters: []mygo.FileFilter{
				{Name: locales.PlaylistImportFilesPlaylists(), Extensions: []string{"csv", "tsv", "m3u", "m3u8", "json", "txt", "xml", "zip"}},
				{Name: locales.PlaylistImportFilesAll(), Extensions: []string{"*"}},
			}})
		s.update(func() {
			switch {
			case err != nil:
				s.notes = append(s.notes, noticeOf(err))
			case len(paths) > 0:
				s.importFiles(paths)
			}
		})
	}()
}

// askNewImport runs start, after asking when an import is under way,
// which a new one replaces.
func (s *shell) askNewImport(start func()) {
	if s.importsOf().Status().Step == app.ImportNone {
		start()
		return
	}
	s.ask(locales.PlaylistImportAskTitle(), locales.PlaylistImportAskMessage(), locales.PlaylistImportAskOk(), start)
}

// importFiles imports files, beside the main thread, and shows the import.
func (s *shell) importFiles(paths []string) {
	s.askNewImport(func() {
		s.imports = importView{watching: s.imports.watching}
		s.openImport()
		go func() {
			opened, err := s.importsOf().Open(paths)
			s.update(func() { s.importOpened(opened, err) })
		}()
	})
}

// importText imports the text the user pasted.
func (s *shell) importText(text string) {
	s.askNewImport(func() {
		go func() {
			_, err := s.importsOf().Paste(text)
			s.update(func() {
				if err != nil {
					s.notes = append(s.notes, player.Notice{Message: locales.PlaylistImportTextFailed(errorText(err)), Error: true})
					return
				}
				s.imports = importView{watching: s.imports.watching}
			})
		}()
	})
}

// importOpened tells of the files an import couldn't read.
func (s *shell) importOpened(o app.ImportOpened, err error) {
	switch n := len(o.Failed); {
	case n == 1:
		f := o.Failed[0]
		s.notes = append(s.notes, player.Notice{Message: locales.PlaylistImportFailed(f.Name, errorText(f.Err)), Error: true})
	case n > 1:
		f := o.Failed[0]
		s.notes = append(s.notes, player.Notice{Message: locales.PlaylistImportFailedSeveral(n, f.Name, errorText(f.Err)), Error: true})
	case err != nil:
		s.notes = append(s.notes, noticeOf(err))
	}
}

// importPage is the page that imports playlists, at the import's step.
func (s *shell) importPage() {
	iv := &s.imports
	imp := s.importsOf()
	if !iv.watching {
		iv.watching = true
		s.stop = append(s.stop, imp.Watch(func() { s.update(func() {}) }))
	}
	st := imp.Status()
	s.pageScroll(func() {
		s.pageHeader(locales.PlaylistImportTitle(), nil, nil)
		ui.Column().Style(style.Gap(16), style.AlignSelf(style.Stretch)).Children(func() {
			switch st.Step {
			case app.ImportColumns:
				s.importColumns(st)
			case app.ImportPick:
				s.importPick(st)
			case app.ImportMatching:
				s.importMatching(st)
			case app.ImportHalted:
				s.importHalted(st)
			case app.ImportReview:
				s.importReview(st)
			default:
				s.importStart()
			}
		})
	})
	s.importReplaceDialog()
}

// importStart is the page before the user chose what to import: files,
// or text to paste.
func (s *shell) importStart() {
	k := &s.lk
	iv := &s.imports
	// Phones and tablets take no files dropped on the window.
	intro := locales.PlaylistImportIntro()
	if onPhone {
		intro = locales.PlaylistImportIntroPhone()
	}
	// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(intro).Style(style.FontSize(k.bodySize()), style.MaxWidth(720))
	s.button("import-choose", locales.PlaylistImportChoose(), true).OnClick(func() {
		s.chooseImportFiles()
	})
	// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep iv.pasted in a *ui.Signal and pass it
	keyboard(ui.TextArea(&iv.pasted).Key("import-paste"), fieldURL).Placeholder(locales.PlaylistImportPastePlaceholder()).Style(style.Height(160), style.MaxWidth(720)).
		Label(locales.PlaylistImportPasteLabel())
	s.button("import-paste-go", locales.PlaylistImportPasteButton(), false).Disabled(strings.TrimSpace(iv.pasted) == "").OnClick(func() {
		s.importText(iv.pasted)
	})
	// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	s.linkOf(locales.PlaylistImportDataHelp(), importHelp).Style(style.FontSize(k.smallSize()))
}

// fieldLabels name the fields of a table's columns, as playlistio.Fields
// lists them.
func fieldLabels() []string {
	return []string{locales.PlaylistImportFieldNone(), locales.PlaylistImportFieldTitle(), locales.PlaylistImportFieldArtists(),
		locales.PlaylistImportFieldAlbum(), locales.PlaylistImportFieldDuration(), locales.PlaylistImportFieldIsrc(),
		locales.PlaylistImportFieldVideoId(), locales.PlaylistImportFieldUrl(), locales.PlaylistImportFieldSpotifyUri(),
		locales.PlaylistImportFieldPlaylist()}
}

// importColumns has the user name the columns of a table whose names
// MixMusic doesn't know: what each holds, by the first 5 rows, however
// many columns there are.
func (s *shell) importColumns(st app.ImportStatus) {
	k := &s.lk
	iv := &s.imports
	t := st.Table
	labels := fieldLabels()
	if iv.table != t {
		iv.table, iv.header = t, len(t.Rows) > 1
		iv.fields = make([]string, t.Width())
		for i := range iv.fields {
			iv.fields[i] = labels[0]
		}
	}
	// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(locales.PlaylistImportColumnsHint(t.Name)).Style(style.FontSize(k.bodySize()))
	// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep iv.header in a *ui.Signal and pass it
	s.pointerKeys(ui.Checkbox(&iv.header, locales.PlaylistImportHeaderRow()).Key("import-header"))
	ui.Row().Style(style.Gap(16), style.Wrap(true)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for col := range iv.fields {
			ui.Column().Style(style.Gap(6), style.Width(180)).Children(func() {
				// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
				s.selectOf(&iv.fields[col], labels).Style(style.Width(180)).
					Label(locales.PlaylistImportColumn(col + 1))
				for r := range min(5, len(t.Rows)) {
					cell := ""
					if col < len(t.Rows[r]) {
						cell = t.Rows[r][col]
					}
					ink := k.text
					if r == 0 && iv.header {
						ink = k.muted
					}
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(cell).Style(style.FontSize(k.smallSize()), style.TextColor(ink), style.SingleLine(true), style.MaxWidth(180))
				}
			})
		}
	})
	fields := make([]playlistio.Field, len(iv.fields))
	names := false
	for i, label := range iv.fields {
		for j, l := range labels {
			if l == label {
				fields[i] = playlistio.Fields[j]
			}
		}
		switch fields[i] {
		case playlistio.FieldTitle, playlistio.FieldVideoID, playlistio.FieldURL, playlistio.FieldSpotifyURI:
			names = true
		}
	}
	if !names {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.PlaylistImportColumnsNeed()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
	}
	imp := s.importsOf()
	ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if s.button("import-columns-go", locales.PlaylistImportContinue(), true).Disabled(!names).Clicked() && names {
			imp.SetColumns(fields, iv.header)
		}
		s.button("import-skip", locales.PlaylistImportSkipFile(), false).OnClick(func() {
			imp.SkipTable()
		})
		s.importCancel()
	})
}

// importCancel drops the import.
func (s *shell) importCancel() {
	// TODO(mygo 1.0): this handler changes s.imports, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	s.button("import-cancel", locales.LibraryCancel(), false).OnClick(func() {
		go s.importsOf().Cancel()
		s.imports = importView{watching: s.imports.watching}
	})
}

// importPick has the user pick the lists to import, of several: the
// playlists of a data download, or of several files.
func (s *shell) importPick(st app.ImportStatus) {
	k := &s.lk
	iv := &s.imports
	if len(iv.picks) != len(st.Lists) {
		iv.picks = make([]bool, len(st.Lists))
		for i, l := range st.Lists {
			iv.picks[i] = l.Picked
		}
	}
	// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(locales.PlaylistImportPickHint()).Style(style.FontSize(k.bodySize()))
	any := false
	ui.Column().Style(style.Gap(8)).Children(func() {
		for i, l := range st.Lists {
			// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep iv.picks[i] in a *ui.Signal and pass it
			s.pointerKeys(ui.Checkbox(&iv.picks[i], locales.PlaylistImportPickList(l.Name, l.Songs)).Key("import-pick-" + count(i)))
			any = any || iv.picks[i]
		}
	})
	ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if s.button("import-pick-go", locales.PlaylistImportContinue(), true).Disabled(!any).Clicked() && any {
			s.importsOf().Pick(iv.picks)
		}
		s.importCancel()
	})
}

// importMatching shows how far the looking for the songs is, which the
// user may stop, to review what was found, or cancel.
func (s *shell) importMatching(st app.ImportStatus) {
	k := &s.lk
	label := locales.PlaylistImportMatching(st.Done, st.Total)
	// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(label).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())))
	ui.ProgressBar(float64(st.Done) / float64(max(st.Total, 1))).Style(style.Width(320)).Label(label)
	// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(locales.PlaylistImportMatchingNote()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(640))
	ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
		s.button("import-stop", locales.PlaylistImportStop(), false).OnClick(func() {
			go s.importsOf().Stop()
		})
		s.importCancel()
	})
}

// importHalted tells why the looking stopped on its own, with a way to
// try again, or to review what was found.
func (s *shell) importHalted(st app.ImportStatus) {
	imp := s.importsOf()
	s.alert(locales.PlaylistImportHaltTitle(), errorText(st.Halt), func() {
		s.button("import-again", locales.WidgetsTryAgain(), true).OnClick(func() {
			imp.TryAgain()
		})
		s.button("import-review", locales.PlaylistImportReview(), false).OnClick(func() {
			go imp.Stop()
		})
		s.importCancel()
	})
}

// importDone tells what an import came to, and opens where its songs
// went.
func (s *shell) importDone(res app.ImportResult, err error) {
	switch {
	case err != nil:
		s.notes = append(s.notes, noticeOf(err))
		return
	case res.Liked:
		s.notes = append(s.notes, notice(locales.PlaylistImportDoneLiked(res.Added)))
		s.navigate("/library/liked")
	case len(res.Mixes) == 1:
		mix := res.Mixes[0]
		s.actionToasts = append(s.actionToasts, actionToast{locales.PlaylistImportDoneMix(res.Added, mix.Title),
			locales.PlaylistImportOpen(), func() { s.navigate(playlistPath(mix.ID)) }})
		s.navigate(playlistPath(mix.ID))
	default:
		s.notes = append(s.notes, notice(locales.PlaylistImportDoneMixes(res.Added, len(res.Mixes))))
		s.navigate("/library/mixes")
	}
	s.imports = importView{watching: s.imports.watching}
}

// finishImport adds the songs ticked where the user chose, beside the
// main thread.
func (s *shell) finishImport(target app.ImportTarget) {
	iv := &s.imports
	iv.busy = true
	go func() {
		res, err := s.importsOf().Finish(context.Background(), target)
		s.update(func() {
			s.imports.busy = false
			s.importDone(res, err)
		})
	}()
}

// importTrackLine names a track found: its title and its artists.
func importTrackLine(t media.Track) string {
	if n := t.ArtistNames(); n != "" {
		return t.Title + " · " + n
	}
	return t.Title
}
