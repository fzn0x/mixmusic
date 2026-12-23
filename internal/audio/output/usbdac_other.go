//go:build !linux

package output

import (
	"errors"
	"runtime"
)

// pumpThread locks the goroutine of a USB DAC's stream to its thread, for
// good, as on Android (usbdac_linux.go), where the driver plays: other
// systems run it in tests alone.
func pumpThread() { runtime.LockOSThread() }

// driverOf asks Linux's usbfs which driver has an interface of a USB
// device, as on Android (usbdac_linux.go): other systems have none.
func driverOf(fd, iface int) (string, error) { return "", errors.ErrUnsupported }
