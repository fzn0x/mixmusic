//go:build linux

package output

import (
	"errors"
	"os"
	"syscall"
	"testing"
	"unsafe"
)

// TestDriverOfSize checks that struct usbdevfs_getdriver is as long as the
// number of USBDEVFS_GETDRIVER says, of 'U' and 8, as Linux writes as much
// into it.
func TestDriverOfSize(t *testing.T) {
	if s := unsafe.Sizeof(usbGetDriver{}); usbdevfsGetDriver>>16&0x3fff != s {
		t.Errorf("struct usbdevfs_getdriver is %d bytes, the ioctl says %d", s, usbdevfsGetDriver>>16&0x3fff)
	}
	if usbdevfsGetDriver>>30 != 1 || usbdevfsGetDriver>>8&0xff != 'U' || usbdevfsGetDriver&0xff != 8 {
		t.Errorf("%#x isn't _IOW('U', 8, ...)", usbdevfsGetDriver)
	}
}

// TestDriverOfNotUSB asks a file that isn't a USB device: an error, which
// the driver takes for a driver not known, not for none.
func TestDriverOfNotUSB(t *testing.T) {
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Skip(err)
	}
	defer f.Close()
	name, err := driverOf(int(f.Fd()), 0)
	if err == nil || !errors.Is(err, syscall.ENOTTY) || name != "" {
		t.Errorf("%q, %v; want ENOTTY", name, err)
	}
}
