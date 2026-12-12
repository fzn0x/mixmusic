package app

import (
	"testing"

	"github.com/fzn0x/mixmusic/locales"
)

// TestLocalFileErrorsNameTheDevice has the errors of a local track, album
// and artist say this device on a phone or a tablet, and this computer on
// a computer (#1267).
func TestLocalFileErrorsNameTheDevice(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, tc := range []struct {
		phone                              bool
		missing, notIndexed, album, artist string
	}{
		{false, locales.ErrorLocalFilesMissing(), locales.ErrorLocalFilesNotIndexed(), locales.LocalAlbumGone(), locales.LocalArtistGone()},
		{true, locales.ErrorLocalFilesMissingDevice(), locales.ErrorLocalFilesNotIndexedDevice(), locales.LocalAlbumGoneDevice(), locales.LocalArtistGoneDevice()},
	} {
		onPhone = tc.phone
		for name, got := range map[string][2]string{
			"missing":    {ErrorWords(fileMissing()), tc.missing},
			"notIndexed": {ErrorWords(notIndexed("file:x")), tc.notIndexed},
			"album":      {localAlbumGone(), tc.album},
			"artist":     {localArtistGone(), tc.artist},
		} {
			if got[0] != got[1] {
				t.Errorf("phone %v, %s: %q, want %q", tc.phone, name, got[0], got[1])
			}
		}
	}
}
