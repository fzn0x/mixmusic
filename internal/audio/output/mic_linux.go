//go:build linux && !android && (amd64 || arm64)

package output

// The microphone on Linux: a record stream of PulseAudio's, or of
// PipeWire's PulseAudio server, on the default source, through
// libpulse-simple, as system_linux.go hears the default sink's monitor;
// and ALSA's default capture device where no server answers, as song
// recognition hears the room (#638). Linux asks no permission, and the
// Flatpak's --socket=pulseaudio lets it record.

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

var (
	alsaCaptureOnce sync.Once
	alsaCaptureErr  error

	sndPcmReadi func(pcm uintptr, buf unsafe.Pointer, frames uintptr) int
)

const (
	sndPcmStreamCapture = 1
	// micLatency is how much the ALSA device holds before a read.
	micLatency = 100 * time.Millisecond

	// PulseAudio's errors of a stream that can't record: pa_error_code's
	// PA_ERR_NOENTITY, no such source, and PA_ERR_BUSY.
	paErrNoEntity = 5
	paErrBusy     = 26
)

// loadALSACapture loads what a capture needs of ALSA's library.
func loadALSACapture() error {
	alsaCaptureOnce.Do(func() {
		if alsaCaptureErr = loadALSA(); alsaCaptureErr != nil {
			return
		}
		lib, err := purego.Dlopen("libasound.so.2", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			alsaCaptureErr = fmt.Errorf("output: ALSA: %w", err)
			return
		}
		purego.RegisterLibFunc(&sndPcmReadi, lib, "snd_pcm_readi")
	})
	return alsaCaptureErr
}

// CaptureMicrophone starts hearing the default source, through a record
// stream of PulseAudio's, or else ALSA's default capture device, as
// interleaved float32 mono at Rate, which the capture's goroutine hands to
// write every 10 ms; write must not block. It returns once the stream is
// open, or why it can't: ErrNoMicrophone where neither has a microphone,
// and ErrMicrophoneBusy while another app holds it.
func CaptureMicrophone(write func([]float32)) (Hearing, error) {
	var perr error
	if perr = loadRecord(); perr == nil {
		h, err := pulseMicrophone(write)
		if err == nil || errors.Is(err, ErrNoMicrophone) || errors.Is(err, ErrMicrophoneBusy) {
			return h, err
		}
		perr = err
	}
	// No server answered.
	if err := loadALSACapture(); err != nil {
		return nil, fmt.Errorf("%w (%v)", ErrNoMicrophone, errors.Join(perr, err))
	}
	h, err := alsaMicrophone(write)
	if err != nil && !errors.Is(err, ErrNoMicrophone) && !errors.Is(err, ErrMicrophoneBusy) {
		return nil, fmt.Errorf("%w: %w", err, perr)
	}
	return h, err
}

// pulseMicrophone opens a record stream on the default source.
func pulseMicrophone(write func([]float32)) (Hearing, error) {
	spec := paSampleSpec{format: paSampleFloat32LE, rate: Rate, channels: 1}
	// A fragment of 10 ms: each read returns as soon.
	attr := paBufferAttr{maxLength: ^uint32(0), tLength: ^uint32(0), preBuf: ^uint32(0), minReq: ^uint32(0), fragSize: periodFrames * 4}
	var code int32
	s := paSimpleNew(nil, cstr("MixMusic"), paStreamRecord, nil, cstr("Song recognition"), &spec, nil, unsafe.Pointer(&attr), &code)
	if s == 0 {
		return nil, pulseMicError(code, paStrerror(code))
	}
	c := &pulseCapture{channels: 1, done: make(chan struct{})}
	go func() {
		defer close(c.done)
		defer paSimpleFree(s)
		c.loop(s, write)
	}()
	return c, nil
}

// pulseMicError is the error of a record stream that didn't open, of the
// code and the words of PulseAudio's error.
func pulseMicError(code int32, words string) error {
	switch code {
	case paErrNoEntity:
		return fmt.Errorf("%w (PulseAudio: %s)", ErrNoMicrophone, words)
	case paErrBusy:
		return fmt.Errorf("%w (PulseAudio: %s)", ErrMicrophoneBusy, words)
	}
	return fmt.Errorf("output: PulseAudio: %s", words)
}

// alsaCapture hears an ALSA capture device.
type alsaCapture struct {
	stopped
	stopping atomic.Bool
	done     chan struct{}
}

// alsaMicrophone opens ALSA's default capture device, in mono.
func alsaMicrophone(write func([]float32)) (Hearing, error) {
	var pcm uintptr
	if e := sndPcmOpen(&pcm, cstr("default"), sndPcmStreamCapture, 0); e < 0 {
		return nil, alsaMicError(e, sndStrerror(e))
	}
	if e := sndPcmSetParams(pcm, sndPcmFormatFloatLE, sndPcmAccessRWInterleaved, 1, Rate, 1, uint32(micLatency/time.Microsecond)); e < 0 {
		sndPcmClose(pcm)
		return nil, alsaMicError(e, sndStrerror(e))
	}
	c := &alsaCapture{done: make(chan struct{})}
	go func() {
		defer close(c.done)
		defer sndPcmClose(pcm)
		defer sndPcmDrop(pcm)
		c.loop(pcm, write)
	}()
	return c, nil
}

// alsaMicError is the error of a capture device that didn't open, of the
// negative errno ALSA returned and its words.
func alsaMicError(e int32, words string) error {
	switch syscall.Errno(-e) {
	case syscall.ENOENT, syscall.ENODEV:
		return fmt.Errorf("%w (ALSA: %s)", ErrNoMicrophone, words)
	case syscall.EBUSY:
		return fmt.Errorf("%w (ALSA: %s)", ErrMicrophoneBusy, words)
	}
	return fmt.Errorf("output: ALSA: %s", words)
}

// loop reads the device and hands what it read to write until Stop, or
// until a read fails past recovering, which Err then tells.
func (c *alsaCapture) loop(pcm uintptr, write func([]float32)) {
	buf := make([]float32, periodFrames)
	for !c.stopping.Load() {
		n := sndPcmReadi(pcm, unsafe.Pointer(&buf[0]), uintptr(len(buf)))
		if n < 0 {
			// An overrun or a suspend, recovered from by preparing the
			// device again.
			if e := sndPcmRecover(pcm, int32(n), 1); e < 0 {
				c.fail(fmt.Errorf("output: ALSA: %s", sndStrerror(e)))
				return
			}
			continue
		}
		write(buf[:n])
	}
}

// Stop stops the capture: write is not called once it returns.
func (c *alsaCapture) Stop() {
	c.stopping.Store(true)
	<-c.done
}
