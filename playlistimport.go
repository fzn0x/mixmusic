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
	"slices"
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

// importView is what the page that imports playlists keeps of an import:
// the page's own, which outlives its parts made again. Another import
// starts another (resetImport).
type importView struct {
	pasted *ui.Signal[string]
	// table is the table whose columns the user names, fields what they
	// chose each holds, and header whether its first row names them.
	table  *playlistio.Table
	fields []*ui.Signal[string]
	header *ui.Signal[bool]
	// picks are the lists the user picks.
	picks []*ui.Signal[bool]
	// The review: which songs show, where they go, the mix chosen, the new
	// mix's name, of the list named, and whether they are being added.
	show, where *ui.Signal[int]
	mix, name   *ui.Signal[string]
	named       string
	busy        *ui.Signal[bool]
}

// importState is what the import page keeps, made as it is first asked for.
func (s *shell) importState() *ui.Signal[*importView] {
	if s.importSig == nil {
		s.importSig = ui.NewSignal(newImportView())
	}
	return s.importSig
}

func newImportView() *importView {
	return &importView{pasted: ui.NewSignal(""), show: ui.NewSignal(importShowAll), where: ui.NewSignal(importToNew),
		mix: ui.NewSignal(""), name: ui.NewSignal(""), busy: ui.NewSignal(false)}
}

// resetImport has the page forget what it kept of the import before.
func (s *shell) resetImport() { s.importState().Set(newImportView()) }

// importNow is where the import is, which the page follows, from the first
// time it is asked for until the window closes.
func (s *shell) importNow() *ui.Signal[app.ImportStatus] {
	if s.importStat == nil {
		imp := s.importsOf()
		st := ui.NewSignalFunc(imp.Status(), nil)
		s.importStat = st
		s.stop = append(s.stop, imp.Watch(func() { s.update(func() { st.Set(imp.Status()) }) }))
	}
	return s.importStat
}

// importStage is what the page shows: what it kept, the step the import is
// at, and the table and how many lists it is of. Its parts are made again
// as it changes; what changes at a step follows importNow.
type importStage struct {
	view  *importView
	step  app.ImportStep
	table *playlistio.Table
	lists int
}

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
	t := s.buttonBase().Key("import-tile").Style(style.Width(k.tileWidth()), style.NoShrink(true), style.Direction(style.Vertical), style.Align(style.Start), style.Cursor(style.CursorPointer)).
		Label(locales.PlaylistImportTitle()).OnClick(s.openImport)
	if !k.cards {
		t.Style(style.Height(k.tileWidth()), style.Justify(style.SpaceBetween), style.Padding(16), style.Background(k.tile(3)), style.Radius(k.radius)).Children(func() {
			ui.Text(k.words(locales.PlaylistImportTitle())).Style(style.FontSize(k.size(1.5)), style.FontWeight(style.Weight(k.titleWeight())), style.Font(k.display), style.TextColor(k.tileText))
			ui.Text(about).Style(style.FontSize(k.smallSize()), style.TextColor(k.tileText))
		})
		return
	}
	pad := k.cardPad()
	t.Style(style.Gap(8), style.Padding(pad, pad, pad+4), style.Radius(k.radiusSm+pad), style.Background(k.surface), s.hover(style.Background(k.surface2))).Children(func() {
		ui.Box().Style(style.Width(k.cover), style.Height(k.cover), style.Radius(k.radiusSm), style.Background(k.tile(3)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Icon(icon("download")).Style(style.FontSize(k.cover/4), style.TextColor(k.tileText))
		})
		ui.Column().Style(style.Width(k.cover), style.Gap(2)).Children(func() {
			ui.Text(locales.PlaylistImportTitle()).Style(style.FontSize(k.bodySize()), style.SingleLine(true), k.labelAttr())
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
				s.tell(noticeOf(err))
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
		s.resetImport()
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
					s.tell(player.Notice{Message: locales.PlaylistImportTextFailed(errorText(err)), Error: true})
					return
				}
				s.resetImport()
			})
		}()
	})
}

