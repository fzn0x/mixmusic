//go:build windows && (amd64 || arm64)

package main

import (
	"syscall"

	"github.com/egoist/mygo"
)

var (
	user32                = syscall.NewLazyDLL("user32.dll")
	procGetWindowLongPtrW = user32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtrW = user32.NewProc("SetWindowLongPtrW")
)

const (
	// gwlExStyle is GWL_EXSTYLE, the index of a window's extended style.
	gwlExStyle = -20
	// wsExNoActivate is WS_EX_NOACTIVATE: a click doesn't make the window
	// the foreground one.
	wsExNoActivate = 0x08000000
)

// keepKeyboardAway has a click on the floating lyrics leave the keyboard
// in the app it is in: their window never becomes the foreground window
// (WS_EX_NOACTIVATE), as MyGo's flyouts that don't take the keyboard. It
// still moves from a drag, and its buttons still take their clicks.
func keepKeyboardAway(w *mygo.Window) {
	hwnd := w.NativeHandle()
	if hwnd == 0 {
		return
	}
	index := int32(gwlExStyle)
	ex, _, _ := procGetWindowLongPtrW.Call(hwnd, uintptr(index))
	procSetWindowLongPtrW.Call(hwnd, uintptr(index), ex|wsExNoActivate)
}
