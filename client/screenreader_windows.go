package main

import (
	"syscall"
	"unsafe"
)

var procSystemParametersInfoW = user32.NewProc("SystemParametersInfoW")

// systemReaderRuns asks Windows whether a screen reader runs. NVDA and JAWS set a
// flag of the system's while they do. Narrator doesn't, and notes it in the
// registry.
func systemReaderRuns() bool {
	const getScreenReader = 0x46 // SPI_GETSCREENREADER
	var on int32
	ok, _, _ := procSystemParametersInfoW.Call(getScreenReader, 0, uintptr(unsafe.Pointer(&on)), 0)
	return ok != 0 && on != 0 || narratorRuns()
}

// narratorRuns reads RunningState, which Narrator sets to 1 as it starts.
func narratorRuns() bool {
	path, err := syscall.UTF16PtrFromString(`Software\Microsoft\Narrator\NoRoam`)
	if err != nil {
		return false
	}
	name, err := syscall.UTF16PtrFromString("RunningState")
	if err != nil {
		return false
	}
	var key syscall.Handle
	if syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, path, 0, syscall.KEY_QUERY_VALUE, &key) != nil {
		return false
	}
	defer syscall.RegCloseKey(key)
	var kind, state uint32
	size := uint32(unsafe.Sizeof(state))
	err = syscall.RegQueryValueEx(key, name, nil, &kind, (*byte)(unsafe.Pointer(&state)), &size)
	return err == nil && kind == syscall.REG_DWORD && state != 0
}
