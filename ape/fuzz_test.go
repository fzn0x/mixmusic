package ape

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// FuzzReader reads any bytes as a Monkey's Audio file, and seeks and reads
// its samples: it never panics, fails only with ErrFormat, with
// errors.ErrUnsupported or at the end, and reads as many samples of each
// channel, within their bits.
func FuzzReader(f *testing.F) {
	for _, c := range fixtures {
		b, err := os.ReadFile(filepath.Join("testdata", c.name))
		if err != nil {
			f.Fatal(err)
		}
		f.Add(b, int64(0))
		f.Add(b[:len(b)/2], int64(7000))
		f.Add(b[:200], int64(1))
	}
	f.Fuzz(func(t *testing.T, b []byte, at int64) {
		r, err := NewReader(bytes.NewReader(b))
		if err != nil {
			if !errors.Is(err, ErrFormat) && !errors.Is(err, errors.ErrUnsupported) {
				t.Fatalf("neither ErrFormat nor ErrUnsupported: %v", err)
			}
			return
		}
		limit := int32(1) << (r.Info().BitsPerSample - 1)
		read := func() {
			for range 20 {
				s, err := r.Read()
				if err == io.EOF {
					return
				}
				if err != nil {
					t.Fatalf("Read: %v", err)
				}
				if len(s) != r.Info().Channels || len(s[0]) == 0 || len(s[0]) > Run || len(s[0]) != len(s[len(s)-1]) {
					t.Fatalf("%d channels, the first of %d samples", len(s), len(s[0]))
				}
				for _, c := range s {
					for _, v := range c {
						if v < -limit || v >= limit {
							t.Fatalf("a sample of %d in %d bits", v, r.Info().BitsPerSample)
						}
					}
				}
			}
		}
		read()
		if r.Info().FrameSamples > 1<<18 {
			return // a seek in it may decode ten million samples
		}
		if _, err := r.SeekSample(at); err != nil {
			t.Fatalf("SeekSample: %v", err)
		}
		read()
	})
}
