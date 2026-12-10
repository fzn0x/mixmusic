package output

import (
	"errors"
	"fmt"
	"sync/atomic"
	"time"
	"unsafe"
)

// The Stream of phones and tablets (output_phone.go), apart from the
// phone's output itself, so that tests run it on any system with a fake.

// phoneHost is the audio output of a phone or a tablet, as
// internal/phoneaudio's Output is on iOS and Android: frames of float32
// stereo, written as bytes, which Write waits to take while the output
// holds what Open asked it to.
type phoneHost interface {
	Open(rate int, ahead int) error
	Write(samples []byte) error
	Delay() int
	Close() error
}

// phoneStream plays on a phoneHost: its goroutine renders periods of 10 ms,
// in stereo, and writes each to the host, which holds bufferDuration ahead
// of what is heard, as a desktop's device does. It ignores Options.Device:
// the phone plays where its user chose, as on headphones or AirPlay.
type phoneStream struct {
	render func([]float32, int)
	host   phoneHost
	// interrupted is the host's error for a write the system interrupted,
	// which the stream's failure wraps as ErrInterrupted, or nil.
	interrupted error
	// rate is the rate it plays at, as its Options ask.
	rate     int
	stopping atomic.Bool
	done     chan struct{}
	delay    atomic.Int64 // frames
}

// openPhone starts a stream on host, as Open does, and returns once host is
// open. A write that fails with interrupted, the host's error when the
// system took the audio, fails the stream with ErrInterrupted.
func openPhone(host phoneHost, o Options, interrupted error) (*phoneStream, error) {
	rate := rateOf(o.Rate)
	ahead := int(int64(rate) * int64(bufferDuration) / int64(time.Second))
	if err := host.Open(rate, ahead); err != nil {
		host.Close()
		return nil, err
	}
	s := &phoneStream{render: o.Render, host: host, interrupted: interrupted, rate: rate, done: make(chan struct{})}
	go func() {
		err := s.run()
		s.host.Close()
		close(s.done)
		// A write that fails once Stop asked for the end ends the stream
		// as Stop does: nothing failed.
		if err != nil && !s.stopping.Load() && o.Failed != nil {
			o.Failed(err)
		}
	}()
	return s, nil
}

// Stop stops the stream and closes the output. It waits for the stream's
// goroutine to end; render is not called after.
func (s *phoneStream) Stop() {
	s.stopping.Store(true)
	<-s.done
}

// Delay returns how long what render makes now waits before it plays.
func (s *phoneStream) Delay() time.Duration {
	return time.Duration(s.delay.Load()) * time.Second / time.Duration(s.rate)
}

func (s *phoneStream) run() error {
	buf := make([]float32, 2*periodOf(s.rate))
	b := unsafe.Slice((*byte)(unsafe.Pointer(&buf[0])), len(buf)*4)
	for !s.stopping.Load() {
		if err := s.fill(buf); err != nil {
			return err
		}
		if err := s.host.Write(b); err != nil {
			if s.interrupted != nil && errors.Is(err, s.interrupted) {
				return fmt.Errorf("%w: %w", ErrInterrupted, err)
			}
			return fmt.Errorf("output: the phone's audio output stopped: %w", err)
		}
		s.delay.Store(int64(s.host.Delay()))
	}
	return nil
}

// fill renders into buf, of 2 channels, turning a panic of render into an
// error.
func (s *phoneStream) fill(buf []float32) (err error) {
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("output: rendering the audio failed: %v", v)
		}
	}()
	s.render(buf, 2)
	return nil
}
