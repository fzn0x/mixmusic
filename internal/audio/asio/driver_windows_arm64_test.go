//go:build !noasio

// This file is part of MixMusic's asio package, under the GNU General Public
// License, version 3 only (LICENSE).

package asio

import (
	"math"
	"syscall"
	"testing"
	"unsafe"
)

// TestCallDouble calls the C runtime's _fpclass(double), Arm64 code of
// Microsoft's compiler, which reads its argument from D0, through
// callDouble<>, with a value of each class but the signaling NaN's and the
// negative denormal's. The values are bits, which no Go code loads into a
// floating-point register, so that D0 holds this call's double only if the
// stub put it there: one it kept from the last call is of another class.
// The classes are the _FPCLASS_ values of the Windows SDK's float.h.
func TestCallDouble(t *testing.T) {
	fpclass := syscall.NewLazyDLL("ucrtbase.dll").NewProc("_fpclass")
	if err := fpclass.Find(); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name  string
		bits  uint64
		class int32
	}{
		{"1", 0x3ff0000000000000, 0x0100},      // _FPCLASS_PN
		{"-1", 0xbff0000000000000, 0x0008},     // _FPCLASS_NN
		{"0", 0x0000000000000000, 0x0040},      // _FPCLASS_PZ
		{"-0", 0x8000000000000000, 0x0020},     // _FPCLASS_NZ
		{"+Inf", 0x7ff0000000000000, 0x0200},   // _FPCLASS_PINF
		{"-Inf", 0xfff0000000000000, 0x0004},   // _FPCLASS_NINF
		{"NaN", 0x7ff8000000000001, 0x0002},    // _FPCLASS_QNAN, math.NaN()'s
		{"5e-324", 0x0000000000000001, 0x0080}, // _FPCLASS_PD, the least denormal
	} {
		// _fpclass takes no object: R0, 0, goes unread.
		r, _, _ := syscall.SyscallN(callDoubleAddr, 0, uintptr(c.bits), fpclass.Addr())
		if int32(r) != c.class {
			t.Errorf("_fpclass(%s) = %#x through callDouble<>, want %#x", c.name, int32(r), c.class)
		}
	}
}

// keptDriver is a driver of TestCallDoubleKeepsX0AndX1's, a package's
// variable: never on a goroutine's stack, which a callback may move.
var keptDriver Driver

// calledWith holds what keepsX0AndX1 was called with.
var calledWith struct{ x0, x1 uintptr }

// keepsX0AndX1 is a method of a driver as a Go callback: as the fake
// driver's in internal/audio/output, it takes the bits of a double as an
// integer, its second argument.
var keepsX0AndX1 = syscall.NewCallback(func(x0, x1 uintptr) uintptr {
	calledWith.x0, calledWith.x1 = x0, x1
	return 0x1234
})

// TestCallDoubleKeepsX0AndX1 calls a Go callback through callDouble: it
// gets the driver in X0 and the bits of the double in X1, which the stub
// leaves as they are, and its result comes back.
func TestCallDoubleKeepsX0AndX1(t *testing.T) {
	d := &keptDriver
	if r := d.callDouble(keepsX0AndX1, 44100); r != 0x1234 {
		t.Errorf("callDouble = %#x, want the method's 0x1234", r)
	}
	if want := uintptr(unsafe.Pointer(d)); calledWith.x0 != want {
		t.Errorf("X0 = %#x, want the driver, %#x", calledWith.x0, want)
	}
	if want := uintptr(math.Float64bits(44100)); calledWith.x1 != want {
		t.Errorf("X1 = %#x, want 44100's bits, %#x", calledWith.x1, want)
	}
}
