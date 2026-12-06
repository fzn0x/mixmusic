package audio

import (
	"math"
	"testing"
)

// TestHeardRing keeps the last 12 seconds of what played, mixed down to
// mono, and gives what came since a mark.
func TestHeardRing(t *testing.T) {
	var h heardRing
	if got, next := h.since(0); len(got) != 0 || next != 0 {
		t.Fatalf("an empty ring gave %d frames, next %d", len(got), next)
	}
	stereo := make([]float32, 2*quantum)
	for i := range quantum {
		stereo[2*i], stereo[2*i+1] = 0.5, 0.25
	}
	h.write(stereo, 2)
	got, mark := h.since(0)
	if len(got) != quantum || mark != quantum || math.Abs(float64(got[0])-0.375) > 1e-4 {
		t.Fatalf("gave %d frames, the first %g, next %d", len(got), got[0], mark)
	}
	six := make([]float32, 6*quantum)
	for i := range six {
		six[i] = 0.6
	}
	h.write(six, 6)
	if got, next := h.since(mark); len(got) != quantum || next != 2*quantum || math.Abs(float64(got[0])-0.6) > 1e-4 {
		t.Errorf("since the mark: %d frames, next %d", len(got), next)
	}
	// Past its length, it keeps the last 12 seconds.
	for range int(frames(heardLength)/quantum) + 10 {
		h.write(stereo, 2)
	}
	if got, _ := h.since(0); int64(len(got)) != frames(heardLength) {
		t.Errorf("kept %d frames", len(got))
	}
	// Loud sound is clipped, not wrapped.
	loud := []float32{3, 3}
	h.write(loud, 2)
	if got, _ := h.since(h.n - 1); got[0] < 0.99 {
		t.Errorf("a loud frame came back as %g", got[0])
	}
}
