//go:build !noasio

// This file is part of MixMusic's asio package, under the GNU General Public
// License, version 3 only (LICENSE).

package asio

import (
	"math"
	"syscall"
	"unsafe"
)

// callDoubleAddr is the address of callDouble<>, which
// driver_windows_arm64.s sets.
var callDoubleAddr uintptr

// callDouble calls the method of d at slot with rate, a double, as IASIO's
// canSampleRate and setSampleRate take one (iasiodrv.h:41, 43). Windows on
// Arm passes it in D0, where Go's syscalls on arm64 put nothing: callDouble<>
// copies its bits there from the integer argument after d. d is converted
// in SyscallN's own argument list, whose //go:uintptrkeepalive keeps it for
// the call, as Release's is.
func (d *Driver) callDouble(slot uintptr, rate float64) int32 {
	r, _, _ := syscall.SyscallN(callDoubleAddr, uintptr(unsafe.Pointer(d)), uintptr(math.Float64bits(rate)), slot)
	return int32(r)
}
