//go:build windows && (amd64 || arm64) && !noasio

package main

import "github.com/fzn0x/mixmusic/docs/trademarks"

// asioLogoPNG is Steinberg's ASIO Compatible logo, the PNG of the ASIO
// SDK's artwork as it is, which the builds that play through ASIO drivers
// show (asio.go).
var asioLogoPNG = trademarks.ASIO
