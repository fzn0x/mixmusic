package main

import "github.com/egoist/mygo/ui"

// stateLyrics2 is the shell's state of the lyrics' sources, their search and
// edit, their translation and the lines chosen to share, which the files of
// those keep: a field here is the shell's (s.field).
type stateLyrics2 struct {
	// pickVersion counts the lines of lyrics chosen to share and let go of
	// (lyricsshare.go).
	pickVersion *ui.Signal[int]

	// The dialogs of the lyrics' sources (lyricspick.go): Search by title
	// and artist… is open, its title and artist, whether it searches, its
	// source filter, and a count of what it found and previewed; Edit
	// lyrics… is open, its text, why it couldn't be kept, and whether it
	// saves.
	pickSearchOpenSig, pickSearchingSig, pickEditOpenSig, pickEditSavingSig *ui.Signal[bool]
	pickSearchTitleSig, pickSearchArtistSig, pickSearchFilterSig            *ui.Signal[string]
	pickEditTextSig, pickEditProblemSig                                     *ui.Signal[string]
	pickSearchVerSig                                                        *ui.Signal[int]
}

// pickVer is the signal counting the lines chosen to share.
func (s *shell) pickVer() *ui.Signal[int] { return signalOf(&s.pickVersion, 0) }

func (s *shell) pickSearchOpen() *ui.Signal[bool]    { return signalOf(&s.pickSearchOpenSig, false) }
func (s *shell) pickSearching() *ui.Signal[bool]     { return signalOf(&s.pickSearchingSig, false) }
func (s *shell) pickSearchTitle() *ui.Signal[string] { return signalOf(&s.pickSearchTitleSig, "") }
func (s *shell) pickSearchArtist() *ui.Signal[string] {
	return signalOf(&s.pickSearchArtistSig, "")
}
func (s *shell) pickSearchFilter() *ui.Signal[string] {
	return signalOf(&s.pickSearchFilterSig, "")
}
func (s *shell) pickSearchVer() *ui.Signal[int]      { return signalOf(&s.pickSearchVerSig, 0) }
func (s *shell) pickEditOpen() *ui.Signal[bool]      { return signalOf(&s.pickEditOpenSig, false) }
func (s *shell) pickEditSaving() *ui.Signal[bool]    { return signalOf(&s.pickEditSavingSig, false) }
func (s *shell) pickEditText() *ui.Signal[string]    { return signalOf(&s.pickEditTextSig, "") }
func (s *shell) pickEditProblem() *ui.Signal[string] { return signalOf(&s.pickEditProblemSig, "") }

// pickSearchChanged tells the search dialog that what it found, previewed
// or expanded changed.
func (s *shell) pickSearchChanged() { s.pickSearchVer().Set(s.pickSearchVer().Peek() + 1) }
