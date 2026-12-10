//go:build !darwin || ios || !(amd64 || arm64)

package app

// sharingName returns "": only macOS names a computer apart from its host
// name.
func sharingName() string { return "" }
