package ape

// filtersOf are the adaptive filters of each compression level, as their
// taps and the bits their sums are shifted by, in the order a residual
// passes through them.
var filtersOf = map[int][]struct {
	taps  int
	shift uint
}{
	1000: {},
	2000: {{16, 11}},
	3000: {{64, 11}},
	4000: {{32, 10}, {256, 13}},
	5000: {{16, 11}, {256, 13}, {1280, 15}},
}

// predictor undoes the prediction of a channel's samples: the filters of
// the compression level, then one of a few taps, which sees the other
// channel, and last a fixed one of the sample before.
type predictor struct {
	filters []*filter
	// own holds the channel's last value and the differences before it,
	// and other those of the other channel; mOwn and mOther their weights,
	// which adapt by one at each sample.
	own, mOwn     [4]int32
	other, mOther [5]int32
	// last is the last value before the fixed predictor, lastOut the last
	// sample, and lastOther the other channel's.
	last, lastOut, lastOther int32
	// wide is set to sum in 64 bits rather than 32, and wrapped once a sum
	// passes 32 bits, where the two differ.
	wide, wrapped bool
}

func newPredictor(level int) *predictor {
	p := &predictor{}
	for _, f := range filtersOf[level] {
		p.filters = append(p.filters, newFilter(f.taps, f.shift))
	}
	return p
}

// reset goes back to the state a frame starts in.
func (p *predictor) reset() {
	for _, f := range p.filters {
		f.reset()
	}
	*p = predictor{filters: p.filters, wide: p.wide, mOwn: [4]int32{360, 317, -109, 98}}
}

func (p *predictor) setWide(wide bool) {
	p.wide = wide
	for _, f := range p.filters {
		f.wide = wide
	}
}

// next returns the sample whose residual is v, where other is the sample
// of the other channel it was predicted from, 0 without one.
func (p *predictor) next(v, other int32) int32 {
	for _, f := range p.filters {
		v = f.next(v)
		p.wrapped = p.wrapped || f.wrapped
	}
	o := &p.own
	o[3], o[2], o[1], o[0] = o[2], o[1], p.last-o[0], p.last
	t := &p.other
	b := other - p.lastOther*31>>5
	p.lastOther = other
	t[4], t[3], t[2], t[1], t[0] = t[3], t[2], t[1], b-t[0], b

	m, n := &p.mOwn, &p.mOther
	a64 := int64(o[0])*int64(m[0]) + int64(o[1])*int64(m[1]) + int64(o[2])*int64(m[2]) + int64(o[3])*int64(m[3])
	b64 := int64(t[0])*int64(n[0]) + int64(t[1])*int64(n[1]) + int64(t[2])*int64(n[2]) + int64(t[3])*int64(n[3]) + int64(t[4])*int64(n[4])
	sum := (int32(a64) + int32(b64)>>1) >> 10
	if wide := int32((a64 + b64>>1) >> 10); wide != sum {
		p.wrapped = true
		if p.wide {
			sum = wide
		}
	}
	p.last = v + sum

	if s := -sign(v); s != 0 {
		for i, x := range o {
			m[i] -= sign(x) * s
		}
		for i, x := range t {
			n[i] -= sign(x) * s
		}
	}
	p.lastOut = p.last + p.lastOut*31>>5
	return p.lastOut
}

// sign returns -1, 0 or 1, as v is.
func sign(v int32) int32 { return v>>31 | int32(uint32(-v)>>31) }

// history is how many samples a filter's buffers hold past its taps, so
// that they move back only once in as many.
const history = 512

// filter is an adaptive filter of many taps: each weighs one of the last
// samples, and its weight moves by how the residual went.
type filter struct {
	shift uint
	m     []int16
	// in holds the samples given, and by what each moves its weight; at is
	// where the next go, after as many as the filter has taps.
	in, by []int16
	at     int
	// mean is the running mean of the samples' sizes.
	mean          int32
	wide, wrapped bool
}

func newFilter(taps int, shift uint) *filter {
	return &filter{shift: shift, m: make([]int16, taps), in: make([]int16, taps+history), by: make([]int16, taps+history), at: taps}
}

func (f *filter) reset() {
	clear(f.m)
	clear(f.in)
	clear(f.by)
	f.at, f.mean, f.wrapped = len(f.m), 0, false
}

// next returns the sample whose residual is v.
func (f *filter) next(v int32) int32 {
	n := len(f.m)
	if f.at == len(f.in) {
		copy(f.in, f.in[f.at-n:])
		copy(f.by, f.by[f.at-n:])
		f.at = n
	}
	sum := dotAdapt(f.m, f.in[f.at-n:f.at], f.by[f.at-n:f.at], -sign(v))
	half := int32(1) << (f.shift - 1)
	out := v + (sum+half)>>f.shift
	if sum+half < sum {
		f.wrapped = true
		if f.wide {
			out = v + int32((int64(sum)+int64(half))>>f.shift)
		}
	}

	size := out
	if size < 0 {
		size = -size
	}
	var by int16
	switch {
	case size > f.mean*3:
		by = 32
	case size > f.mean*4/3:
		by = 16
	case size > 0:
		by = 8
	}
	if out >= 0 {
		by = -by
	}
	b := f.by[f.at-8 : f.at+1]
	b[8] = by
	b[7] >>= 1
	b[6] >>= 1
	b[0] >>= 1
	f.mean += (size - f.mean) / 16
	f.in[f.at] = int16(max(-1<<15, min(out, 1<<15-1)))
	f.at++
	return out
}

// dotAdaptGo returns the sum of m times in, in 32 bits, and then adds by
// times s, which is -1, 0 or 1, to m. The three are as long, a multiple of
// 16.
func dotAdaptGo(m, in, by []int16, s int32) int32 {
	var sum int32
	k := int16(s)
	for len(m) >= 8 && len(in) >= 8 && len(by) >= 8 {
		a, x, d := (*[8]int16)(m), (*[8]int16)(in), (*[8]int16)(by)
		sum += int32(a[0])*int32(x[0]) + int32(a[1])*int32(x[1]) + int32(a[2])*int32(x[2]) + int32(a[3])*int32(x[3]) +
			int32(a[4])*int32(x[4]) + int32(a[5])*int32(x[5]) + int32(a[6])*int32(x[6]) + int32(a[7])*int32(x[7])
		a[0] += d[0] * k
		a[1] += d[1] * k
		a[2] += d[2] * k
		a[3] += d[3] * k
		a[4] += d[4] * k
		a[5] += d[5] * k
		a[6] += d[6] * k
		a[7] += d[7] * k
		m, in, by = m[8:], in[8:], by[8:]
	}
	return sum
}
