//go:build windows && (amd64 || arm64) && !noasio

// Package trademarks holds the artwork of others' trademarks that MixMusic
// shows, as their owners made it. Only the builds that play through ASIO
// drivers have it.
package trademarks

import _ "embed"

// ASIO is Steinberg's ASIO Compatible logo, the PNG of the ASIO SDK's
// artwork as it is.
//
//go:embed ASIO-compatible-logo-Steinberg-TM-BW.png
var ASIO []byte
