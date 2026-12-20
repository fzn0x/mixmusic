//go:build windows && amd64 && !noasio

// This file is part of MixMusic's asio package, under the GNU General Public
// License, version 3 only (LICENSE). It translates the IASIO interface of
// Steinberg's ASIO SDK 2.3.5, (c) 2026 Steinberg Media Technologies GmbH,
// common/iasiodrv.h, into Go: changed for MixMusic on 2026-12-20.

package asio

// The calls of IASIO's methods (iasiodrv.h:27-54), through
// syscall.SyscallN. A driver is a C++ object: on 64-bit Windows its methods
// take the object first, then their arguments, as any function does. Go's
// syscalls on amd64 pass the first four arguments in both the integer and
// the floating-point registers, so that the bits of a double in an
// argument's slot reach a method that takes a double, as CanSampleRate and
// SetSampleRate do: hence amd64 only. A driver writes an ASIOInt32 in the
// low half of a return register: the results are read as int32.

import (
	"math"
	"syscall"
	"unsafe"
)

// call calls the method of d at slot with args. An argument may be a
// pointer converted to uintptr in call's own argument list, as
// uintptr(unsafe.Pointer(&v)): the directive moves what it points to to
// the heap, which Go never moves, and keeps it for the call, so that the
// driver writes where v is, even as the host's callbacks, which a driver
// may call from within, grow the goroutine's stack.
//
//go:uintptrescapes
func (d *Driver) call(slot uintptr, args ...uintptr) int32 {
	r, _, _ := syscall.SyscallN(slot, append([]uintptr{uintptr(unsafe.Pointer(d))}, args...)...)
	return int32(r)
}

// check is the error of what a method returned: nil for OK, and for
// Success, which some drivers return for OK too.
func check(r int32) error {
	if e := Error(r); e != OK && e != Success {
		return e
	}
	return nil
}

// cString is the text of b up to its first 0, n bytes at most.
func cString(b []byte, n int) string {
	b = b[:min(n, len(b))]
	for i, c := range b {
		if c == 0 {
			return string(b[:i])
		}
	}
	return string(b)
}

// Release releases the driver (IUnknown's), and returns how many
// references are left.
func (d *Driver) Release() uint32 {
	r, _, _ := syscall.SyscallN(d.Vtbl.Release, uintptr(unsafe.Pointer(d)))
	return uint32(r)
}

// Init is init (iasiodrv.h:29): it readies the driver, whose dialogs belong
// to the window sysHandle, and reports whether it could. ErrorMessage then
// says why not.
func (d *Driver) Init(sysHandle uintptr) bool {
	return d.call(d.Vtbl.Init, sysHandle) != False
}

// Name is getDriverName (iasiodrv.h:31): the driver's name.
func (d *Driver) Name() string {
	// Room past the SDK's length, for a driver that writes past it.
	var b [2 * DriverNameLength]byte
	d.call(d.Vtbl.GetDriverName, uintptr(unsafe.Pointer(&b[0])))
	return cString(b[:], DriverNameLength)
}

// Version is getDriverVersion (iasiodrv.h:32): the driver's own number for
// its version.
func (d *Driver) Version() int32 { return d.call(d.Vtbl.GetDriverVersion) }

// ErrorMessage is getErrorMessage (iasiodrv.h:34): why the driver's last
// call failed, in its words.
func (d *Driver) ErrorMessage() string {
	var b [2 * ErrorMessageLength]byte
	d.call(d.Vtbl.GetErrorMessage, uintptr(unsafe.Pointer(&b[0])))
	return cString(b[:], ErrorMessageLength)
}

// Start is start (iasiodrv.h:35): the driver starts calling BufferSwitch.
func (d *Driver) Start() error { return check(d.call(d.Vtbl.Start)) }

// Stop is stop (iasiodrv.h:36): once it returns, the driver calls
// BufferSwitch no more.
func (d *Driver) Stop() error { return check(d.call(d.Vtbl.Stop)) }

// Channels is getChannels (iasiodrv.h:37): how many inputs and outputs the
// driver has.
func (d *Driver) Channels() (inputs, outputs int, err error) {
	var in, out int32
	err = check(d.call(d.Vtbl.GetChannels, uintptr(unsafe.Pointer(&in)), uintptr(unsafe.Pointer(&out))))
	return int(in), int(out), err
}

