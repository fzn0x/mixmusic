//go:build windows && (amd64 || arm64) && !noasio

package app

// A build for Windows, on x64 and on Arm, plays through ASIO drivers
// (#928), with the definitions of internal/audio/asio, which is under the
// GPL, version 3 only: the build is under the GPL, version 3, as a whole,
// and shows the package's license, and the ASIO SDK's.

import "github.com/fzn0x/mixmusic/internal/audio/asio"

// gplBuild is set as the build is under the GPL, version 3, as a whole.
const gplBuild = true

// outputNotices are the licenses of the audio output's code of other
// projects, which only some builds include.
var outputNotices = []Notice{{Name: ASIONotice, Text: asio.License}}
