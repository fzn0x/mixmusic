package settings

import "testing"

// TestServerQuality keeps the qualities of the music server it offers, and
// streams the files as the server keeps them in place of another (#641).
func TestServerQuality(t *testing.T) {
	for in, want := range map[int]int{0: 0, 320: 320, 192: 192, 128: 128, 256: 0, -1: 0} {
		s := Default()
		s.ServerQuality = in
		if got := s.Clean().ServerQuality; got != want {
			t.Errorf("Clean of %d = %d, want %d", in, got, want)
		}
	}
	if Default().ServerQuality != 0 {
		t.Error("a new install streams a transcode")
	}
}
