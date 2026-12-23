package main

import (
	"github.com/egoist/mygo/ui"
)

// statePages1 is the shell's state of Home, Explore, Search and the Library, which the files of that
// area keep: a field here is the shell's (s.field). What the window shows
// that changes is a *ui.Signal, or a value a signal derives.
type statePages1 struct {
	// homePivotSig, homeEditSig and homeResetSig back homePivot,
	// homeEditing and homeResetting.
	homePivotSig *ui.Signal[int]
	homeEditSig  *ui.Signal[bool]
	homeResetSig *ui.Signal[bool]
	// tabsEditSig and tabsResetSig back tabsEditing and tabsResetting.
	tabsEditSig  *ui.Signal[bool]
	tabsResetSig *ui.Signal[bool]
	// clearHistorySig and loadingMoreSig back clearHistoryAsks and
	// loadingMoreOf.
	clearHistorySig *ui.Signal[bool]
	loadingMoreSig  *ui.Signal[bool]
	// searchScopeSig and searchPivotSig back searchScopeOf and
	// searchPivotOf.
	searchScopeSig *ui.Signal[int]
	searchPivotSig *ui.Signal[int]
	// detailsSig, renameSig and deleteMixSig back detailsOf, renameOf and
	// deleteMixOf: the subjects of the dialogs that edit playlists and
	// mixes (nil, or the zero value, for none).
	detailsSig   *ui.Signal[*detailsEdit]
	renameSig    *ui.Signal[mixSubject]
	deleteMixSig *ui.Signal[mixSubject]
}

// signalOf makes *p, a signal of v, as it is first asked for.
func signalOf[T comparable](p **ui.Signal[T], v T) *ui.Signal[T] {
	if *p == nil {
		*p = ui.NewSignal(v)
	}
	return *p
}

// homePivot is the pivot of Home chosen, as its index among the pivots
// shown (home.go).
func (s *shell) homePivot() *ui.Signal[int] { return signalOf(&s.homePivotSig, 0) }

// homeEditing is whether Home shows as the user edits it (homeedit.go).
func (s *shell) homeEditing() *ui.Signal[bool] { return signalOf(&s.homeEditSig, false) }

// homeResetting is whether Edit home asks to reset Home.
func (s *shell) homeResetting() *ui.Signal[bool] { return signalOf(&s.homeResetSig, false) }

// tabsEditing is whether the Library shows Edit tabs (librarytabs.go).
func (s *shell) tabsEditing() *ui.Signal[bool] { return signalOf(&s.tabsEditSig, false) }

// tabsResetting is whether Edit tabs asks to reset the tabs.
func (s *shell) tabsResetting() *ui.Signal[bool] { return signalOf(&s.tabsResetSig, false) }

// clearHistoryAsks is whether Clear history asks (library.go).
func (s *shell) clearHistoryAsks() *ui.Signal[bool] { return signalOf(&s.clearHistorySig, false) }

// loadingMoreOf is whether more of the liked songs on Spotify is on its way.
func (s *shell) loadingMoreOf() *ui.Signal[bool] { return signalOf(&s.loadingMoreSig, false) }

// searchScopeOf is the services the search covers, as an index of
// searchScopes; s.searchScope keeps it for what reads it in handlers.
func (s *shell) searchScopeOf() *ui.Signal[int] { return signalOf(&s.searchScopeSig, s.searchScope) }

// searchPivotOf is the pivot of the search chosen, as an index of
// searchPivots.
func (s *shell) searchPivotOf() *ui.Signal[int] { return signalOf(&s.searchPivotSig, s.searchPivot) }

// detailsOf is the playlist the dialog of its details edits, nil for none
// (playlistdetails.go).
func (s *shell) detailsOf() *ui.Signal[*detailsEdit] { return signalOf(&s.detailsSig, nil) }

// mixSubject is a mix a dialog asks about, by its ID and title.
type mixSubject struct{ id, title string }

// renameOf is the mix the dialog that renames mixes renames, the zero value
// for none (collection.go).
func (s *shell) renameOf() *ui.Signal[mixSubject] { return signalOf(&s.renameSig, mixSubject{}) }

// deleteMixOf is the mix the dialog that deletes mixes asks about, the zero
// value for none (mixsync.go).
func (s *shell) deleteMixOf() *ui.Signal[mixSubject] { return signalOf(&s.deleteMixSig, mixSubject{}) }
