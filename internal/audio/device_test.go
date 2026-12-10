package audio

import (
	"errors"
	"os"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio/output"
)

// TestEngineOnTheDevice plays a 3-second track through the device, at
// volume 0, so silently: the time must pass as the clock's, and the track
// end when it should, 3 seconds after it started to play. It opens the
// device, so it runs only with MIXMUSIC_AUDIO=1, as CI's audio jobs on
// Linux and macOS set it.
func TestEngineOnTheDevice(t *testing.T) {
	if os.Getenv("MIXMUSIC_AUDIO") != "1" {
		t.Skip("MIXMUSIC_AUDIO=1 runs the tests that open the audio device")
	}
	start := func(channels int, render func([]float32, int), failed func(error)) (Output, error) {
		return output.Start(channels, render, failed)
	}
	rec := newRecorder()
	e := NewEngine(fileOpener, start, rec)
	defer e.Close()
	e.SetVolume(0)
	e.master = newSmoother(0, glide, Rate)
	err := e.Load(cuesFront, Cue{Autoplay: true})
	if errors.Is(err, output.ErrNoDevice) || errors.Is(err, output.ErrUnsupported) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	// The track plays once Load returns, which starts the device first: on
	// a slow machine, as CI's macOS runners, that alone took 0.7 seconds,
	// which aren't the track's.
	began := time.Now()
	time.Sleep(time.Second)
	if p := e.Position(); p < 800*time.Millisecond || p > 1200*time.Millisecond {
		t.Errorf("position %v after a second", p)
	}
	select {
	case <-time.After(5 * time.Second):
	case <-func() chan struct{} {
		c := make(chan struct{})
		go func() { rec.waitFor(t, "ended"); close(c) }()
		return c
	}():
	}
	took := time.Since(began)
	if !rec.has("ended") || took < 2800*time.Millisecond || took > 3600*time.Millisecond {
		t.Errorf("ended %v after %v (events %q)", rec.has("ended"), took, rec.events)
	}
	if rec.has("buffering true") {
		t.Errorf("it buffered: %q", rec.events)
	}
	t.Logf("ended after %v; events %q", took.Round(time.Millisecond), rec.events)
}

// TestEngineOnTheDeviceAtSpeed plays the 3-second track at 2× through the
// device, silently: its time moves on at twice the clock's, what waits in
// the device included, and it ends 1.5 seconds after it started. The track
// plays once the deck has it: after the test before, the output starts at
// once, which on macOS asks for its first buffers before the deck decoded
// a frame, at any speed.
func TestEngineOnTheDeviceAtSpeed(t *testing.T) {
	if os.Getenv("MIXMUSIC_AUDIO") != "1" {
		t.Skip("MIXMUSIC_AUDIO=1 runs the tests that open the audio device")
	}
	start := func(channels int, render func([]float32, int), failed func(error)) (Output, error) {
		return output.Start(channels, render, failed)
	}
	rec := newRecorder()
	e := NewEngine(fileOpener, start, rec)
	defer e.Close()
	e.SetVolume(0)
	e.master = newSmoother(0, glide, Rate)
	if err := e.Load(cuesFront, Cue{Speed: 2}); err != nil {
		t.Fatal(err)
	}
	buffered(t, e, 0, ringFrames/2)
	err := e.Play()
	if errors.Is(err, output.ErrNoDevice) || errors.Is(err, output.ErrUnsupported) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	began := time.Now()
	time.Sleep(500 * time.Millisecond)
	if p := e.Position(); p < 800*time.Millisecond || p > 1200*time.Millisecond {
		t.Errorf("position %v after half a second at 2×", p)
	}
	ended := make(chan struct{})
	go func() { rec.waitFor(t, "ended"); close(ended) }()
	select {
	case <-time.After(5 * time.Second):
	case <-ended:
	}
	took := time.Since(began)
	if !rec.has("ended") || took < 1300*time.Millisecond || took > 2100*time.Millisecond {
		t.Errorf("ended %v after %v (events %q)", rec.has("ended"), took, rec.events)
	}
	if rec.has("buffering true") {
		t.Errorf("it buffered: %q", rec.events)
	}
	t.Logf("ended after %v; events %q", took.Round(time.Millisecond), rec.events)
}
