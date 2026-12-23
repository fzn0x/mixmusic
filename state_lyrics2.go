package main

import "github.com/egoist/mygo/ui"

// stateLyrics2 is the shell's state of the lyrics' sources, their search and
// edit, their translation and the lines chosen to share, which the files of
// those keep: a field here is the shell's (s.field).
type stateLyrics2 struct {
	// pickVersion counts the lines of lyrics chosen to share and let go of
	// (lyricsshare.go).
	pickVersion *ui.Signal[int]
}

// pickVer is the signal counting the lines chosen to share.
func (s *shell) pickVer() *ui.Signal[int] { return signalOf(&s.pickVersion, 0) }
