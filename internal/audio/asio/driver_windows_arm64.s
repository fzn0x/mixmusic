//go:build !noasio

// This file is part of MixMusic's asio package, under the GNU General Public
// License, version 3 only (LICENSE).

#include "textflag.h"

// callDouble<> is called as a C function, by syscall.SyscallN: R0 holds the
// driver, R1 the bits of a double, R2 the method. Windows on Arm passes a
// method's first double in D0 (F0 here), which Go's syscalls on arm64 don't
// set: callDouble copies R1 there, and branches to the method, which
// returns to SyscallN. It leaves R0 and R1 as they are: a method that is a
// Go callback, which can't take a double, reads the bits from R1 as an
// integer, as a fake driver's do on amd64 too. It has no frame, and
// changes F0 alone, which a call may change.
TEXT callDouble<>(SB),NOSPLIT|NOFRAME,$0-0
	FMOVD	R1, F0
	B	(R2)

// callDoubleAddr holds callDouble's address, as golang.org/x/sys's
// trampolines' are held: Go code can't name a symbol of this file alone.
GLOBL	·callDoubleAddr(SB), RODATA, $8
DATA	·callDoubleAddr(SB)/8, $callDouble<>(SB)
