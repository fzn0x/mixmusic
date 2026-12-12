//go:build (ios || android) && (amd64 || arm64)

package output

import "github.com/fzn0x/mixmusic/internal/phoneaudio"

// CaptureMicrophone starts hearing the phone's microphone through
// internal/phoneaudio's Microphone: an AudioRecord on Android, an
// AVAudioEngine's input on iOS (#1305), as float32 mono at Rate, which
// write gets as it comes and must not block on. The permission is asked
// before (internal/app); refused, it is ErrMicrophoneRefused.
func CaptureMicrophone(write func([]float32)) (Hearing, error) {
	mic, err := phoneaudio.NewMicrophone()
	if err != nil {
		return nil, phoneMicError(err)
	}
	return hearPhone(mic, write)
}
