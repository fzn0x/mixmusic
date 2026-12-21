//go:build !(windows && (amd64 || arm64)) || noasio

package app

// A build that includes no code under the GPL, version 3 only: but for
// Windows, on x64 and on Arm, and with -tags noasio there
// (notices_asio_windows.go).

// gplBuild is set as the build is under the GPL, version 3, as a whole.
const gplBuild = false

// outputNotices are the licenses of the audio output's code of other
// projects, which only some builds include.
var outputNotices []Notice
