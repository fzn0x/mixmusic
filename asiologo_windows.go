//go:build windows && (amd64 || arm64) && !noasio

package main

import _ "embed"

// asioLogoPNG is Steinberg's ASIO Compatible logo, the PNG of the ASIO
// SDK's artwork as it is, which the builds that play through ASIO drivers
// show (asio.go).
//
//go:embed docs/trademarks/ASIO-compatible-logo-Steinberg-TM-BW.png
var asioLogoPNG []byte
