package usbfs

import (
	"errors"
	"fmt"
	"math"
	"time"
	"unsafe"
)

// Control makes a control transfer on endpoint 0 and waits for it, at
// most timeout: a request's setup packet, its requestType, request, value
// and index (USB 2.0 9.3), and data, whose length is the packet's
// wLength. To the device (bit 7 of requestType clear), data are the bytes
// sent; from it, the room for those asked, which Control fills. It
// returns how many bytes went.
//
// usbfs takes at most a page of data, 4 KiB on most phones. A request to
// an interface or an endpoint claims its interface if no one has, which
// fails while a kernel driver holds it (EBUSY): so the AudioControl
// interface, which a DAC's clock is set through, is claimed first, as
// Kotlin's claimInterface does with force.
func (d *Device) Control(requestType, request uint8, value, index uint16, data []byte, timeout time.Duration) (int, error) {
	if len(data) > math.MaxUint16 || timeout <= 0 {
		return 0, fmt.Errorf("usbfs: control: %d bytes, in %v", len(data), timeout)
	}
	if err := d.open(); err != nil {
		return 0, err
	}
	// The data, as a pointer in the request, goes off Go's heap too:
	// the ioctl's argument is the request, which the kernel reads and
	// follows the pointer of while the call lasts.
	buf, err := d.k.alloc(max(len(data), 1))
	if err != nil {
		return 0, fmt.Errorf("usbfs: control: %w", err)
	}
	defer func() { _ = d.k.free(buf) }()
	in := requestType&0x80 != 0
	if !in {
		copy(buf, data)
	}
	// The timeout in whole milliseconds, rounded up, as 0 would wait for
	// ever.
	ms := timeout / time.Millisecond
	if timeout%time.Millisecond != 0 {
		ms++
	}
	c := ctrlTransfer{requestType: requestType, request: request, value: value, index: index, length: uint16(len(data)),
		timeout: uint32(min(ms, math.MaxUint32)), data: uintptr(unsafe.Pointer(&buf[0]))}
	n, e := d.k.control(&c)
	if e != 0 {
		return 0, fail("control", e)
	}
	n = min(max(n, 0), len(data))
	if in {
		copy(data, buf[:n])
	}
	return n, nil
}

// SetInterface selects the alt setting alt of the interface iface (USB
// 2.0 9.4.10): a stream's before its first transfer, and 0, which takes
// no bandwidth, after its last. usbfs kills the URBs in flight on the
// interface first: Reap returns their transfers with ErrDiscarded.
func (d *Device) SetInterface(iface, alt int) error {
	if iface < 0 || iface > math.MaxUint8 || alt < 0 || alt > math.MaxUint8 {
		return fmt.Errorf("usbfs: set interface %d to alt setting %d", iface, alt)
	}
	if err := d.open(); err != nil {
		return err
	}
	if e := d.k.setInterface(&setInterface{iface: uint32(iface), alt: uint32(alt)}); e != 0 {
		return fail("set interface", e)
	}
	return nil
}

// Claim claims the interface iface for the file descriptor, which
// fails while a kernel driver holds it (EBUSY): on Android, Kotlin's
// UsbDeviceConnection.claimInterface with force detaches the driver
// first.
func (d *Device) Claim(iface int) error { return d.interfaceOp("claim interface", iface, kernel.claim) }

// Release releases the interface iface. usbfs kills its URBs in flight
// first: Reap returns their transfers with ErrDiscarded.
func (d *Device) Release(iface int) error {
	return d.interfaceOp("release interface", iface, kernel.release)
}

func (d *Device) interfaceOp(op string, iface int, call func(kernel, uint32) Errno) error {
	if iface < 0 || iface > math.MaxUint8 {
		return fmt.Errorf("usbfs: %s %d", op, iface)
	}
	if err := d.open(); err != nil {
		return err
	}
	if e := call(d.k, uint32(iface)); e != 0 {
		return fail(op, e)
	}
	return nil
}

// Speed is the speed of a device's bus, as Linux's enum
// usb_device_speed numbers it (include/uapi/linux/usb/ch9.h), as
// usbaudio.Speed numbers its two too: usbaudio.Speed(s) converts it as it
// is.
type Speed int

// The speeds, from 0 for one not known yet.
const (
	UnknownSpeed Speed = iota
	LowSpeed
	FullSpeed
	HighSpeed
	WirelessSpeed
	SuperSpeed
	SuperSpeedPlus
)

var speedNames = [...]string{"unknown", "low", "full", "high", "wireless", "super", "super-plus"}

func (s Speed) String() string {
	if s >= 0 && int(s) < len(speedNames) {
		return speedNames[s] + " speed"
	}
	return fmt.Sprintf("speed %d", int(s))
}

// Speed returns the speed the device runs at, which its descriptors don't
// tell: a frame lasts a millisecond at full speed, a microframe 125 µs at
// high speed, and an endpoint's packets come each 2^(bInterval-1) of
// them. Linux has the ioctl since 4.13; before, the error wraps
// errors.ErrUnsupported.
func (d *Device) Speed() (Speed, error) {
	if err := d.open(); err != nil {
		return UnknownSpeed, err
	}
	s, e := d.k.speed()
	switch e {
	case 0:
		return Speed(s), nil
	case ENOTTY:
		return UnknownSpeed, fmt.Errorf("usbfs: speed: %w by Linux before 4.13 (%w)", errors.ErrUnsupported, e)
	}
	return UnknownSpeed, fail("speed", e)
}

// open returns the error of a reap that found the descriptor closed, or
// ErrClosed once Close has begun.
func (d *Device) open() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.dead != nil {
		return d.dead
	}
	if d.closing {
		return ErrClosed
	}
	return nil
}
