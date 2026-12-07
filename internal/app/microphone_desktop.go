//go:build !ios && !android

package app

// The microphone's permission, through MyGo's permissionflow, which a
// phone's build leaves out (microphone_phone.go): its native code would
// come in with it.

import (
	"context"
	"errors"
	"runtime"

	"github.com/egoist/mygo/plugins/permissionflow"

	"github.com/fzn0x/mixmusic/internal/audio/output"
)

// microphonePage tells whether the system has a page of the microphone's
// permission: macOS and Windows do, and Linux keeps none.
const microphonePage = runtime.GOOS == "darwin" || runtime.GOOS == "windows"

// askMicrophone checks the system's permission of the microphone before a
// take hears it. Not asked yet, macOS asks the user, and this waits for
// their answer. Refused on macOS, or kept from desktop apps on Windows,
// it returns output.ErrMicrophoneRefused. Linux keeps no such permission.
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
