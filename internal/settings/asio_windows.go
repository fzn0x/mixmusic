//go:build windows && amd64 && !noasio

package settings

// ASIODrivers reports whether MixMusic's own player plays through ASIO
// drivers (#928): on Windows on x64, unless built with -tags noasio, as
// the builds of internal/audio/output's ASIO host are.
const ASIODrivers = true
