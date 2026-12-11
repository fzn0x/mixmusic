package loudness

import (
	"encoding/base64"
	"encoding/binary"
	"errors"
	"math"
)

// The loudness of an album played whole is that of its tracks' blocks
// together, gated as one (EBU R128, and ReplayGain's album gain): a
// Histogram keeps how many blocks of each tenth of an LU a track has, from
// the absolute gate up, as libebur128 does, so that the albums' are
// measured from their tracks' within a few hundredths of an LU.

const (
	// binWidth is a bin's width, in LU.
	binWidth = 0.1
	// bins counts the bins, from AbsoluteGate to +30 LUFS.
	bins = 1000
	// histogramVersion starts an encoded histogram.
	histogramVersion = 1
)

// Histogram counts a track's blocks of each loudness above AbsoluteGate,
// by bins of binWidth: bin i holds those from AbsoluteGate+i*binWidth.
// Its zero value holds none.
type Histogram struct {
	from   int
	counts []uint32
}

// ErrHistogram is returned for text that isn't an encoded histogram.
var ErrHistogram = errors.New("loudness: not a histogram of blocks")

// binOf is the bin of a block of power e, or -1 for one at or below the
// absolute gate.
func binOf(e float64) int {
	if e <= gate {
		return -1
	}
	return min(bins-1, max(0, int(math.Floor((loudnessOf(e)-AbsoluteGate)/binWidth))))
}

// gate is the power at AbsoluteGate.
var gate = power(AbsoluteGate)

// center is the loudness, in LUFS, that stands for the blocks of bin i.
func center(i int) float64 { return AbsoluteGate + (float64(i)+0.5)*binWidth }

// histogramOf counts blocks of power.
func histogramOf(blocks []float64) Histogram {
	var all [bins]uint32
	lo, hi := bins, -1
	for _, e := range blocks {
		if i := binOf(e); i >= 0 {
			all[i]++
			lo, hi = min(lo, i), max(hi, i)
		}
	}
	if hi < 0 {
		return Histogram{}
	}
	return Histogram{from: lo, counts: append([]uint32(nil), all[lo:hi+1]...)}
}

// Empty reports whether h counts no block: of audio shorter than a block,
// or silent.
func (h Histogram) Empty() bool { return len(h.counts) == 0 }

// Encode writes h as text: base64, without padding, of varints, its
// version, its first bin, how many follow, and their counts.
func (h Histogram) Encode() string {
	b := binary.AppendUvarint(nil, histogramVersion)
	b = binary.AppendUvarint(b, uint64(h.from))
	b = binary.AppendUvarint(b, uint64(len(h.counts)))
	for _, c := range h.counts {
		b = binary.AppendUvarint(b, uint64(c))
	}
	return base64.RawStdEncoding.EncodeToString(b)
}

// DecodeHistogram reads a histogram Encode wrote.
func DecodeHistogram(s string) (Histogram, error) {
	b, err := base64.RawStdEncoding.DecodeString(s)
	if err != nil {
		return Histogram{}, ErrHistogram
	}
	next := func() (uint64, bool) {
		v, n := binary.Uvarint(b)
		if n <= 0 {
			return 0, false
		}
		b = b[n:]
		return v, true
	}
	version, ok1 := next()
	from, ok2 := next()
	n, ok3 := next()
	if !ok1 || !ok2 || !ok3 || version != histogramVersion || from >= bins || n > bins-from {
		return Histogram{}, ErrHistogram
	}
	h := Histogram{from: int(from), counts: make([]uint32, n)}
	for i := range h.counts {
		c, ok := next()
		if !ok || c > math.MaxUint32 {
			return Histogram{}, ErrHistogram
		}
		h.counts[i] = uint32(c)
	}
	if len(b) > 0 {
		return Histogram{}, ErrHistogram
	}
	if n == 0 {
		return Histogram{}, nil
	}
	return h, nil
}

// Album returns the integrated loudness, in LUFS, of the tracks of hs
// played one after the other, as BS.1770-4 gates it, each block counted
// at the middle of its bin: ok is false when they count no block.
func Album(hs ...Histogram) (lufs float64, ok bool) {
	var all [bins]float64
	var sum, n float64
	for _, h := range hs {
		for i, c := range h.counts {
			all[h.from+i] += float64(c)
			sum += float64(c) * power(center(h.from+i))
			n += float64(c)
		}
	}
	if n == 0 {
		return 0, false
	}
	floor := loudnessOf(sum/n) - relativeGate
	sum, n = 0, 0
	for i, c := range all {
		if c > 0 && center(i) > floor {
			sum += c * power(center(i))
			n += c
		}
	}
	if n == 0 {
		return 0, false
	}
	return loudnessOf(sum / n), true
}
