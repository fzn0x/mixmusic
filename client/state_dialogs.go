package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
)

// stateDialogs is the shell's state of the dialogs of backups, exports, imports and tags, which the files of that
// area keep: a field here is the shell's (s.field). What the window shows
// that changes is a *ui.Signal, or a value a signal derives.
//
// Each dialog of a subject shows while its signal holds one, nil for none:
// a new subject is a dialog of its own, so that what an earlier one asked
// for lands nowhere (showing).
type stateDialogs struct {
	// chooseSig is the dialog of Choose playlists… (savechoose.go).
	chooseSig *ui.Signal[*playlistChoice]
	// coverSig is the dialog of a mix's cover (mixcover.go).
	coverSig *ui.Signal[*mixCovering]
	// copiesSig is the dialog of a song's copies (copies.go).
	copiesSig *ui.Signal[*copiesView]
	// ownFileSig is the dialog of Play my own file… (ownfile.go).
	ownFileSig *ui.Signal[*ownFileView]
	// tagsSig is the dialog of Edit info… and Edit album…, and moveSig that
	// of Move to album… (localtags.go).
	tagsSig *ui.Signal[*tagEditor]
	moveSig *ui.Signal[*albumMover]
	// videoSig is the panel of a video of lyrics (sharevideo.go).
	videoSig *ui.Signal[*shareVideo]
	// replaceSig is the dialog that replaces what an import found of a song
	// (playlistimport_review.go).
	replaceSig *ui.Signal[*importReplace]
	// importSig is what the page that imports playlists keeps (importState),
	// and importStat where the import is (importNow, playlistimport.go).
	importSig  *ui.Signal[*importView]
	importStat *ui.Signal[app.ImportStatus]
}

// subjectOf is the signal at p of the subject a dialog shows, made as it is
// first asked for.
func subjectOf[T any](p **ui.Signal[*T]) *ui.Signal[*T] {
	if *p == nil {
		*p = ui.NewSignal[*T](nil)
	}
	return *p
}

func (s *shell) chooseSubject() *ui.Signal[*playlistChoice] { return subjectOf(&s.chooseSig) }
func (s *shell) coverSubject() *ui.Signal[*mixCovering]     { return subjectOf(&s.coverSig) }
func (s *shell) copiesSubject() *ui.Signal[*copiesView]     { return subjectOf(&s.copiesSig) }
func (s *shell) ownFileSubject() *ui.Signal[*ownFileView]   { return subjectOf(&s.ownFileSig) }
func (s *shell) tagsSubject() *ui.Signal[*tagEditor]        { return subjectOf(&s.tagsSig) }
func (s *shell) moveSubject() *ui.Signal[*albumMover]       { return subjectOf(&s.moveSig) }
func (s *shell) shareVideoSubject() *ui.Signal[*shareVideo] { return subjectOf(&s.videoSig) }
func (s *shell) replaceSubject() *ui.Signal[*importReplace] { return subjectOf(&s.replaceSig) }

// showing reports whether the dialog of sig shows v still: what v asked
// for, which comes later, is for it alone.
func showing[T any](sig *ui.Signal[*T], v *T) bool { return sig.Peek() == v }

// numbered is an item of a short list, and its place in it.
type numbered[T any] struct {
	i    int
	item T
}

// forEach makes a row of each of items with row, which is given its place:
// as items changes, the rows whose place holds the same item are kept. For
// the short lists of a dialog, as what a search found.
func forEach[T any](items func() []T, row func(i int, item T)) {
	ui.For(func() []numbered[T] {
		var out []numbered[T]
		for i, it := range items() {
			out = append(out, numbered[T]{i, it})
		}
		return out
	}, func(n numbered[T]) int { return n.i }, func(n numbered[T]) { row(n.i, n.item) })
}

// problemLine tells in a dialog why what it did failed, while problem
// holds it.
func (s *shell) problemLine(problem *ui.Signal[string]) {
	k := &s.lk
	ui.Show(func() bool { return problem.Get() != "" }, func() {
		s.errorAlert(ui.Text(problem).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger)), problem.Get)
	})
}
