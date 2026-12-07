package alac

// predict undoes the adaptive prediction of n samples of a channel, of
// size bits: out[j] is the residual pc[j] plus the prediction of the
// samples before it, by the coefficients of a filter of order active,
// shifted down by denShift, which adapt to each sample as they go, as
// the encoder's did. Order 0 leaves the residuals as they are, and 31 is
// the first difference, without coefficients. pc and out may be the same
// for order 31 only.
func predict(pc, out []int32, n int, coefs []int16, active, size, denShift int) {
	if n <= 0 {
		return
	}
	shift := uint(32 - size)
	out[0] = pc[0]
	switch active {
	case 0:
		copy(out[1:n], pc[1:n])
		return
	case 31:
		prev := out[0]
		for j := 1; j < n; j++ {
			prev = (pc[j] + prev) << shift >> shift
			out[j] = prev
		}
		return
	}
	// The first samples, before the filter has its order of them, as
	// first differences.
	for j := 1; j <= active && j < n; j++ {
		out[j] = (pc[j] + out[j-1]) << shift >> shift
	}
	var half int32
	if denShift > 0 {
		half = 1 << (denShift - 1)
	}
	lim := active + 1
	for j := lim; j < n; j++ {
		top := out[j-lim]
		var sum int32
		for k := range active {
			sum += int32(coefs[k]) * (out[j-1-k] - top)
		}
		del := pc[j]
		del0 := del
		sg := sign(del)
		del += top + (sum+half)>>denShift
		out[j] = del << shift >> shift
		// The coefficients move toward what would have predicted the
		// sample better, from the farthest back, until the residual is
		// spent.
		switch {
		case sg > 0:
			for k := active - 1; k >= 0; k-- {
				dd := top - out[j-1-k]
				sgn := sign(dd)
				coefs[k] -= int16(sgn)
				del0 -= int32(active-k) * ((sgn * dd) >> denShift)
				if del0 <= 0 {
					break
				}
			}
		case sg < 0:
			for k := active - 1; k >= 0; k-- {
				dd := top - out[j-1-k]
				sgn := sign(dd)
				coefs[k] += int16(sgn)
				del0 -= int32(active-k) * ((-sgn * dd) >> denShift)
				if del0 >= 0 {
					break
				}
			}
		}
	}
}

// sign is 1, 0 or -1, as i is positive, 0 or negative.
func sign(i int32) int32 {
	switch {
	case i > 0:
		return 1
	case i < 0:
		return -1
	}
	return 0
}
