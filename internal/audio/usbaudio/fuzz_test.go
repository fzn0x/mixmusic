package usbaudio

import (
	"errors"
	"testing"
)

// FuzzParse checks that no descriptors make Parse or ParseConfig panic,
// or keep more than their bytes: each thing they keep is read from a
// byte at least, so the configurations of b hold no more than len(b) of
// them. It finds alt settings of each stream, and paces its packets, too.
func FuzzParse(f *testing.F) {
	for _, name := range fixtures {
		f.Add(fixture(f, name))
	}
	f.Add(v1Stream(desc(typeCSInterface, asGeneral, 1, 1, 1, 0), desc(typeCSInterface, asFormatType, 1, 2, 2, 16, 0, 0x40, 0x1f, 0, 0x00, 0x77, 0x01)))
	f.Add([]byte{0, 2})
	f.Fuzz(func(t *testing.T, b []byte) {
		if d, err := Parse(b); err == nil {
			checkConfigs(t, b, d.Configs)
		} else if !errors.Is(err, ErrMalformed) {
			t.Fatalf("Parse: %v; want ErrMalformed", err)
		}
		// A configuration on its own, whose wTotalLength isn't checked,
		// gets further into the descriptors of what the fuzzer changes.
		if c, err := ParseConfig(b); err == nil {
			checkConfigs(t, b, []Config{c})
		} else if !errors.Is(err, ErrMalformed) {
			t.Fatalf("ParseConfig: %v; want ErrMalformed", err)
		}
	})
}

// checkConfigs checks the configurations cs that b parsed into.
func checkConfigs(t *testing.T, b []byte, cs []Config) {
	t.Helper()
	kept := 0
	for _, c := range cs {
		kept++
		for _, fn := range c.Functions {
			kept += 1 + len(fn.Terminals) + len(fn.Clocks) + len(fn.Features)
			for _, u := range fn.Features {
				kept += len(u.Controls)
			}
			for _, u := range fn.Units {
				kept += 1 + len(u.Sources)
			}
			for _, k := range fn.Clocks {
				kept += len(k.Sources)
				fn.Sources(k.ID)
			}
			for _, s := range fn.Streams {
				kept++
				for _, a := range s.Alts {
					kept += 1 + len(a.Rates)
					p := NewPackets(48000, a, HighSpeed)
					for range 8 {
						if n := p.Next(); n < 0 || n > a.Frames(HighSpeed) {
							t.Fatalf("%d frames in a packet of %d", n, a.Frames(HighSpeed))
						}
					}
				}
				for _, f := range []Sample{Int16, Packed24, Int24, Int32, Float32} {
					for _, rate := range []int{44100, 96000} {
						if a, ok := s.AltFor(f, 2, rate, discrete(48000, 96000), HighSpeed); ok && a.Sample() != f {
							t.Fatalf("AltFor(%v) found an alt setting of %v", f, a.Sample())
						}
					}
				}
			}
		}
	}
	if kept > len(b) {
		t.Fatalf("kept %d things of %d bytes", kept, len(b))
	}
}

// FuzzParseRanges checks that no answer to RANGE makes ParseRanges panic
// or read more subranges than it holds.
func FuzzParseRanges(f *testing.F) {
	f.Add(ranges(Range{44100, 44100, 0}, Range{8000, 192000, 1}))
	f.Add([]byte{0xff, 0xff, 1, 2, 3})
	f.Fuzz(func(t *testing.T, b []byte) {
		rs, err := ParseRanges(b)
		if err != nil {
			return
		}
		if 2+12*len(rs) > len(b) {
			t.Fatalf("%d subranges of %d bytes", len(rs), len(b))
		}
	})
}

// FuzzFeedback checks that each value Feedback reads is within the
// window of the stream's nominal rate.
func FuzzFeedback(f *testing.F) {
	f.Add(48000, true, []byte{0x00, 0x80, 0x01, 0x00})
	f.Add(44100, false, []byte{0x66, 0x06, 0x0b})
	f.Fuzz(func(t *testing.T, rate int, high bool, b []byte) {
		speed := FullSpeed
		if high {
			speed = HighSpeed
		}
		fb := NewFeedback(rate, speed)
		for range 2 {
			q, ok := fb.Read(b)
			n := uint64(Nominal(rate, speed))
			if ok && (uint64(q) < n-n/8 || uint64(q) > n+n/2) {
				t.Fatalf("Read(% x) at %d Hz = %#x, out of the window of %#x", b, rate, q, n)
			}
		}
	})
}