// importOpened tells of the files an import couldn't read.
func (s *shell) importOpened(o app.ImportOpened, err error) {
	switch n := len(o.Failed); {
	case n == 1:
		f := o.Failed[0]
		s.tell(player.Notice{Message: locales.PlaylistImportFailed(f.Name, errorText(f.Err)), Error: true})
	case n > 1:
		f := o.Failed[0]
		s.tell(player.Notice{Message: locales.PlaylistImportFailedSeveral(n, f.Name, errorText(f.Err)), Error: true})
	case err != nil:
		s.tell(noticeOf(err))
	}
}

// importPage is the page that imports playlists, at the import's step.
func (s *shell) importPage() {
	st, view := s.importNow(), s.importState()
	s.pageScroll(func() {
		s.pageHeader(locales.PlaylistImportTitle(), nil, nil)
		ui.Column().Style(style.Gap(16), style.AlignSelf(style.Stretch)).Children(func() {
			ui.DynamicOn(func() importStage {
				now := st.Get()
				return importStage{view.Get(), now.Step, now.Table, len(now.Lists)}
			}, func(at importStage) {
				switch at.step {
				case app.ImportColumns:
					s.importColumns(at.view, at.table)
				case app.ImportPick:
					s.importPick(at.view)
				case app.ImportMatching:
					s.importMatching()
				case app.ImportHalted:
					s.importHalted()
				case app.ImportReview:
					s.importReview(at.view)
				default:
					s.importStart(at.view)
				}
			})
		})
	})
	s.importReplaceDialog()
}

// importStart is the page before the user chose what to import: files,
// or text to paste.
func (s *shell) importStart(iv *importView) {
	k := &s.lk
	// Phones and tablets take no files dropped on the window.
	intro := locales.PlaylistImportIntro()
	if onPhone {
		intro = locales.PlaylistImportIntroPhone()
	}
	ui.Text(intro).Style(style.FontSize(k.bodySize()), style.MaxWidth(720))
	s.button("import-choose", locales.PlaylistImportChoose(), true).OnClick(s.chooseImportFiles)
	s.scrollsAlone(func() {
		s.keyboardArea(ui.TextArea(iv.pasted), fieldURL).Placeholder(locales.PlaylistImportPastePlaceholder()).Key("import-paste").
			Style(style.Height(160), style.MaxWidth(720)).Label(locales.PlaylistImportPasteLabel())
	})
	s.button("import-paste-go", locales.PlaylistImportPasteButton(), false).Disabled(func() bool { return strings.TrimSpace(iv.pasted.Get()) == "" }).OnClick(func() {
		s.importText(iv.pasted.Peek())
	})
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
func (s *shell) importColumns(iv *importView, t *playlistio.Table) {
	k := &s.lk
	labels := fieldLabels()
	if iv.table != t {
		iv.table, iv.header = t, ui.NewSignal(len(t.Rows) > 1)
		iv.fields = make([]*ui.Signal[string], t.Width())
		for i := range iv.fields {
			iv.fields[i] = ui.NewSignal(labels[0])
		}
	}
	ui.Text(locales.PlaylistImportColumnsHint(t.Name)).Style(style.FontSize(k.bodySize()))
	s.pointerKeys(ui.Checkbox(iv.header, locales.PlaylistImportHeaderRow()).Key("import-header"))
	ui.Row().Style(style.Gap(16), style.Wrap(true)).Children(func() {
		for col, field := range iv.fields {
			ui.Column().Style(style.Gap(6), style.Width(180)).Children(func() {
				s.selectOf(field, labels).Key("import-column-" + count(col)).Style(style.Width(180)).
					Label(locales.PlaylistImportColumn(col + 1))
				for r := range min(5, len(t.Rows)) {
					cell := ""
					if col < len(t.Rows[r]) {
						cell = t.Rows[r][col]
					}
					ui.Text(cell).Style(style.FontSize(k.smallSize()), style.SingleLine(true), style.MaxWidth(180), style.TextColor(func() style.Color {
						if r == 0 && iv.header.Get() {
							return k.muted
						}
						return k.text
					}))
				}
			})
		}
	})
	// fields are what the columns hold, and named is whether one names the
	// songs.
	fields := func() []playlistio.Field {
		out := make([]playlistio.Field, len(iv.fields))
		for i, f := range iv.fields {
			if j := slices.Index(labels, f.Get()); j >= 0 {
				out[i] = playlistio.Fields[j]
			}
		}
		return out
	}
	named := ui.NewMemo(func() bool {
		return slices.ContainsFunc(fields(), func(f playlistio.Field) bool {
			switch f {
			case playlistio.FieldTitle, playlistio.FieldVideoID, playlistio.FieldURL, playlistio.FieldSpotifyURI:
				return true
			}
			return false
		})
	})
	unnamed := func() bool { return !named.Get() }
	ui.Show(unnamed, func() {
		ui.Text(locales.PlaylistImportColumnsNeed()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
	})
	imp := s.importsOf()
	ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
		s.button("import-columns-go", locales.PlaylistImportContinue(), true).Disabled(unnamed).OnClick(func() {
			imp.SetColumns(ui.Untrack(fields), iv.header.Peek())
		})
		s.button("import-skip", locales.PlaylistImportSkipFile(), false).OnClick(imp.SkipTable)
		s.importCancel()
	})
}

