package app

import (
	"context"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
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

// TestRemotePageAwayNamesTheDevice has a phone or a tablet say a paired
// computer shares the network with this device, and a computer with this
// computer (#1300).
func TestRemotePageAwayNamesTheDevice(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, tc := range []struct {
		phone bool
		want  string
	}{
		{false, locales.RemotePageAway("Studio")},
		{true, locales.RemotePageAwayDevice("Studio")},
	} {
		onPhone = tc.phone
		if got := remotePageAwayWords("Studio"); got != tc.want {
			t.Errorf("phone %v: %q, want %q", tc.phone, got, tc.want)
		}
	}
}

// TestExportAndTagErrorsNameTheDevice has a phone, a tablet or a TV say a
// track that didn't export, or a song whose tags didn't change, isn't on
// this device, where a computer says this computer (#1400).
func TestExportAndTagErrorsNameTheDevice(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, tc := range []struct {
		phone         bool
		export, local string
	}{
		{false, locales.ExportNotOnComputer(), locales.LocalTagsNotOnComputer()},
		{true, locales.ExportNotOnComputerDevice(), locales.LocalTagsNotOnComputerDevice()},
	} {
		onPhone = tc.phone
		// A file track with no music on this device to find it in has no
		// file to export: exportOne fails before it reads anything.
		_, err := (&App{}).exportOne(context.Background(), media.Track{ID: "file:gone", Source: media.SourceFile}, t.TempDir(), exportPlace{}, nil, nil)
		if err == nil {
			t.Fatalf("phone %v: a track with no file exported", tc.phone)
		}
		if got := ErrorWords(err); got != tc.export {
			t.Errorf("phone %v: an export says %q, want %q", tc.phone, got, tc.export)
		}
		_, err = pathOf("yt:aaaaaaaaaaa")
		if err == nil {
			t.Fatalf("phone %v: a YouTube track has a file", tc.phone)
		}
		if got := ErrorWords(err); got != tc.local {
			t.Errorf("phone %v: a tag edit says %q, want %q", tc.phone, got, tc.local)
		}
	}
}
