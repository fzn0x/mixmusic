package audio

import (
	"bytes"
	"errors"
	"math"
	"os"
	"slices"
	"testing"
	"time"
)

// FuzzFileTrack opens any bytes as a file kept on this computer, as Probe
// does, of the kinds 0.5.14 plays: Apple Lossless in MP4, AIFF, a .aac
// file and Matroska, and an MP3 after a gap past its tag (#1116); and
// seeks, reads and decodes its track: it never panics, fails only with
// the deck's words, and makes finite frames, as many as it says.
func FuzzFileTrack(f *testing.F) {
	for _, path := range []string{alacStereo, alacWide, adtsClicks, adtsMono22, apeStereo, apeInsane} {
		b, err := os.ReadFile(path)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(b, int64(0))
		f.Add(b[:len(b)/2], int64(100*time.Millisecond))
	}
	f.Add(makeAIFF("", 2, 44100, 16, 3, make([]byte, 12), false), int64(0))
	f.Add(makeAIFF("sowt", 1, 8000, 24, 2, make([]byte, 6), true), int64(0))
	f.Add(adtsOf(20, 13), int64(0))
	f.Add(slices.Concat(id3Of(100), make([]byte, 100), id3Of(50), silentMP3(mp3Stereo, nil, sameRate(128, 4)...)), int64(0))
	f.Fuzz(func(t *testing.T, b []byte, at int64) {
		worded := func(err error) bool {
			return errors.Is(err, errUnsupported) || errors.Is(err, errNetwork) || errors.Is(err, errDecode)
		}
		tr, tm, err := openTrack(onDisk{bytes.NewReader(b)})
		if err != nil {
			if !worded(err) {
				t.Fatalf("an error not worded for the player: %v", err)
			}
			return
		}
		if tm.delay < 0 || tm.total < 0 || tm.live {
			t.Fatalf("timing %+v", tm)
		}
		check := func(pcm []float32, from, to int) {
			if len(pcm)%2 != 0 || from < 0 || from > to || to > len(pcm)/2 {
				t.Fatalf("%d floats, playing %d to %d", len(pcm), from, to)
			}
			for _, v := range pcm {
				if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
					t.Fatalf("a sample of %v", v)
				}
			}
		}
		for _, to := range []time.Duration{0, time.Duration(at)} {
			if err := tr.seek(max(0, to)); err != nil {
				continue
			}
			for range 100 {
				if tr.read() != nil {
					break
				}
				p, err := tr.decode()
				if err != nil {
					if !worded(err) {
						t.Fatalf("an error not worded for the player: %v", err)
					}
					break
				}
				check(p.pcm, p.from, p.to)
			}
			pcm := tr.end()
			check(pcm, 0, len(pcm)/2)
		}
	})
}
