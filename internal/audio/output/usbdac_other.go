//go:build !linux

package output

import "runtime"

// pumpThread locks the goroutine of a USB DAC's stream to its thread, for
// good, as on Android (usbdac_linux.go), where the driver plays: other
// systems run it in tests alone.
func pumpThread() { runtime.LockOSThread() }
