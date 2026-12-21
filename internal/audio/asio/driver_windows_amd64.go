//go:build !noasio

// This file is part of MixMusic's asio package, under the GNU General Public
// License, version 3 only (LICENSE).

package asio

import "math"

// callDouble calls the method of d at slot with rate, a double, as IASIO's
// canSampleRate and setSampleRate take one (iasiodrv.h:41, 43). Go's
// syscalls on amd64 pass the first four arguments in both the integer and
// the floating-point registers, as Windows on x64 passes a double in the
// argument's slot of XMM1: its bits, as an integer, reach the method as a
// double. A method that is a Go callback reads them as an integer.
func (d *Driver) callDouble(slot uintptr, rate float64) int32 {
	return d.call(slot, uintptr(math.Float64bits(rate)))
}
