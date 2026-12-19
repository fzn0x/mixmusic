package app

import (
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/audio/output"
	"github.com/fzn0x/mixmusic/internal/recognize"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestIdentifyMicrophoneErrorsNameTheDevice has a take that finds no
// microphone offer another source on a computer only, as a phone, a tablet
// or a TV has none to choose, and has a refused microphone point at this
// device's settings, not the phone's (#1401).
func TestIdentifyMicrophoneErrorsNameTheDevice(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	none := &recognize.Error{Kind: recognize.Capture, Err: output.ErrNoMicrophone}
	refused := &recognize.Error{Kind: recognize.Capture, Err: output.ErrMicrophoneRefused}
	onPhone = false
	if got := IdentifyErrorText(none, settings.IdentifyMicrophone); got != locales.IdentifyErrorNoMicrophone() {
		t.Errorf("a computer says %q", got)
	}
	onPhone = true
	if got := IdentifyErrorText(none, settings.IdentifyMicrophone); got != locales.IdentifyErrorNoMicrophoneDevice() || strings.Contains(got, "another source") || !strings.Contains(got, "Plug one in") {
		t.Errorf("a phone says %q", got)
	}
	if got := IdentifyErrorText(refused, settings.IdentifyMicrophone); strings.Contains(got, "phone's") {
		t.Errorf("a refusal says %q on a phone, a tablet or a TV", got)
	}
}
