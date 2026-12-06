package alac

import (
	"errors"
	"math/bits"
	"math/rand/v2"
	"testing"
)

// The tests write packets of their own for what ffmpeg's encoder never
// writes: samples of 20 and 32 bits, a pair's low bytes kept apart in two
// bytes, samples as they are, the first difference, the data stream and
// fill elements, and broken packets.

// bitWriter writes bits most significant first.
type bitWriter struct {
	b []byte
	n int // bits written
}

func (w *bitWriter) bits(v uint64, n int) *bitWriter {
	for i := n - 1; i >= 0; i-- {
		if w.n%8 == 0 {
			w.b = append(w.b, 0)
		}
		if v>>i&1 != 0 {
			w.b[len(w.b)-1] |= 0x80 >> (w.n % 8)
		}
		w.n++
	}
	return w
}

// code writes v as code reads it: escaped to size bits past maxPrefix.
func (w *bitWriter) code(v, m, k uint32, size int) {
	q := v / m
	if q >= maxPrefix {
		w.bits(1<<maxPrefix-1, maxPrefix).bits(uint64(v), size)
		return
	}
	w.bits(1<<q-1, int(q)).bits(0, 1)
	if k == 1 {
		return
	}
	if r := v - q*m; r == 0 {
		w.bits(0, int(k)-1)
	} else {
		w.bits(uint64(r+1), int(k))
	}
}

// residuals writes the residuals as residuals reads them, with the
// stream's parameters of cfg and the factor pb.
func (w *bitWriter) residuals(cfg Config, rs []int32, size int, pb uint32) {
	mb := uint32(cfg.initialHistory)
	kb := uint32(cfg.riceLimit)
	wb := uint32(1)<<kb - 1
	zmode := uint32(0)
	for c := 0; c < len(rs); {
		k := min(uint32(31-bits.LeadingZeros32((mb>>qbShift)+3)), kb)
		r := rs[c]
		nd := uint32(2 * r)
		if r < 0 {
			nd = uint32(-2*r - 1)
		}
		v := nd - zmode
		w.code(v, uint32(1)<<k-1, k, size)
		c++
		mb = pb*(v+zmode) + mb - (pb*mb)>>qbShift
		if v > meanClamp {
			mb = meanClamp
		}
		zmode = 0
		if mb<<mmulShift < qb && c < len(rs) {
			zmode = 1
			k := uint32(bits.LeadingZeros32(mb)) - bitOff + (mb+moff)>>mdenShift
			run := uint32(0)
			for c+int(run) < len(rs) && rs[c+int(run)] == 0 && run < 65535 {
				run++
			}
			m := (uint32(1)<<k - 1) & wb
			if run/m >= maxPrefix {
				w.bits(1<<maxPrefix-1, maxPrefix).bits(uint64(run), runBits)
			} else {
				w.code(run, m, k, 0)
			}
			c += int(run)
			if run >= 65535 {
				zmode = 0
			}
			mb = 0
		}
	}
}

// element is a channel element a test writes.
type element struct {
	id      int // elemSCE, elemLFE or elemCPE
	samples [][]int32
	// partial writes the count of the samples; escape writes them as they
	// are; shifted is the bytes kept apart; mixBits and mixRes mix a
	// pair; diff codes the first differences.
	partial, escape bool
	shifted         int
	mixBits, mixRes int
	diff            bool
}

// write writes the element as cfg's stream of bps bits codes it: the
// residuals without a filter, but the first difference with diff.
func (w *bitWriter) element(cfg Config, e element) {
	w.bits(uint64(e.id), 3).bits(0, 4).bits(0, 12)
	head := e.shifted << 1
	if e.partial {
		head |= 8
	}
	if e.escape {
		head |= 1
	}
	w.bits(uint64(head), 4)
	n := len(e.samples[0])
	if e.partial {
		w.bits(uint64(n), 32)
	}
	bps := cfg.BitDepth
	if e.escape {
		for i := range n {
			for _, s := range e.samples {
				w.bits(uint64(uint32(s[i])), bps)
			}
		}
		return
	}
	w.bits(uint64(e.mixBits), 8).bits(uint64(uint8(int8(e.mixRes))), 8)
	pair := len(e.samples) == 2
	size := bps - 8*e.shifted
	if pair {
		size++
	}
	mode := 0
	if e.diff {
		mode = 1
	}
	for range e.samples {
		w.bits(uint64(mode<<4|9), 8).bits(4<<5, 8) // order 0, pb factor 4
	}
	// The high parts, mixed, and the low bytes.
	shift := uint(8 * e.shifted)
	hi := make([][]int32, len(e.samples))
	for c, s := range e.samples {
		hi[c] = make([]int32, n)
		for i, v := range s {
			hi[c][i] = v >> shift
		}
	}
	if e.shifted > 0 {
		for i := range n {
			for _, s := range e.samples {
				w.bits(uint64(uint32(s[i])&(1<<shift-1)), int(shift))
			}
		}
	}
	chans := hi
	if pair && e.mixRes != 0 {
		u, v := make([]int32, n), make([]int32, n)
		for i := range n {
			v[i] = hi[0][i] - hi[1][i]
			u[i] = hi[1][i] + int32(e.mixRes)*v[i]>>e.mixBits
		}
		chans = [][]int32{u, v}
	}
	cut := uint(32 - size)
	for _, x := range chans {
		rs := append([]int32(nil), x...)
		if e.diff {
			for i := n - 1; i > 0; i-- {
				rs[i] = (x[i] - x[i-1]) << cut >> cut
			}
		}
		w.residuals(cfg, rs, size, uint32(cfg.historyMult*4/4))
	}
}

