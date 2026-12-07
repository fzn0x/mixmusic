package output

// The microphone, as song recognition hears the room through it (#638):
// CaptureMicrophone opens the default input device for a take, and only
// for it. Each system's own file opens it: WASAPI on Windows
// (mic_windows.go), an input queue on macOS (mic_darwin.go), PulseAudio
// or ALSA on Linux (mic_linux.go).

import "errors"

var (
	// ErrNoMicrophone is returned where the system has no input device, or
	// none to open: on phones, which hear no microphone here, too.
	ErrNoMicrophone = errors.New("output: no microphone found")
	// ErrMicrophoneBusy is returned where another app holds the
	// microphone for itself.
	ErrMicrophoneBusy = errors.New("output: another app is using the microphone")
	// ErrMicrophoneRefused is returned where the system keeps the
	// microphone from MixMusic: macOS once the user refused it, Windows
	// while Settings › Privacy & security › Microphone keeps it from
	// desktop apps.
	ErrMicrophoneRefused = errors.New("output: the permission to use the microphone was refused")
)

// microphoneError reports whether err is one of the microphone's own,
// which a system tells of the microphone itself, not of how MixMusic
// asked for it.
func microphoneError(err error) bool {
	return errors.Is(err, ErrNoMicrophone) || errors.Is(err, ErrMicrophoneBusy) || errors.Is(err, ErrMicrophoneRefused)
}
