//go:build linux && !android && (amd64 || arm64)

package output

// What this computer plays, on Linux: a record stream of PulseAudio's, or
// of PipeWire's PulseAudio server, on the monitor of the default sink
// (@DEFAULT_MONITOR@), which hears all that plays there, as song
// recognition hears it (#637).

import (
	"fmt"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
)

var (
	recordOnce sync.Once
	recordErr  error

	paSimpleRead func(s uintptr, data unsafe.Pointer, bytes uintptr, err *int32) int32
)

const (
	paStreamRecord = 2
	// defaultMonitor names the monitor of the default sink.
	defaultMonitor = "@DEFAULT_MONITOR@"
)

// loadRecord loads what a record stream needs of PulseAudio's simple API.
func loadRecord() error {
	recordOnce.Do(func() {
		if err := loadPulse(); err != nil {
			recordErr = fmt.Errorf("%w (%v)", ErrNoSoundServer, err)
			return
		}
		lib, err := purego.Dlopen("libpulse-simple.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			recordErr = fmt.Errorf("%w (%v)", ErrNoSoundServer, err)
			return
		}
		purego.RegisterLibFunc(&paSimpleRead, lib, "pa_simple_read")
	})
	return recordErr
}

// pulseCapture hears a record stream: the default sink's monitor, or the
// microphone (mic_linux.go).
type pulseCapture struct {
	stopped
	// channels are the stream's.
	channels int
	stopping atomic.Bool
	done     chan struct{}
}

// CaptureSystem starts hearing what plays on the default sink, through a
// record stream on its monitor, as interleaved float32 stereo at Rate,
// which the capture's goroutine hands to write every 10 ms; write must not
// block. The monitor gives silence while nothing plays. It returns once
// the stream is open, or ErrNoSoundServer where no server answers.
func CaptureSystem(write func([]float32)) (Hearing, error) {
	if err := loadRecord(); err != nil {
		return nil, err
	}
	spec := paSampleSpec{format: paSampleFloat32LE, rate: Rate, channels: 2}
	// A fragment of 10 ms: each read returns as soon.
	attr := paBufferAttr{maxLength: ^uint32(0), tLength: ^uint32(0), preBuf: ^uint32(0), minReq: ^uint32(0), fragSize: periodFrames * 8}
	var code int32
	s := paSimpleNew(nil, cstr("MixMusic"), paStreamRecord, cstr(defaultMonitor), cstr("Song recognition"), &spec, nil, unsafe.Pointer(&attr), &code)
	if s == 0 {
		return nil, fmt.Errorf("%w (%s)", ErrNoSoundServer, paStrerror(code))
	}
	c := &pulseCapture{channels: 2, done: make(chan struct{})}
	go func() {
		defer close(c.done)
		defer paSimpleFree(s)
		c.loop(s, write)
	}()
	return c, nil
}

// loop reads the stream and hands it to write until Stop, or until a read
// fails, which Err then tells.
func (c *pulseCapture) loop(s uintptr, write func([]float32)) {
	buf := make([]float32, c.channels*periodFrames)
	for !c.stopping.Load() {
		var code int32
		if paSimpleRead(s, unsafe.Pointer(&buf[0]), uintptr(len(buf)*4), &code) < 0 {
			c.fail(fmt.Errorf("output: PulseAudio: %s", paStrerror(code)))
			return
		}
		write(buf)
	}
}

// Stop stops the capture: write is not called once it returns.
func (c *pulseCapture) Stop() {
	c.stopping.Store(true)
	<-c.done
}