// Latencies is getLatencies (iasiodrv.h:38): in frames, how old the input
// is as BufferSwitch reads it, and how long after BufferSwitch what the
// host writes then sounds.
func (d *Driver) Latencies() (input, output int, err error) {
	var in, out int32
	err = check(d.call(d.Vtbl.GetLatencies, uintptr(unsafe.Pointer(&in)), uintptr(unsafe.Pointer(&out))))
	return int(in), int(out), err
}

// BufferSizes are the sizes of buffer a driver takes, in frames, as
// getBufferSize tells them (iasiodrv.h:39): from Min to Max, in steps of
// Granularity, or in powers of two where it is -1, and the one it prefers.
type BufferSizes struct {
	Min, Max, Preferred, Granularity int
}

// BufferSize is getBufferSize (iasiodrv.h:39).
func (d *Driver) BufferSize() (BufferSizes, error) {
	var least, most, preferred, granularity int32
	err := check(d.call(d.Vtbl.GetBufferSize, uintptr(unsafe.Pointer(&least)), uintptr(unsafe.Pointer(&most)),
		uintptr(unsafe.Pointer(&preferred)), uintptr(unsafe.Pointer(&granularity))))
	return BufferSizes{int(least), int(most), int(preferred), int(granularity)}, err
}

// CanSampleRate is canSampleRate (iasiodrv.h:41): nil when the driver plays
// at rate, in Hz, NoClock when it doesn't.
func (d *Driver) CanSampleRate(rate float64) error {
	return check(d.call(d.Vtbl.CanSampleRate, uintptr(math.Float64bits(rate))))
}

// SampleRate is getSampleRate (iasiodrv.h:42): the rate the driver plays
// at, in Hz.
func (d *Driver) SampleRate() (float64, error) {
	var rate float64
	err := check(d.call(d.Vtbl.GetSampleRate, uintptr(unsafe.Pointer(&rate))))
	return rate, err
}

// SetSampleRate is setSampleRate (iasiodrv.h:43): the driver plays at rate,
// in Hz.
func (d *Driver) SetSampleRate(rate float64) error {
	return check(d.call(d.Vtbl.SetSampleRate, uintptr(math.Float64bits(rate))))
}

// ChannelInfo is getChannelInfo (iasiodrv.h:47): what the driver tells of
// its input or output channel, from 0.
func (d *Driver) ChannelInfo(channel int, input bool) (ChannelInfo, error) {
	info := ChannelInfo{Channel: int32(channel)}
	if input {
		info.IsInput = True
	}
	err := check(d.call(d.Vtbl.GetChannelInfo, uintptr(unsafe.Pointer(&info))))
	return info, err
}

// CreateBuffers is createBuffers (iasiodrv.h:48): the driver gives each
// channel of infos its buffer, of size frames in each half, and calls the
// host's callbacks from then on, until DisposeBuffers. callbacks must stay
// where it is until then.
func (d *Driver) CreateBuffers(infos []BufferInfo, size int, callbacks *Callbacks) error {
	if len(infos) == 0 {
		return InvalidParameter
	}
	return check(d.call(d.Vtbl.CreateBuffers, uintptr(unsafe.Pointer(&infos[0])), uintptr(len(infos)), uintptr(size),
		uintptr(unsafe.Pointer(callbacks))))
}

// DisposeBuffers is disposeBuffers (iasiodrv.h:50): the driver stops, and
// lets the buffers go.
func (d *Driver) DisposeBuffers() error { return check(d.call(d.Vtbl.DisposeBuffers)) }

// ControlPanel is controlPanel (iasiodrv.h:51): the driver shows its own
// settings.
func (d *Driver) ControlPanel() error { return check(d.call(d.Vtbl.ControlPanel)) }

// OutputReady is outputReady (iasiodrv.h:53): the host wrote the half of
// this buffer switch. A driver that returns OK takes it a buffer sooner;
// others return NotPresent, and are not called so again.
func (d *Driver) OutputReady() error {
	r, _, _ := syscall.SyscallN(d.Vtbl.OutputReady, uintptr(unsafe.Pointer(d)))
	return check(int32(r))
}
