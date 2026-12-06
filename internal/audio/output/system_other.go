//go:build !(windows && (amd64 || arm64)) && !(darwin && !ios && (amd64 || arm64)) && !(linux && !android && (amd64 || arm64))

package output

// CaptureSystem returns ErrNoLoopback: only Windows, macOS and Linux hear
// what the computer plays.
func CaptureSystem(write func([]float32)) (Hearing, error) { return nil, ErrNoLoopback }
