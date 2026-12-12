package app

// The microphone's permission, through MyGo's permissionflow, on computers
// and on phones (#1305): macOS and iOS ask the user once, Android asks
// RECORD_AUDIO and keeps whether it asked, Windows' privacy settings may
// keep the microphone from desktop apps, and Linux asks nothing.

import (
	"context"
	"errors"
	"runtime"

	"github.com/egoist/mygo/plugins/permissionflow"

	"github.com/fzn0x/mixmusic/internal/audio/output"
)

// microphonePage tells whether the system has a page of the microphone's
// permission: macOS, Windows and phones do (Go's GOOS is android and ios
// there), and Linux keeps none. A phone's is the app's own page of the
// system's settings.
const microphonePage = runtime.GOOS != "linux"

// askMicrophone checks the system's permission of the microphone before a
// take hears it. Not asked yet, macOS, iOS and Android ask the user, and
// this waits for their answer. Refused, or kept from desktop apps on
// Windows, it returns output.ErrMicrophoneRefused. Linux keeps no such
// permission.
func askMicrophone(ctx context.Context) error {
	st, err := permissionflow.Check(permissionflow.Microphone)
	if errors.Is(err, errors.ErrUnsupported) {
		return nil
	}
	if err == nil && st == permissionflow.NotDetermined {
		st, err = permissionflow.Request(ctx, permissionflow.Microphone)
	}
	if err != nil {
		return err
	}
	if st == permissionflow.Denied {
		return output.ErrMicrophoneRefused
	}
	return nil
}

// openMicrophoneSettings opens the system's page of the microphone's
// permission.
func openMicrophoneSettings() error { return permissionflow.OpenSettings(permissionflow.Microphone) }
