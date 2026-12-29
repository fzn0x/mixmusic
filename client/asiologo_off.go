//go:build !(windows && (amd64 || arm64)) || noasio

package main

// asioLogoPNG is Steinberg's ASIO Compatible logo, which a build that
// plays through no ASIO driver doesn't show (asiologo_windows.go).
var asioLogoPNG []byte
