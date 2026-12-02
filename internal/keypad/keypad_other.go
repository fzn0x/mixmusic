//go:build (!windows && !(linux && (amd64 || arm64))) || android

package keypad

func watch(uintptr, func() bool) (func(), error) { return nil, ErrUnsupported }
