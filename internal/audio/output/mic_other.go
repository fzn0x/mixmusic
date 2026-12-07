//go:build !(windows && (amd64 || arm64)) && !(darwin && !ios && (amd64 || arm64)) && !(linux && !android && (amd64 || arm64))

package output

// CaptureMicrophone returns ErrNoMicrophone: only Windows, macOS and Linux
// hear a microphone, and phones none, as they have no song recognition.
func CaptureMicrophone(write func([]float32)) (Hearing, error) { return nil, ErrNoMicrophone }
