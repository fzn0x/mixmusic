//go:build linux

package output

import (
	"bytes"
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

// pumpThread locks the goroutine of a USB DAC's stream (usbdac_stream.go)
// to its thread, for good, so that the thread ends with it, and raises
// the thread's priority to nice -16 where the system lets it, as Android
// lets apps raise theirs to -20 (its init.rc sets RLIMIT_NICE so). It
// can't have SCHED_FIFO, which apps aren't given.
func pumpThread() {
	runtime.LockOSThread()
	_ = syscall.Setpriority(syscall.PRIO_PROCESS, syscall.Gettid(), -16)
}

// usbdevfsGetDriver is USBDEVFS_GETDRIVER, _IOW('U', 8, struct
// usbdevfs_getdriver), of include/uapi/linux/usbdevice_fs.h: the same
// number on each architecture Android runs on, as the struct holds no
// pointer. It needs no claim of the interface, nor a privilege.
const usbdevfsGetDriver = 0x41045508

// usbGetDriver is struct usbdevfs_getdriver: the interface asked about, and
// the name of its driver, ended by a zero.
type usbGetDriver struct {
	iface  uint32
	driver [256]byte
}

// driverOf returns the name of the kernel's driver of the interface iface
// of the usbfs device of fd, as "snd-usb-audio", or "usbfs" for one an app
// claimed; "" where none has it.
func driverOf(fd, iface int) (string, error) {
	g := usbGetDriver{iface: uint32(iface)}
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), usbdevfsGetDriver, uintptr(unsafe.Pointer(&g)))
	switch e {
	case 0:
	case syscall.ENODATA:
		return "", nil
	default:
		return "", fmt.Errorf("usbfs: the driver of interface %d: %w", iface, e)
	}
	if n := bytes.IndexByte(g.driver[:], 0); n >= 0 {
		return string(g.driver[:n]), nil
	}
	return string(g.driver[:]), nil
}
