//go:build !(linux && !android && (amd64 || arm64))

package output

// systemRawDevices returns none: only Linux's cards have raw devices a
// stream plays on to itself alone.
func systemRawDevices() []Device { return nil }
