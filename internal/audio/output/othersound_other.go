//go:build !((windows || (darwin && !ios) || (linux && !android)) && (amd64 || arm64))

package output

// OtherSoundAvailable reports false: only 64-bit Windows, macOS and Linux
// read what other apps play.
func OtherSoundAvailable() bool { return false }

// WatchOtherSound fails with ErrNoOtherSound: only 64-bit Windows, macOS
// and Linux read what other apps play.
func WatchOtherSound(WatchOptions) (stop func(), err error) { return nil, ErrNoOtherSound }
