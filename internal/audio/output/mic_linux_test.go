//go:build linux && !android && (amd64 || arm64)

package output

import (
	"errors"
	"syscall"
	"testing"
)

// TestMicErrors: PulseAudio's and ALSA's errors of a microphone missing,
// or held by another app, are the microphone's.
func TestMicErrors(t *testing.T) {
	for _, c := range []struct {
		got, want error
	}{
		{pulseMicError(paErrNoEntity, "No such entity"), ErrNoMicrophone},
		{pulseMicError(paErrBusy, "Device or resource busy"), ErrMicrophoneBusy},
		{alsaMicError(-int32(syscall.ENOENT), "No such file or directory"), ErrNoMicrophone},
		{alsaMicError(-int32(syscall.ENODEV), "No such device"), ErrNoMicrophone},
		{alsaMicError(-int32(syscall.EBUSY), "Device or resource busy"), ErrMicrophoneBusy},
	} {
		if !errors.Is(c.got, c.want) {
			t.Errorf("got %v, want %v", c.got, c.want)
		}
	}
	for _, err := range []error{pulseMicError(6, "Connection refused"), alsaMicError(-int32(syscall.EIO), "Input/output error")} {
		if errors.Is(err, ErrNoMicrophone) || errors.Is(err, ErrMicrophoneBusy) {
			t.Errorf("got %v", err)
		}
	}
}