// importCancel drops the import.
func (s *shell) importCancel() {
	s.button("import-cancel", locales.LibraryCancel(), false).OnClick(func() {
		go s.importsOf().Cancel()
		s.resetImport()
	})
}

// importPick has the user pick the lists to import, of several: the
// playlists of a data download, or of several files.
func (s *shell) importPick(iv *importView) {
	k := &s.lk
	lists := s.importNow().Peek().Lists
	if len(iv.picks) != len(lists) {
		iv.picks = make([]*ui.Signal[bool], len(lists))
		for i, l := range lists {
			iv.picks[i] = ui.NewSignal(l.Picked)
		}
	}
	ui.Text(locales.PlaylistImportPickHint()).Style(style.FontSize(k.bodySize()))
	ui.Column().Style(style.Gap(8)).Children(func() {
		for i, l := range lists {
			s.pointerKeys(ui.Checkbox(iv.picks[i], locales.PlaylistImportPickList(l.Name, l.Songs)).Key("import-pick-" + count(i)))
		}
	})
	picks := func() []bool {
		out := make([]bool, len(iv.picks))
		for i, on := range iv.picks {
			out[i] = on.Get()
		}
		return out
	}
	ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
		s.button("import-pick-go", locales.PlaylistImportContinue(), true).Disabled(func() bool { return !slices.Contains(picks(), true) }).OnClick(func() {
			s.importsOf().Pick(ui.Untrack(picks))
		})
		s.importCancel()
	})
}

// importMatching shows how far the looking for the songs is, which the
// user may stop, to review what was found, or cancel.
func (s *shell) importMatching() {
	k := &s.lk
	st := s.importNow()
	label := func() string { return locales.PlaylistImportMatching(st.Get().Done, st.Get().Total) }
	ui.Text(label).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())))
	ui.ProgressBar(func() float64 { return float64(st.Get().Done) / float64(max(st.Get().Total, 1)) }).Style(style.Width(320)).Label(label)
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
func (s *shell) importHalted() {
	imp := s.importsOf()
	s.alertMet(locales.PlaylistImportHaltTitle(), errorText(s.importNow().Peek().Halt), func() {
		s.button("import-again", locales.WidgetsTryAgain(), true).OnClick(imp.TryAgain)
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
		s.tell(noticeOf(err))
		return
	case res.Liked:
		s.tell(notice(locales.PlaylistImportDoneLiked(res.Added)))
		s.navigate("/library/liked")
	case len(res.Mixes) == 1:
		mix := res.Mixes[0]
		s.tellAction(actionToast{locales.PlaylistImportDoneMix(res.Added, mix.Title),
			locales.PlaylistImportOpen(), func() { s.navigate(playlistPath(mix.ID)) }})
		s.navigate(playlistPath(mix.ID))
	default:
		s.tell(notice(locales.PlaylistImportDoneMixes(res.Added, len(res.Mixes))))
		s.navigate("/library/mixes")
	}
	s.resetImport()
}

// finishImport adds the songs ticked where the user chose, beside the
// main thread.
func (s *shell) finishImport(iv *importView, target app.ImportTarget) {
	iv.busy.Set(true)
	go func() {
		res, err := s.importsOf().Finish(context.Background(), target)
		s.update(func() {
			iv.busy.Set(false)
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
