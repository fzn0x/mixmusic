//go:build !(windows && amd64) || noasio

package settings

// ASIODrivers reports whether MixMusic's own player plays through ASIO
// drivers (#928): not in this build, as on Windows on Arm, with -tags
// noasio, and on every other system (asio_windows.go).
const ASIODrivers = false
