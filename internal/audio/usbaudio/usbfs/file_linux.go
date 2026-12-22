//go:build linux && (amd64 || arm64 || arm)

package usbfs

import (
	"fmt"
	"syscall"
	"unsafe"
)

// Open returns the Device of fd, a usbfs file descriptor, as Android's
// UsbDeviceConnection.getFileDescriptor gives it, with memory for c's
// URBs. The Device never closes fd: its owner does, after Close, as a
// URB in flight refers to it, and nothing else may reap on it. Call
// Close again, after one that gave up, only while fd is still open: once
// its owner closed it, its number may be another device's.
func Open(fd int, c Config) (*Device, error) {
	if fd < 0 {
		return nil, fmt.Errorf("usbfs: file descriptor %d", fd)
	}
	return newDevice(file(fd), c)
}

// file makes usbfs's ioctls on a file descriptor. The URBs and a control
// transfer's data, whose addresses the kernel keeps or follows, are in
// memory mmap gave, off Go's heap. The other arguments are Go values the
// kernel reads or writes only while the ioctl lasts: each is converted to
// a uintptr in the syscall.Syscall call itself, as unsafe.Pointer's rule
// 4 asks, so it lives, and stays, until the call returns.
type file int

func (f file) alloc(n int) ([]byte, error) {
	return syscall.Mmap(-1, 0, n, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_ANON|syscall.MAP_PRIVATE)
}

func (f file) free(b []byte) error { return syscall.Munmap(b) }

func (f file) submit(u *urb) Errno {
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(f), opSubmitURB, uintptr(unsafe.Pointer(u)))
	return Errno(e)
}

func (f file) discard(u *urb) Errno {
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(f), opDiscardURB, uintptr(unsafe.Pointer(u)))
	return Errno(e)
}

func (f file) reap(wait bool) (uintptr, Errno) {
	var addr uintptr
	op := uintptr(opReapURBNDelay)
	if wait {
		op = opReapURB
	}
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(f), op, uintptr(unsafe.Pointer(&addr)))
	return addr, Errno(e)
}

func (f file) control(c *ctrlTransfer) (int, Errno) {
	n, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(f), opControl, uintptr(unsafe.Pointer(c)))
	return int(n), Errno(e)
}

func (f file) setInterface(s *setInterface) Errno {
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(f), opSetInterface, uintptr(unsafe.Pointer(s)))
	return Errno(e)
}

func (f file) claim(iface uint32) Errno {
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(f), opClaimInterface, uintptr(unsafe.Pointer(&iface)))
	return Errno(e)
}

func (f file) release(iface uint32) Errno {
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(f), opReleaseInterface, uintptr(unsafe.Pointer(&iface)))
	return Errno(e)
}

func (f file) speed() (int, Errno) {
	s, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(f), opGetSpeed, 0)
	return int(s), Errno(e)
}
