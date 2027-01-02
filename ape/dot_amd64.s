#include "textflag.h"

// func dotAdaptASM(m, in, by *int16, n int, s int32) int32
//
// SSE2, which every amd64 processor has: 16 taps a turn. X6 holds the sum,
// and X7 s in each of its words.
TEXT ·dotAdaptASM(SB), NOSPLIT, $0-44
	MOVQ	m+0(FP), DI
	MOVQ	in+8(FP), SI
	MOVQ	by+16(FP), DX
	MOVQ	n+24(FP), CX
	MOVL	s+32(FP), AX
	MOVL	AX, X7
	PSHUFLW	$0, X7, X7
	PSHUFD	$0, X7, X7
	PXOR	X6, X6

loop:
	MOVOU	(DI), X0
	MOVOU	16(DI), X1
	MOVOU	(SI), X2
	MOVOU	16(SI), X3
	PMADDWL	X0, X2
	PMADDWL	X1, X3
	PADDL	X2, X6
	PADDL	X3, X6
	MOVOU	(DX), X4
	MOVOU	16(DX), X5
	PMULLW	X7, X4
	PMULLW	X7, X5
	PADDW	X4, X0
	PADDW	X5, X1
	MOVOU	X0, (DI)
	MOVOU	X1, 16(DI)
	ADDQ	$32, DI
	ADDQ	$32, SI
	ADDQ	$32, DX
	SUBQ	$16, CX
	JGT	loop

	PSHUFD	$0x4E, X6, X0
	PADDL	X0, X6
	PSHUFD	$0xB1, X6, X0
	PADDL	X0, X6
	MOVL	X6, ret+40(FP)
	RET
