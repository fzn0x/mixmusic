//go:build !(linux && !android && (amd64 || arm64))

package output

// ServerName returns the sound server that answers as PulseAudio's on
// Linux: "" here.
func ServerName() string { return "" }
