package alac

import (
	"errors"
	"testing"
)

// FuzzDecode decodes any bytes as a packet of each fixture's stream: it
// never panics, fails only with ErrFormat or errors.ErrUnsupported, and
// gives the stream's channels, as many samples in each, at most a frame,
// within the bits of their samples.
func FuzzDecode(f *testing.F) {
	var cfgs []Config
	for _, c := range fixtures {
		cfg, ps := packets(f, readFixture(f, c.name))
		cfgs = append(cfgs, cfg)
		for _, p := range ps {
			f.Add(p, uint8(len(cfgs)-1))
			f.Add(p[:len(p)/2], uint8(len(cfgs)-1))
		}
	}
	cfgs = append(cfgs, config(2, 20, 300), config(1, 32, 300))
	f.Add(packet(cfgs[4], element{id: elemCPE, samples: noise(2, 300, 20, 1), mixBits: 2, mixRes: 3}), uint8(4))
	f.Add(packet(cfgs[5], element{id: elemSCE, samples: noise(1, 300, 32, 2), shifted: 2}), uint8(5))
	f.Fuzz(func(t *testing.T, b []byte, which uint8) {
		cfg := cfgs[int(which)%len(cfgs)]
		d, err := NewDecoder(cfg)
		if err != nil {
			t.Fatal(err)
		}
		s, err := d.Decode(b)
		if err != nil {
			if !errors.Is(err, ErrFormat) && !errors.Is(err, errors.ErrUnsupported) {
				t.Fatalf("not ErrFormat: %v", err)
			}
			return
		}
		if len(s) != cfg.Channels {
			t.Fatalf("%d channels of a stream of %d", len(s), cfg.Channels)
		}
		lim := int64(1) << (cfg.BitDepth - 1)
		for _, c := range s {
			if len(c) != len(s[0]) || len(c) == 0 || len(c) > cfg.FrameLength {
				t.Fatalf("channels of %d and %d samples", len(c), len(s[0]))
			}
			for _, v := range c {
				if int64(v) < -lim || int64(v) >= lim {
					t.Fatalf("a sample of %d in %d bits", v, cfg.BitDepth)
				}
			}
		}
	})
}
