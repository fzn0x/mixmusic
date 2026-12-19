package output

import (
	"encoding/binary"
	"math"
	"slices"
	"testing"
)

// TestPackASIOFormats checks the formats ASIO drivers take that WASAPI's
// and ALSA's don't: 16, 18 and 20 bits in the bottom of 32, of their sign
// above, and floats of 64 bits.
func TestPackASIOFormats(t *testing.T) {
	src := []float32{0.5, -0.5, -1, 1, 0}
	var d dither
	int32s := func(b []byte) []int32 {
		out := make([]int32, len(b)/4)
		for i := range out {
			out[i] = int32(binary.LittleEndian.Uint32(b[4*i:]))
		}
		return out
	}
	for _, c := range []struct {
		f    sampleFormat
		want []int32
	}{
		{low16Samples, []int32{16384, -16384, -32768, 32767, 0}},
		{low18Samples, []int32{65536, -65536, -131072, 131071, 0}},
		{low20Samples, []int32{262144, -262144, -524288, 524287, 0}},
		{low24Samples, []int32{4194304, -4194304, -8388608, 8388607, 0}},
	} {
		b := make([]byte, 4*len(src))
		pack(b, src, c.f, &d)
		if got := int32s(b); !slices.Equal(got, c.want) {
			t.Errorf("%d bits in 32: %v, want %v", c.f.bits, got, c.want)
		}
	}
	b := make([]byte, 8*len(src))
	pack(b, []float32{0.1, -1, 3}, float64Samples, &d)
	for i, want := range []float64{float64(float32(0.1)), -1, 3} {
		if got := math.Float64frombits(binary.LittleEndian.Uint64(b[8*i:])); got != want {
			t.Errorf("float64 %d = %v, want %v", i, got, want)
		}
	}
	// A track of more than 16 bits is dithered into 16 in 32 as into 16:
	// a sample between two steps lands on one or the other.
	b = make([]byte, 4*1000)
	more := make([]float32, 1000)
	for i := range more {
		more[i] = 0.25 + 0.5/32768
	}
	pack(b, more, low16Samples, &d)
	steps := map[int32]bool{}
	for _, n := range int32s(b) {
		steps[n] = true
	}
	for n := range steps {
		if n < 8191 || n > 8194 {
			t.Errorf("dithered to %d, far from 8192", n)
		}
	}
	if len(steps) < 2 {
		t.Errorf("not dithered: %v", steps)
	}
}

func TestPackChannel(t *testing.T) {
	frames := []float32{0.5, -0.25, 0.25, -0.5, 0, 1}
	scratch := make([]float32, 3)
	var d dither
	for ch, want := range [][]int16{{16384, 8192, 0}, {-8192, -16384, 32767}} {
		b := make([]byte, 6)
		packChannel(b, frames, ch, 2, int16Samples, scratch, &d)
		for i, w := range want {
			if got := int16(binary.LittleEndian.Uint16(b[2*i:])); got != w {
				t.Errorf("channel %d, frame %d = %d, want %d", ch, i, got, w)
			}
		}
	}
}
