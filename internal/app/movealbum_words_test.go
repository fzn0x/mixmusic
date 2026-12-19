package app

import (
	"testing"

	"github.com/egoist/mygo/i18n"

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

// TestMoveToOwnAlbumIsWorded has Move to album's error for a song that is
// on the chosen album already come as a message of the catalog, shown in
// en-XA, not as its raw English (#1401).
func TestMoveToOwnAlbumIsWorded(t *testing.T) {
	was := i18n.Locale()
	i18n.SetLocaleFunc(func() string { return "en-XA" })
	t.Cleanup(func() { i18n.SetLocaleFunc(func() string { return was }) })
	got := ErrorText(localfiles.ErrAlreadyOnAlbum)
	if got != locales.ErrorLocalFilesAlreadyOnAlbum() || got == localfiles.ErrAlreadyOnAlbum.Error() {
		t.Errorf("%q, want the message of the catalog", got)
	}
}
