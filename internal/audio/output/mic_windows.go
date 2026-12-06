//go:build windows && (amd64 || arm64)

package output

// The microphone on Windows: WASAPI in shared mode on the default capture
// device, through the device enumerator playback uses, as song
// recognition hears the room (#638). Where the device offers it, the
// client asks for the raw stream (AUDCLNT_STREAMOPTIONS_RAW), without the
// echo cancelling and the noise suppression made for calls, which would
// take the music for noise. Windows asks the user nothing: Settings ›
// Privacy & security › Microphone keeps the microphone from desktop apps
// or lets them have it, and the client then fails with E_ACCESSDENIED.

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"
)

var (
	iidIAudioClient2 = guid{0x726778CD, 0xF60A, 0x4EDA, [8]byte{0x82, 0xDE, 0xE4, 0x76, 0x10, 0xCD, 0x78, 0xAA}}
	// pkeyRawProcessingSupported is
	// PKEY_Devices_AudioDevice_RawProcessingSupported, a VT_BOOL.
	pkeyRawProcessingSupported = propertyKey{guid{0x8943B373, 0x388C, 0x4395, [8]byte{0xB5, 0x57, 0xBC, 0x6D, 0xBA, 0xFF, 0xAF, 0xDB}}, 2}
)

const (
	eCapture = 1
	vtBool   = 11
	// streamOptionsRaw is AUDCLNT_STREAMOPTIONS_RAW, and categoryOther
	// AudioCategory_Other.
	streamOptionsRaw = 0x1
	categoryOther    = 0

	eAccessDenied       = 0x80070005
	audclntEDeviceInUse = 0x8889000A
)

// audioClientProperties is AudioClientProperties, as Windows 8.1 and
// later have it: 16 bytes.
type audioClientProperties struct {
	size     uint32
	offload  int32
	category uint32
	options  uint32
}

type iAudioClient2 struct{ vtbl *iAudioClient2Vtbl }

type iAudioClient2Vtbl struct {
	iAudioClientVtbl
	isOffloadCapable, setClientProperties, getBufferSizeLimits uintptr
}

func (c *iAudioClient2) release() { release(unsafe.Pointer(c), &c.vtbl.iUnknownVtbl) }

// CaptureMicrophone starts hearing the default capture device, as
// interleaved float32 mono at Rate, which Windows converts the device's
// sound to, and which the capture's goroutine hands to write about every
// 10 ms; write must not block. It returns once the capture runs, or why
// it can't: ErrNoMicrophone without a capture device, ErrMicrophoneBusy
// while another app holds it alone, and ErrMicrophoneRefused while the
// privacy settings keep it from desktop apps.
func CaptureMicrophone(write func([]float32)) (Hearing, error) {
	raw := false
	c, err := hearMicrophone(write, func() (*iAudioClient, error) { return activateMicrophone(&raw) })
	if err != nil && raw && !microphoneError(err) {
		// A device that took the raw stream but doesn't start it hears as
		// calls do.
		c, err = hearMicrophone(write, func() (*iAudioClient, error) { return activateMicrophone(nil) })
	}
	if err != nil {
		return nil, err
	}
	return c, nil
}

// hearMicrophone starts a capture of the client activate activates.
func hearMicrophone(write func([]float32), activate func() (*iAudioClient, error)) (*Capture, error) {
	c := &Capture{done: make(chan struct{})}
	ready := make(chan error, 1)
	go func() {
		defer close(c.done)
		c.run(activate, startMicrophone, write, ready)
	}()
	if err := <-ready; err != nil {
		<-c.done
		return nil, micError(err)
	}
	return c, nil
}

// activateMicrophone activates a client of the default capture device.
// With raw set, it asks for the device's raw stream, where it has one,
// and *raw tells whether it did.
func activateMicrophone(raw *bool) (*iAudioClient, error) {
	e, err := newDeviceEnumerator()
	if err != nil {
		return nil, err
	}
	defer e.release()
	d, err := e.defaultCapture()
	if err != nil {
		return nil, err
	}
	defer d.release()
	client, err := d.activateClient()
	if err != nil {
		return nil, err
	}
	if raw != nil && d.rawSupported() {
		*raw = client.askRaw()
	}
	return client, nil
}

// startMicrophone starts a client of the microphone, in mono.
func startMicrophone(client *iAudioClient) (*loopback, error) { return startCapture(client, 0, 1) }

func (e *iMMDeviceEnumerator) defaultCapture() (*iMMDevice, error) {
	var d *iMMDevice
	r, _, _ := syscall.SyscallN(e.vtbl.getDefaultAudioEndpoint, uintptr(unsafe.Pointer(e)),
		eCapture, eConsole, uintptr(unsafe.Pointer(&d)))
	if err := check(r); err != nil {
		return nil, err
	}
	return d, nil
}

// rawSupported reports whether the device offers a raw stream, as its
// property tells.
func (d *iMMDevice) rawSupported() bool {
	var store *iPropertyStore
	r, _, _ := syscall.SyscallN(d.vtbl.openPropertyStore, uintptr(unsafe.Pointer(d)), stgmRead, uintptr(unsafe.Pointer(&store)))
	if check(r) != nil {
		return false
	}
	defer store.release()
	var v propVariant
	r, _, _ = syscall.SyscallN(store.vtbl.getValue, uintptr(unsafe.Pointer(store)),
		uintptr(unsafe.Pointer(&pkeyRawProcessingSupported)), uintptr(unsafe.Pointer(&v)))
	if check(r) != nil {
		return false
	}
	defer syscall.SyscallN(procPropVariantClear.Addr(), uintptr(unsafe.Pointer(&v)))
	return propBool(&v)
}

// propBool returns the VARIANT_BOOL a PROPVARIANT holds, at the start of
// its union, false when it holds another type.
func propBool(v *propVariant) bool {
	return v.vt == vtBool && *(*int16)(unsafe.Pointer(&v.str)) != 0
}

// askRaw asks the client, before it's initialized, for the raw stream,
// through IAudioClient2, from Windows 8.1 on, and reports whether the
// client took it.
func (c *iAudioClient) askRaw() bool {
	var c2 *iAudioClient2
	r, _, _ := syscall.SyscallN(c.vtbl.queryInterface, uintptr(unsafe.Pointer(c)),
		uintptr(unsafe.Pointer(&iidIAudioClient2)), uintptr(unsafe.Pointer(&c2)))
	if check(r) != nil || c2 == nil {
		return false
	}
	defer c2.release()
	props := audioClientProperties{size: uint32(unsafe.Sizeof(audioClientProperties{})), category: categoryOther, options: streamOptionsRaw}
	r, _, _ = syscall.SyscallN(c2.vtbl.setClientProperties, uintptr(unsafe.Pointer(c2)), uintptr(unsafe.Pointer(&props)))
	return check(r) == nil
}

// micError returns err in the words of the microphone, when it's one of
// theirs: ErrNoMicrophone, or ErrMicrophoneBusy or ErrMicrophoneRefused
// wrapping the HRESULT.
func micError(err error) error {
	var h hresult
	switch {
	case errors.Is(err, ErrNoDevice):
		return ErrNoMicrophone
	case !errors.As(err, &h):
		return err
	case h == audclntEDeviceInUse:
		return fmt.Errorf("%w (%v)", ErrMicrophoneBusy, err)
	case h == eAccessDenied:
		return fmt.Errorf("%w (%v)", ErrMicrophoneRefused, err)
	}
	return err
}
