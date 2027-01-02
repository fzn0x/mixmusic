#include "textflag.h"

// func dotAdaptASM(m, in, by *int16, n int, s int32) int32
//
// NEON, which every arm64 processor has: 16 taps a turn. V6 and V7 hold
// the sum, and V5 s in each of its halfwords.
TEXT ·dotAdaptASM(SB), NOSPLIT, $0-44
	MOVD	m+0(FP), R0
	MOVD	in+8(FP), R1
	MOVD	by+16(FP), R2
	MOVD	n+24(FP), R3
	MOVW	s+32(FP), R4
	VDUP	R4, V5.H8
	VEOR	V6.B16, V6.B16, V6.B16
	VEOR	V7.B16, V7.B16, V7.B16

loop:
	VLD1	(R0), [V0.H8, V1.H8]
	VLD1.P	32(R1), [V2.H8, V3.H8]
	VLD1.P	32(R2), [V16.H8, V17.H8]
	VSMLAL	V0.H4, V2.H4, V6.S4
	VSMLAL2	V0.H8, V2.H8, V7.S4
	VSMLAL	V1.H4, V3.H4, V6.S4
	VSMLAL2	V1.H8, V3.H8, V7.S4
	VMLA	V5.H8, V16.H8, V0.H8
	VMLA	V5.H8, V17.H8, V1.H8
	VST1.P	[V0.H8, V1.H8], 32(R0)
	SUBS	$16, R3, R3
	BGT	loop

	VADD	V7.S4, V6.S4, V6.S4
	VADDV	V6.S4, V6
	VMOV	V6.S[0], R0
	MOVW	R0, ret+40(FP)
	RET
