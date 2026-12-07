//go:build darwin && !ios && (amd64 || arm64)

package output

// The microphone on macOS: an input queue (AudioQueueNewInput) on the
// default input device, beside the output queue of output_darwin.go, as
// song recognition hears the room (#638). The queue's own thread hands
// back each buffer it filled, and the capture's goroutine reads it and
// queues it again. An input queue gives the device's sound as it is,
// without the voice processing of calls. macOS asks the user before an
// app first hears the microphone, with the reason of
// NSMicrophoneUsageDescription in the app's Info.plist, and the hardened
// runtime gives an app no microphone without the
// com.apple.security.device.audio-input entitlement: both are in
// mygo.config.ts. Refused, the queue hears silence.

import (
	"errors"
	"fmt"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	// micBuffers are how many buffers an input queue holds, of micFrames
	// each: 200 ms in all.
	micBuffers = 4
	micFrames  = Rate / 20
	// micStall is how long an input queue may hand back no buffer before
	// the capture says it stopped.
	micStall = time.Second
)

var (
	micOnce sync.Once
	micErr  error

	audioQueueNewInput func(format *audioStreamBasicDescription, callback uintptr, user uintptr, runLoop, runLoopMode uintptr, flags uint32, out *uintptr) int32

	// micCallback is made once, as callbacks are limited; it hands the
	// buffers a queue filled to its capture, in micQueues.
	micCallback uintptr
	micQueues   sync.Map // queue → *micCapture
)

// loadMicrophone loads what an input queue needs of AudioToolbox.
func loadMicrophone() error {
	micOnce.Do(func() {
		if micErr = loadAudioToolbox(); micErr != nil {
			return
		}
		lib, err := purego.Dlopen("/System/Library/Frameworks/AudioToolbox.framework/AudioToolbox", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			micErr = fmt.Errorf("output: AudioToolbox: %w", err)
			return
		}
		purego.RegisterLibFunc(&audioQueueNewInput, lib, "AudioQueueNewInput")
		// AudioQueueInputCallback's arguments after the buffer, its time
		// and its packets, aren't read.
		micCallback = purego.NewCallback(func(user, q uintptr, b *audioQueueBuffer) {
			if v, ok := micQueues.Load(q); ok {
				select {
				case v.(*micCapture).full <- b:
				default:
				}
			}
		})
	})
	return micErr
}

// micCapture hears an input queue.
type micCapture struct {
	stopped
	q    uintptr
	full chan *audioQueueBuffer
	stop chan struct{}
	once sync.Once
	done chan struct{}
}

// CaptureMicrophone starts hearing the default input device, through an
// input queue, as interleaved float32 mono at Rate, which the queue
// converts the device's sound to, and which the capture's goroutine hands
// to write every 50 ms; write must not block. It returns once the queue
// runs, or why it can't: ErrNoMicrophone without an input device.
func CaptureMicrophone(write func([]float32)) (Hearing, error) {
	if err := loadMicrophone(); err != nil {
		return nil, err
	}
	desc := audioStreamBasicDescription{
		sampleRate:       Rate,
		formatID:         kAudioFormatLinearPCM,
		formatFlags:      kAudioFormatFlagsNativeFloatPacked,
		bytesPerPacket:   4,
		framesPerPacket:  1,
		bytesPerFrame:    4,
		channelsPerFrame: 1,
		bitsPerChannel:   32,
	}
	m := &micCapture{full: make(chan *audioQueueBuffer, micBuffers), stop: make(chan struct{}), done: make(chan struct{})}
	if st := audioQueueNewInput(&desc, micCallback, 0, 0, 0, 0, &m.q); st != 0 {
		return nil, micStatus("AudioQueueNewInput", st)
	}
	micQueues.Store(m.q, m)
	fail := func(err error) (Hearing, error) {
		m.dispose()
		return nil, err
	}
	for range micBuffers {
		var b *audioQueueBuffer
		if st := audioQueueAllocateBuffer(m.q, micFrames*4, &b); st != 0 {
			return fail(micStatus("AudioQueueAllocateBuffer", st))
		}
		if st := audioQueueEnqueueBuffer(m.q, b, 0, 0); st != 0 {
			return fail(micStatus("AudioQueueEnqueueBuffer", st))
		}
	}
	if st := audioQueueStart(m.q, 0); st != 0 {
		return fail(micStatus("AudioQueueStart", st))
	}
	go m.loop(write)
	return m, nil
}

// micStatus is the error of an input queue's call: ErrNoMicrophone where
// there is no input device to hear.
func micStatus(call string, st int32) error {
	if err := osStatus(call, st); !errors.Is(err, ErrNoDevice) {
		return err
	}
	return fmt.Errorf("%w (%s: OSStatus %d)", ErrNoMicrophone, call, st)
}

// loop hands each buffer the queue filled to write, and queues it again,
// until Stop, or until the queue stops filling them, which Err then
// tells.
func (m *micCapture) loop(write func([]float32)) {
	defer close(m.done)
	frames := make([]float32, 0, micFrames)
	stalled := time.NewTimer(micStall)
	defer stalled.Stop()
	for {
		select {
		case <-m.stop:
			return
		case b := <-m.full:
			n := min(int(b.audioDataByteSize)/4, micFrames)
			frames = append(frames[:0], unsafe.Slice((*float32)(b.audioData), n)...)
			b.audioDataByteSize = 0
			if st := audioQueueEnqueueBuffer(m.q, b, 0, 0); st != 0 {
				m.fail(micStatus("AudioQueueEnqueueBuffer", st))
				return
			}
			write(frames)
			stalled.Reset(micStall)
		case <-stalled.C:
			m.fail(errors.New("output: the microphone's audio queue stopped hearing"))
			return
		}
	}
}

// Stop stops the capture and disposes of its queue: write is not called
// once it returns.
func (m *micCapture) Stop() {
	m.once.Do(func() {
		close(m.stop)
		<-m.done
		m.dispose()
	})
}

// dispose stops the queue and disposes of it.
func (m *micCapture) dispose() {
	audioQueueStop(m.q, true)
	audioQueueDispose(m.q, true)
	micQueues.Delete(m.q)
}
