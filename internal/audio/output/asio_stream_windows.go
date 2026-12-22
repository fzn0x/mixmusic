//go:build windows && (amd64 || arm64) && !noasio

package output

// A stream on an ASIO driver (#928): its goroutine, which holds a thread
// the multimedia scheduler runs as Pro Audio (boostThread), renders blocks
// of the driver's buffer size, packs each output's samples in the driver's
// format, and keeps a ring of them full, which the driver's buffer
// switches copy from. It does what the driver asks for, on the driver's
// apartment: a reset, or a look at its rate or its latencies, once the
// driver's own panel doesn't hold the apartment's thread, as a modal one
// does until it closes. A driver that fails, stops asking for samples
// while no panel holds it, or doesn't answer, gives way to the default
// device, through WASAPI, with why.

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"syscall"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio/asio"
)

// asioWait is how long a stream on a driver waits for a buffer switch at a
// time, in milliseconds, before it looks whether to stop, or whether the
// driver stalled.
const asioWait = 50

// errASIORender is why a stream on a driver ends as render failed.
var errASIORender = errors.New("output: ASIO: rendering the audio failed")

// playASIO plays the stream on the ASIO driver it asks for. It returns
// ready nil once it sent ready nil, as the driver plays. It returns done
// set as the stream ends: at Stop, or as render failed, with why. Else the
// driver can't play, or stopped, and s.why says why: the stream then plays
// on the default device. It plays on the outputs Options asked for, and
// Mode tells how many the driver has, there too.
func (s *Stream) playASIO(ready chan<- error) (chan<- error, bool, error) {
	h, err := openASIO(s.clsid, s.first, s.rate)
	if err != nil {
		s.fellBack(err)
		return ready, false, nil
	}
	defer h.close()
	err = h.calling(asioPanelWait, func() error { return s.beginASIO(h) })
	if err == nil {
		err = s.waitASIO(h, func() bool { return h.switches.Load() > 0 })
	}
	if err == nil {
		s.mover.tell(false)
		started(ready, nil)
		ready = nil
		if err = s.waitASIO(h, s.stopping.Load); err == nil {
			return nil, true, nil
		}
	}
	if errors.Is(err, errASIORender) {
		return nil, true, started(ready, err)
	}
	s.fellBack(err)
	return ready, false, nil
}

// fellBack keeps err, why the stream can't play on the driver, and the
// outputs of a driver that hasn't those asked for, for Mode to tell.
func (s *Stream) fellBack(err error) {
	s.why = err
	var few *ASIOOutputs
	if errors.As(err, &few) {
		s.outputs = few.Outputs
	}
}

// beginASIO tells Mode how the stream plays on the driver, fills the ring
// and the halves, and starts the driver.
func (s *Stream) beginASIO(h *asioHost) error {
	s.playing.Store(int64(h.rate))
	s.outputs = h.outputs
	s.tell(h.mode())
	if err := s.fillASIO(h); err != nil {
		return err
	}
	h.prime()
	if err := s.fillASIO(h); err != nil {
		return err
	}
	h.running.Store(true)
	var err error
	if aerr := h.apt.do(func() {
		if err = h.driver.Start(); err != nil {
			err = h.failure("start", err)
			return
		}
		h.started = true
	}); aerr != nil {
		return aerr
	}
	return err
}

// fillASIO renders blocks into the ring until it's full.
func (s *Stream) fillASIO(h *asioHost) (err error) {
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("%w: %v", errASIORender, v)
		}
	}()
	for b := h.ring.next(); b != nil; b = h.ring.next() {
		s.render(h.mix, 2)
		for ch := range 2 {
			packChannel(b[h.offsets[ch]:h.offsets[ch+1]], h.mix, ch, 2, h.formats[ch], h.scratch, &s.dither)
		}
		h.ring.push()
	}
	return nil
}

// waitASIO keeps the ring full, and does what the driver asks for, until
// until reports true. It returns why the stream can't go on on the
// driver: ErrASIOStalled once the driver went asioStall without a buffer
// switch, but while its panel may hold it, as a driver may stop as the
// user changes its settings, and ask for a reset after.
func (s *Stream) waitASIO(h *asioHost, until func() bool) error {
	seen, since := h.switches.Load(), time.Now()
	for !until() {
		if err := s.fillASIO(h); err != nil {
			return err
		}
		s.delay.Store(int64(h.ring.queued()*h.frames) + h.latency.Load())
		syscall.WaitForSingleObject(h.wake, asioWait)
		reset, err := s.serveASIO(h)
		switch n := h.switches.Load(); {
		case err != nil:
			return err
		case reset || n != seen || h.apt.inPanel.Load() > 0:
			seen, since = n, time.Now()
		case time.Since(since) >= asioStall:
			return ErrASIOStalled
		}
	}
	return nil
}

// serveASIO does what the driver asked for, unless its panel may hold the
// apartment's thread, which leaves it asked until the panel's call
// returns: it asks for its latencies again, and resets it, as it asks, or
// as it plays at another rate than the stream chose, closing it and
// opening it again, as asio.h:452-461 has it, as a rate or a size of
// buffer chosen in its panel has it ask. It reports whether it reset it.
func (s *Stream) serveASIO(h *asioHost) (reset bool, err error) {
	err = h.calling(0, func() error {
		reset, err = s.serveCalls(h)
		return err
	})
	if errors.Is(err, ErrASIOPanel) {
		return false, nil
	}
	return reset, err
}

// serveCalls is serveASIO's calls of the driver, under its load's mu.
func (s *Stream) serveCalls(h *asioHost) (bool, error) {
	if h.latencyMoved.Swap(false) {
		if err := h.apt.do(func() {
			if _, out, err := h.driver.Latencies(); err == nil && out > 0 {
				h.latency.Store(int64(out))
			}
		}); err != nil {
			return false, err
		}
	}
	reset := h.resetAsked.Swap(false)
	if h.rateMoved.Swap(false) && !reset {
		var (
			rate float64
			err  error
		)
		if aerr := h.apt.do(func() { rate, err = h.driver.SampleRate() }); aerr != nil {
			return false, aerr
		}
		reset = err != nil || int(math.Round(rate)) != h.rate
	}
	if !reset {
		return false, nil
	}
	now := time.Now()
	h.resets = append(slices.DeleteFunc(h.resets, func(t time.Time) bool { return now.Sub(t) >= asioResetsWithin }), now)
	if len(h.resets) > asioResetsMost {
		return false, ErrASIOResets
	}
	h.running.Store(false)
	if err := h.on(func(d *asio.Driver) error {
		h.unload()
		if d != nil {
			d.Release()
		}
		h.driver, h.inited = nil, false
		return nil
	}); err != nil {
		return false, err
	}
	err := h.load()
	if err == nil {
		err = h.setup(s.rate)
	}
	if err != nil {
		return false, err
	}
	h.prepare()
	return true, s.beginASIO(h)
}
