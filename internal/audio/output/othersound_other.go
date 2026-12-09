//go:build !(windows && (amd64 || arm64))

package output

// WatchOtherSound fails with ErrNoOtherSound: only 64-bit Windows reads
// what other apps play so far. The macOS and Linux readings (#671) take
// their systems out of this file's build constraint, and read, as any app
// that holds a sound stream open, in files of their own, as the other
// readings of the system do (system_darwin.go, system_linux.go), with the
// same WatchOptions and the same OtherSound.
func WatchOtherSound(WatchOptions) (stop func(), err error) { return nil, ErrNoOtherSound }
