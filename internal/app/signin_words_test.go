package app

import (
	"testing"

	"github.com/fzn0x/mixmusic/locales"
)

// TestYouTubeWindowClosedWords has a phone, a tablet or a TV say its
// sign-in page closed early, whichever view shows it, and a computer its
// window (#1401).
func TestYouTubeWindowClosedWords(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = false
	if got, want := youtubeWindowClosedWords(), locales.AccountSettingsYouTubeWindowClosed(); got != want {
		t.Errorf("a computer says %q, want %q", got, want)
	}
	onPhone = true
	if got, want := youtubeWindowClosedWords(), locales.AccountSettingsYouTubeWindowClosedDevice(); got != want {
		t.Errorf("a phone says %q, want %q", got, want)
	}
}
