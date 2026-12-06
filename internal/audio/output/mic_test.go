package output

import (
	"errors"
	"os"
	"sync"
	"testing"
	"time"
)

// TestCaptureMicrophone hears the default microphone for a second: mono
// frames come at the pace of Rate, and none once it stopped. It opens the
// microphone, which the system may ask the user for, so it runs only by
// hand, with MIXMUSIC_MICROPHONE=1.
func TestCaptureMicrophone(t *testing.T) {
	if os.Getenv("MIXMUSIC_MICROPHONE") != "1" {
		t.Skip("MIXMUSIC_MICROPHONE=1 runs the test that opens the microphone")
	}
	var mu sync.Mutex
	frames := 0
	c, err := CaptureMicrophone(func(f []float32) {
		mu.Lock()
		frames += len(f)
		mu.Unlock()
	})
	if errors.Is(err, ErrNoMicrophone) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Second)
	c.Stop()
	if err := c.Err(); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	heard := frames
	mu.Unlock()
	if heard < Rate/2 || heard > 2*Rate {
		t.Errorf("heard %d frames in a second", heard)
	}
	time.Sleep(100 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if frames != heard {
		t.Errorf("heard %d frames more once stopped", frames-heard)
	}
}
