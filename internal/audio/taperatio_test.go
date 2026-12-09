package audio

import (
	"math"
	"testing"
)

// semitones is the ratio of a pitch n semitones up.
func semitones(n float64) float64 { return math.Pow(2, n/12) }

// TestTapeRatio takes Slowed's and Nightcore's shifts as they are, and
// every pitch set, a twentieth of a semitone apart, at every speed, its
// pitch following the speed or not, within a cent, in a ratio whose
// converters stay small.
func TestTapeRatio(t *testing.T) {
	for _, c := range []struct {
		shift    float64
		from, to int
	}{{0.85, 17, 20}, {1.25, 5, 4}, {0.25, 1, 4}, {2, 2, 1}, {1, 1, 1}} {
		if from, to := tapeRatio(c.shift); from != c.from || to != c.to {
			t.Errorf("%v plays at %d/%d, want %d/%d", c.shift, from, to, c.from, c.to)
		}
	}
	worst := 0.0
	for n := -480; n <= 240; n++ {
		key := semitones(float64(n) / 20)
		for s := 20; s <= 300; s++ {
			for _, shift := range []float64{key, key * float64(s) / 100} {
				from, to := tapeRatio(shift)
				if to > int(tapePhases/max(1, shift)) {
					t.Fatalf("%v plays at %d/%d: more phases than %d", shift, from, to, tapePhases)
				}
				worst = max(worst, math.Abs(1200*math.Log2(float64(from)/float64(to)/shift)))
			}
		}
	}
	if worst > 1 {
		t.Errorf("a shift plays %.2f cents off", worst)
	}
}

// BenchmarkNewReels makes the reels of a pitch set: a semitone up at 1×,
// whose ratio takes the most phases, and an octave up at 3× on a speed
// that moves the pitch, whose filters are longest.
func BenchmarkNewReels(b *testing.B) {
	for _, shift := range []float64{semitones(1), 6} {
		b.Run(map[bool]string{true: "semitone", false: "six"}[shift < 2], func(b *testing.B) {
			for b.Loop() {
				if newReels(shift) == nil {
					b.Fatal("no reels")
				}
			}
		})
	}
}
