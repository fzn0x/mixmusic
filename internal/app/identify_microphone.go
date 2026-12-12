package app

// The microphone as a source of song recognition (#638): a take hears the
// room, as a song in a shop, a car or on another device, through the
// system's default input device, which opens as the take starts and
// closes as it ends: on a song named, on Cancel, as its sheet closes,
// which cancels it, and as the app goes to the background, or the
// computer to sleep (cancelMicrophoneTake). On a phone it is the phone's
// microphone (#1305). The system's permission is checked first
// (microphone.go): macOS, iOS and Android ask the user once, Windows'
// privacy settings may keep the microphone from desktop apps, and Linux
// asks nothing. MixMusic pauses what it plays here during the take, as the
// microphone would hear it too, and plays it again after.

import (
	"context"
	"errors"

	"github.com/fzn0x/mixmusic/internal/audio/output"
	"github.com/fzn0x/mixmusic/internal/recognize"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// captureMicrophone starts hearing the microphone, and microphoneAllowed
// checks the system's permission first, which tests replace.
var (
	captureMicrophone = output.CaptureMicrophone
	microphoneAllowed = askMicrophone
)

// identifyMicrophone names the song the microphone hears, with what
// MixMusic plays here paused, once the system lets MixMusic have it.
func (a *App) identifyMicrophone(ctx context.Context, seq uint64, client *recognize.Client) (recognize.Song, error) {
	if err := microphoneAllowed(ctx); err != nil {
		return recognize.Song{}, &recognize.Error{Kind: recognize.Capture, Err: err}
	}
	if err := a.pauseAndSettle(ctx); err != nil {
		return recognize.Song{}, err
	}
	st := a.identifier()
	st.hearing.Store(true)
	defer st.hearing.Store(false)
	return hear(ctx, client, st.recording(seq, output.Rate, 1), captureMicrophone)
}

// IdentifyMicrophoneSettings reports whether the sheet offers Open
// settings for a take of source that named no song for err: of the
// microphone, which the system refused MixMusic, or which heard silence,
// as one muted or blocked does, where the system has a page of the
// microphone's permission.
func IdentifyMicrophoneSettings(err error, source string) bool {
	if source != settings.IdentifyMicrophone || !microphonePage {
		return false
	}
	return errors.Is(err, output.ErrMicrophoneRefused) || recognize.KindOf(err) == recognize.Silence
}

// OpenMicrophoneSettings opens the system's page of the microphone's
// permission: System Settings › Privacy & Security › Microphone on macOS,
// Settings › Privacy & security › Microphone on Windows, MixMusic's page
// of the settings on a phone.
func (a *App) OpenMicrophoneSettings() error { return openMicrophoneSettings() }

// cancelMicrophoneTake ends the take that hears the microphone, if one
// does, as the app goes to the background, which a phone keeps the
// microphone from, or the computer to sleep: what MixMusic paused plays
// again, as for Cancel. A take that waits for the permission's dialog,
// which covers a phone's app, goes on.
func (a *App) cancelMicrophoneTake() {
	st := a.identifier()
	if st.hearing.Load() {
		a.IdentifyCancel()
	}
}
