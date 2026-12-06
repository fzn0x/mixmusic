//go:build windows && (amd64 || arm64)

package output

// What this computer plays: WASAPI's loopback of the default output
// device, which hears all that plays on it, MixMusic too, as song
// recognition hears it (#637).

import "fmt"

// CaptureSystem starts hearing what plays on the default output device,
// through WASAPI's loopback, as interleaved float32 stereo at Rate, which
// the capture's goroutine hands to write about every 10 ms; write must not
// block. While nothing plays, write is given silence at the same pace. It
// returns once the capture runs, or why it can't.
func CaptureSystem(write func([]float32)) (Hearing, error) {
	c := &Capture{done: make(chan struct{})}
	ready := make(chan error, 1)
	go func() {
		defer close(c.done)
		c.run(activateSystem, startLoopback, write, ready)
	}()
	if err := <-ready; err != nil {
		<-c.done
		return nil, err
	}
	return c, nil
}

// activateSystem activates a client of the default output device, which
// startLoopback starts in loopback.
func activateSystem() (*iAudioClient, error) {
	e, err := newDeviceEnumerator()
	if err != nil {
		return nil, err
	}
	defer e.release()
	d, err := e.defaultRender()
	if err != nil {
		return nil, err
	}
	defer d.release()
	client, err := d.activateClient()
	if err != nil {
		return nil, fmt.Errorf("output: WASAPI: the default device's loopback: %w", err)
	}
	return client, nil
}
