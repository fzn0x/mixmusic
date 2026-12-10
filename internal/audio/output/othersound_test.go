package output

import (
	"math"
	"testing"
	"time"
)

// TestPeakHold keeps the highest peak read within holdFor, forgets those
// older, and starts over on reset: a session's meter holds one device
// period, so a peak from a moment ago still counts.
func TestPeakHold(t *testing.T) {
	var h peakHold
	t0 := time.Now()
	if h.high(t0) != 0 {
		t.Fatal("a hold with no peaks isn't silent")
	}
	h.add(t0, 0.2)
	h.add(t0.Add(100*time.Millisecond), 0.01)
	if got := h.high(t0.Add(100 * time.Millisecond)); got != 0.2 {
		t.Errorf("the highest of the last reads is %v, want 0.2", got)
	}
	if got := h.high(t0.Add(holdFor + 50*time.Millisecond)); got != 0.01 {
		t.Errorf("after the loud one aged, the highest is %v, want 0.01", got)
	}
	h.add(t0.Add(holdFor+60*time.Millisecond), 0.3)
	h.reset()
	if h.high(t0.Add(holdFor+60*time.Millisecond)) != 0 || len(h.at) != 0 {
		t.Error("reset kept peaks")
	}
}

// TestSoundThreshold is -36.5 dBFS, as the issue has it, to a tenth.
func TestSoundThreshold(t *testing.T) {
	db := 20 * log10(SoundThreshold)
	if db > -36.4 || db < -36.6 {
		t.Errorf("the threshold is %.2f dBFS", db)
	}
}

func log10(v float64) float64 { return math.Log10(v) }
