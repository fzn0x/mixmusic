//go:build amd64 || arm64

package ape

// dotAdapt does what dotAdaptGo does, by the processor's vectors: a seek
// decodes up to 27 seconds of a file of the highest level, whose filters
// have 1552 taps.
func dotAdapt(m, in, by []int16, s int32) int32 {
	n := len(m)
	if n == 0 || n%16 != 0 || len(in) < n || len(by) < n {
		panic("ape: a filter of a length of its own")
	}
	return dotAdaptASM(&m[0], &in[0], &by[0], n, s)
}

//go:noescape
func dotAdaptASM(m, in, by *int16, n int, s int32) int32