// packet writes the elements, then an END.
func packet(cfg Config, es ...element) []byte {
	var w bitWriter
	for _, e := range es {
		w.element(cfg, e)
	}
	w.bits(elemEND, 3)
	return w.b
}

// noise makes n samples of each of channels, of bps bits, of loud noise,
// silence and quiet noise in turn.
func noise(channels, n, bps int, seed uint64) [][]int32 {
	rng := rand.New(rand.NewPCG(seed, 7))
	out := make([][]int32, channels)
	for c := range out {
		out[c] = make([]int32, n)
		for i := range n {
			var v int64
			switch i * 3 / n {
			case 0:
				v = rng.Int64N(1<<bps) - 1<<(bps-1)
			case 2:
				v = rng.Int64N(64) - 32
			}
			out[c][i] = int32(v)
		}
	}
	return out
}

func config(channels, bps, frame int) Config {
	return Config{FrameLength: frame, BitDepth: bps, Channels: channels, SampleRate: 48000,
		historyMult: 40, initialHistory: 10, riceLimit: 14, maxRun: 255}
}

// TestPacketsOfEveryKind decodes packets of each way of coding samples,
// of each bit depth, back as they were.
func TestPacketsOfEveryKind(t *testing.T) {
	for _, c := range []struct {
		name     string
		bps      int
		channels int
		e        element
	}{
		{"16-bit mono", 16, 1, element{id: elemSCE}},
		{"20-bit mono", 20, 1, element{id: elemSCE}},
		{"20-bit pair, mixed", 20, 2, element{id: elemCPE, mixBits: 2, mixRes: 3}},
		{"24-bit pair, a byte apart", 24, 2, element{id: elemCPE, shifted: 1, mixBits: 2, mixRes: 2}},
		{"24-bit pair, whole", 24, 2, element{id: elemCPE, mixBits: 1, mixRes: 1}},
		{"32-bit mono, 2 bytes apart", 32, 1, element{id: elemSCE, shifted: 2}},
		{"32-bit pair, 2 bytes apart", 32, 2, element{id: elemCPE, shifted: 2, mixBits: 2, mixRes: 4}},
		{"32-bit mono, whole", 32, 1, element{id: elemSCE}},
		{"16-bit pair, negative mix", 16, 2, element{id: elemCPE, mixBits: 3, mixRes: -2}},
		{"16-bit, first differences", 16, 2, element{id: elemCPE, diff: true}},
		{"16-bit pair as it is", 16, 2, element{id: elemCPE, escape: true}},
		{"20-bit mono as it is", 20, 1, element{id: elemSCE, escape: true}},
		{"32-bit pair as it is", 32, 2, element{id: elemCPE, escape: true}},
		{"LFE", 16, 1, element{id: elemLFE}},
	} {
		t.Run(c.name, func(t *testing.T) {
			cfg := config(c.channels, c.bps, 4096)
			for _, n := range []int{4096, 1000, 1} {
				e := c.e
				e.samples = noise(c.channels, n, c.bps, uint64(n))
				e.partial = n != cfg.FrameLength
				d, err := NewDecoder(cfg)
				if err != nil {
					t.Fatal(err)
				}
				got, err := d.Decode(packet(cfg, e))
				if err != nil {
					t.Fatalf("%d samples: %v", n, err)
				}
				for ch := range e.samples {
					if len(got[ch]) != n {
						t.Fatalf("%d samples, want %d", len(got[ch]), n)
					}
					for i, want := range e.samples[ch] {
						if got[ch][i] != want {
							t.Fatalf("%d samples: sample %d of channel %d is %d, want %d", n, i, ch, got[ch][i], want)
						}
					}
				}
			}
		})
	}
}

