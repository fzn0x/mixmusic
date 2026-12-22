//go:build linux && (amd64 || arm64 || arm)

package usbfs

import (
	"errors"
	"os"
	"syscall"
	"testing"
	"time"
)

// TestOpenNotUSB opens a Device on /dev/null, whose ioctls all answer
// ENOTTY: what usbfs's own would be is for a phone and a DAC to tell, but
// each of the package's ioctls reaches the kernel and comes back, and the
// URBs' memory is mapped, page-aligned, and unmapped at Close.
func TestOpenNotUSB(t *testing.T) {
	null, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	d, err := Open(int(null.Fd()), small)
	if err != nil {
		t.Fatal(err)
	}
	if d.base%uintptr(syscall.Getpagesize()) != 0 || len(d.mem) != small.URBs*d.stride {
		t.Errorf("URBs' memory of %d bytes at %#x; want %d, at a page", len(d.mem), d.base, small.URBs*d.stride)
	}
	if err := d.Submit(out(0, 4)); !errors.Is(err, ENOTTY) {
		t.Errorf("Submit: %v; want ENOTTY", err)
	}
	if _, err := d.Control(0xa1, 1, 0, 0, make([]byte, 4), time.Second); !errors.Is(err, ENOTTY) {
		t.Errorf("Control: %v; want ENOTTY", err)
	}
	if err := d.SetInterface(1, 1); !errors.Is(err, ENOTTY) {
		t.Errorf("SetInterface: %v; want ENOTTY", err)
	}
	if err := d.Claim(1); !errors.Is(err, ENOTTY) {
		t.Errorf("Claim: %v; want ENOTTY", err)
	}
	if err := d.Release(1); !errors.Is(err, ENOTTY) {
		t.Errorf("Release: %v; want ENOTTY", err)
	}
	// Nothing is in flight, so the Device makes none of these: the file
	// makes them itself.
	k := file(null.Fd())
	_, reapNow := k.reap(false)
	_, reapWait := k.reap(true)
	for name, e := range map[string]Errno{"DISCARDURB": k.discard(d.urbAt(0)), "REAPURBNDELAY": reapNow, "REAPURB": reapWait} {
		if e != ENOTTY {
			t.Errorf("%s: %v; want ENOTTY", name, e)
		}
	}
	if _, err := d.Speed(); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("Speed: %v; want ErrUnsupported", err)
	}
	if _, err := d.Reap(); !errors.Is(err, ErrIdle) {
		t.Errorf("Reap: %v; want ErrIdle, nothing in flight", err)
	}
	if err := d.Close(); err != nil || d.mem != nil {
		t.Errorf("Close: %v, %d bytes still mapped", err, len(d.mem))
	}
	if _, err := Open(-1, small); err == nil {
		t.Error("Open(-1) went")
	}
}
