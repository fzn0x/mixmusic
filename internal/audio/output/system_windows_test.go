//go:build windows && (amd64 || arm64)

package output

import (
	"errors"
	"math"
	"os"
	"sync"
	"testing"
	"time"
)

// TestCaptureSystem hears a tone this process plays on the default
// device, at -100 dBFS, which no one hears, through the device's loopback:
// whatever else plays there it hears too. It opens the audio device, so it
// runs only with MIXMUSIC_AUDIO=1.
func TestCaptureSystem(t *testing.T) {
	if os.Getenv("MIXMUSIC_AUDIO") != "1" {
		t.Skip("MIXMUSIC_AUDIO=1 runs the tests that open the audio device")
	}
	phase := 0
	s, err := Start(2, func(out []float32, _ int) {
		for i := 0; i < len(out); i += 2 {
			v := float32(1e-5 * math.Sin(2*math.Pi*1000*float64(phase)/Rate))
			out[i], out[i+1] = v, v
			phase++
		}
	}, nil)
	if errors.Is(err, ErrNoDevice) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	var mu sync.Mutex
	frames, peak := 0, 0.0
	c, err := CaptureSystem(func(f []float32) {
		mu.Lock()
		frames += len(f) / 2
		for _, v := range f {
			peak = max(peak, math.Abs(float64(v)))
		}
		mu.Unlock()
	})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Second)
	c.Stop()
	if err := c.Err(); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if frames < Rate/2 {
		t.Errorf("heard %d frames in a second", frames)
	}
	if peak < 1e-6 {
		t.Errorf("heard a peak of %g, under the tone's", peak)
	}
}
