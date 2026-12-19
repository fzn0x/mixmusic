package app

import (
	"testing"

	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/locales"
)

// TestMoveToGoneAlbumNamesTheDevice has Move to album's error, onto an
// album whose files went, say this device on a phone, a tablet or a TV,
// and this computer on a computer, in the language's words (#1401).
func TestMoveToGoneAlbumNamesTheDevice(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, tc := range []struct {
		phone bool
		want  string
	}{
		{false, locales.LocalAlbumGone()},
		{true, locales.LocalAlbumGoneDevice()},
	} {
		onPhone = tc.phone
		if got := ErrorText(localfiles.ErrAlbumGone); got != tc.want {
			t.Errorf("phone %v: %q, want %q", tc.phone, got, tc.want)
		}
	}
}
