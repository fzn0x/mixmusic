package aac

import (
	"errors"
	"fmt"
	"sync"
)

// MaxFrameLength is the samples per channel of a frame of HE-AAC, which
// SBR doubles.
const MaxFrameLength = 2 * FrameLength

// initHE builds what the decoder of HE-AAC needs, once.
var initHE = sync.OnceFunc(func() {
	initQMF()
	initSBRBooks()
	initPS()
})

// sbrSupported checks the rates of a config of SBR: SBR at twice the
// core's rate, of the rates the tables of SBR have, up to 96 kHz. The
// downsampled SBR of a stream that signals SBR at the core's rate is
// errors.ErrUnsupported.
func sbrSupported(cfg Config) error {
	if cfg.SBRRate != 2*cfg.SampleRate || cfg.SBRRate > 96000 {
		return fmt.Errorf("aac: SBR at %d Hz of a core at %d Hz: %w", cfg.SBRRate, cfg.SampleRate, errors.ErrUnsupported)
	}
	return nil
}

// process turns the core's frame, of each channel, into SBR's: the
// MaxFrameLength samples of each channel, interleaved in stereo, in pcm.
func (s *sbr) process(core *[2][FrameLength]float32, pcm []float32) {
	chans := 1 + btoi(s.stereo)
	for c := range chans {
		s.ch[c].state.analyze(core[c][:])
	}
	active := s.header && s.data
	var dq [2]sbrDequant
	if active {
		s.dequantize(&dq)
	}
	for c := range chans {
		ch := &s.ch[c]
		st := &ch.state
		// Without SBR data, the frame plays its core alone.
		kx, m, end := 32, 0, 0
		if active {
			kx, m = s.bands.kx, s.bands.m
			for l := st.yEnd; l < sbrBufSlots; l++ {
				clear(st.y[l][:])
			}
			s.generate(ch, &s.xHigh)
			s.adjust(ch, &dq[c], &s.xHigh)
			end = sbrRate*ch.grid.tE[ch.grid.numEnv] + sbrHFAdj
		}
		for l := range sbrQMFSlots {
			st.bands(l+sbrHFAdj, kx, m, &s.x[c][l])
		}
		st.carry(end, kx, m)
	}
	s.reset = false

	const scale = 1.0 / 32768
	var out [2][64]float32
	switch {
	case s.stereo:
		for l := range sbrQMFSlots {
			s.ch[0].state.syn.slot(&s.x[0][l], scale, out[0][:])
			s.ch[1].state.syn.slot(&s.x[1][l], scale, out[1][:])
			interleave(pcm[128*l:], &out[0], &out[1])
		}
	case s.ps != nil && (s.psData || s.ps.header):
		if !s.psData {
			s.ps.hold()
		}
		var next [psHybDelay][3]complex128
		for n := range psHybDelay {
			copy(next[n][:], s.ch[0].state.xLow[sbrHFAdj+sbrQMFSlots+n][:3])
		}
		s.ps.process(&s.x[0], &next, &s.x[0], &s.x[1])
		for l := range sbrQMFSlots {
			s.ch[0].state.syn.slot(&s.x[0][l], scale, out[0][:])
			s.ch[1].state.syn.slot(&s.x[1][l], scale, out[1][:])
			interleave(pcm[128*l:], &out[0], &out[1])
		}
	default:
		for l := range sbrQMFSlots {
			s.ch[0].state.syn.slot(&s.x[0][l], scale, out[0][:])
			interleave(pcm[128*l:], &out[0], &out[0])
		}
	}
}

// interleave writes a slot of two channels into pcm.
func interleave(pcm []float32, l, r *[64]float32) {
	for j := range 64 {
		pcm[2*j] = l[j]
		pcm[2*j+1] = r[j]
	}
}

// restart makes SBR forget the stream but for its header, as after a
// seek.
func (s *sbr) restart() {
	for c := range s.ch {
		ch := &s.ch[c]
		ch.state = sbrState{}
		ch.state.init()
		clear(ch.lastEnv[:])
		clear(ch.lastNoise[:])
		ch.lastRes = 0
	}
	if s.ps != nil {
		s.ps.restart()
	}
	s.reset = true
	s.data, s.psData = false, false
}
