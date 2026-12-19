package app

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/locales"
)

// TestNotOwnFileNamesTheDevice has the error of a file that isn't one of
// the music say this device on a phone and this computer on a computer, in
// the words of the interface (#1401).
func TestNotOwnFileNamesTheDevice(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{false, true} {
		onPhone = phone
		want, other := locales.OwnFileNotMusic(), locales.OwnFileNotMusicDevice()
		if phone {
			want, other = other, want
		}
		for _, err := range []error{localfiles.ErrNotOwnFile, fmt.Errorf("choosing: %w", localfiles.ErrNotOwnFile)} {
			got := ErrorText(err)
			if !strings.Contains(got, want) || strings.Contains(got, other) {
				t.Errorf("phone %v says %q, want %q", phone, got, want)
			}
			if phone && strings.Contains(got, "computer") {
				t.Errorf("a phone's error names the computer: %q", got)
			}
		}
	}
	if errors.Is(errors.New("x"), localfiles.ErrNotOwnFile) {
		t.Fatal("any error is the sentinel")
	}
}