// TestElementsAround decodes packets with data stream and fill elements
// among their channels, and one whose channels end early, the others
// silent.
func TestElementsAround(t *testing.T) {
	cfg := config(3, 16, 256)
	s := noise(3, 256, 16, 1)
	var w bitWriter
	// A data stream element of 300 bytes, aligned, and a fill element of
	// 20.
	w.bits(elemDSE, 3).bits(0, 4).bits(1, 1).bits(255, 8).bits(45, 8)
	for range 300 {
		w.bits(0xA5, 8)
	}
	w.bits(elemFIL, 3).bits(15, 4).bits(6, 8)
	for range 20 {
		w.bits(0xA5, 8)
	}
	w.element(cfg, element{id: elemSCE, samples: s[2:]})
	w.bits(elemFIL, 3).bits(2, 4).bits(0xFFFF, 16)
	w.element(cfg, element{id: elemCPE, samples: s[:2], mixBits: 2, mixRes: 1})
	d, err := NewDecoder(cfg)
	if err != nil {
		t.Fatal(err)
	}
	got, err := d.Decode(w.b)
	if err != nil {
		t.Fatal(err)
	}
	// C L R come out as L R C.
	for ch := range 3 {
		for i := range s[ch] {
			if got[ch][i] != s[ch][i] {
				t.Fatalf("sample %d of channel %d is %d, want %d", i, ch, got[ch][i], s[ch][i])
			}
		}
	}

	// The center alone: L and R silent.
	got, err = d.Decode(packet(cfg, element{id: elemSCE, samples: s[2:]}))
	if err != nil {
		t.Fatal(err)
	}
	for i := range s[2] {
		if got[0][i] != 0 || got[1][i] != 0 || got[2][i] != s[2][i] {
			t.Fatalf("sample %d: %d %d %d", i, got[0][i], got[1][i], got[2][i])
		}
	}
}

// TestBrokenPackets fails packets that aren't ALAC, or that this package
// doesn't decode, with errors, not panics.
func TestBrokenPackets(t *testing.T) {
	mono, stereo, deep := config(1, 16, 512), config(2, 16, 512), config(2, 32, 512)
	good := packet(mono, element{id: elemSCE, samples: noise(1, 512, 16, 3)})
	set := func(b []byte, bit int) []byte {
		b = append([]byte{}, b...)
		b[bit/8] |= 0x80 >> (bit % 8)
		return b
	}
	var w bitWriter
	w.bits(elemCCE, 3)
	cce := w.b
	w = bitWriter{}
	w.bits(elemSCE, 3).bits(0, 4).bits(0, 12).bits(8, 4).bits(0, 32)
	none := w.b
	w = bitWriter{}
	w.bits(elemSCE, 3).bits(0, 4).bits(0, 12).bits(8, 4).bits(513, 32)
	long := w.b
	w = bitWriter{}
	w.bits(elemSCE, 3).bits(0, 4).bits(0, 12).bits(6, 4)
	three := w.b
	for _, c := range []struct {
		name string
		cfg  Config
		b    []byte
		want error
	}{
		{"empty", mono, nil, ErrFormat},
		{"END alone", mono, []byte{0xE0}, ErrFormat},
		{"cut short", mono, good[:len(good)/2], ErrFormat},
		{"unused bits set", mono, set(good, 10), ErrFormat},
		{"a coupling channel", mono, cce, errors.ErrUnsupported},
		{"a pair in a mono stream", mono, packet(stereo, element{id: elemCPE, samples: noise(2, 512, 16, 4)}), ErrFormat},
		{"no samples", mono, none, ErrFormat},
		{"more samples than a frame", mono, long, ErrFormat},
		{"3 bytes apart", mono, three, ErrFormat},
		{"33-bit residuals", deep, packet(config(2, 32, 512), element{id: elemCPE, samples: [][]int32{{1}, {2}}, partial: true}), errors.ErrUnsupported},
		{"channels of other lengths", stereo, packet(stereo, element{id: elemSCE, samples: [][]int32{{1, 2}}, partial: true}, element{id: elemSCE, samples: [][]int32{{3}}, partial: true}), ErrFormat},
	} {
		d, err := NewDecoder(c.cfg)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := d.Decode(c.b); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
	}
}
