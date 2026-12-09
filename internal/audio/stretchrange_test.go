package audio

import (
	"math"
	"testing"
)

// TestStretchRange plays at 12×, the stretch's fastest, and at 0.1×, its
// slowest: at the tone's pitch, as long as the speed asks at 12×, and
// holding no more than it has room for.
func TestStretchRange(t *testing.T) {
	in := sine(440, 1.5)
	st := stretch(t, in, at(maxStretch))
	want := 1.5 * Rate / maxStretch
	if d := float64(len(st.out)/2) - want; math.Abs(d) > lengthSlack(maxStretch) {
		t.Errorf("at %v×: %d frames, want %.0f", maxStretch, len(st.out)/2, want)
	}
	if st.most > stretchHeld {
		t.Errorf("at %v×: it held %d frames", maxStretch, st.most)
	}
	// 0.1× plays 1.5 s for 15: its first 2 s.
	r := newRing(0, 2)
	r.writeFrom(in, func(<-chan struct{}) bool { return false })
	r.done.Store(true)
	s := new(stretcher)
	out := make([]float32, 2*2*Rate)
	for at := 0; at < len(out); at += 2 * quantum {
		if n := s.read(r, out[at:at+2*quantum], minStretch); n < quantum {
			t.Fatalf("at %v×: %d frames at frame %d", minStretch, n, at/2)
		}
		if s.have > stretchHeld {
			t.Fatalf("at %v×: it held %d frames", minStretch, s.have)
		}
	}
	if hz := zeroCrossHz(out, Rate, 2*Rate); math.Abs(hz-440) > 2 {
		t.Errorf("at %v×: %.1f Hz", minStretch, hz)
	}
	if p := s.position(r); math.Abs(float64(p)-0.2*Rate) > stretchSearch+stretchWindow {
		t.Errorf("at %v×: 2 s played frame %d", minStretch, p)
	}
}
