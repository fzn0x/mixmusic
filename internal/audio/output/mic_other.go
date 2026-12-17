//go:build !(windows && (amd64 || arm64)) && !(darwin && !ios && (amd64 || arm64)) && !(linux && !android && (amd64 || arm64)) && !((ios || android) && (amd64 || arm64))

package output

// CaptureMicrophone returns ErrNoMicrophone: only Windows, macOS, Linux and
// the phones of amd64 and arm64 hear a microphone.
func CaptureMicrophone(write func([]float32)) (Hearing, error) { return nil, ErrNoMicrophone }
