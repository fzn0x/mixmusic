package app

import (
	"testing"

	"github.com/fzn0x/mixmusic/internal/playlistio"
	"github.com/fzn0x/mixmusic/locales"
)

// TestImportLibraryTooBigWords says a library's XML past its own limit in
// the words of the interface, with its own size (#926).
func TestImportLibraryTooBigWords(t *testing.T) {
	if got := ErrorText(importReadError(playlistio.ErrLibraryTooBig)); got != locales.PlaylistImportErrLibraryTooBig() {
		t.Errorf("%q, want %q", got, locales.PlaylistImportErrLibraryTooBig())
	}
}
