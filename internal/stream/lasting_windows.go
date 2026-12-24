//go:build windows

package stream

import (
	"path/filepath"
	"syscall"
	"unsafe"
)

var getDriveType = syscall.NewLazyDLL("kernel32.dll").NewProc("GetDriveTypeW")

// driveFixed is GetDriveTypeW's answer of a fixed disk.
const driveFixed = 3

// lastingFile reports whether the file at path is on a fixed disk: not a
// USB drive, an SD card or a network share, which Safely Remove or a
// dropped connection takes away while a Source holds the file open.
func lastingFile(path string) bool {
	vol := filepath.VolumeName(path)
	if vol == "" {
		return false
	}
	root, err := syscall.UTF16PtrFromString(vol + `\`)
	if err != nil {
		return false
	}
	t, _, _ := getDriveType.Call(uintptr(unsafe.Pointer(root)))
	return t == driveFixed
}
