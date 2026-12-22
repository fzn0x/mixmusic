package usbfs

import (
	"testing"
	"unsafe"
)

// abi is what include/uapi/linux/usbdevice_fs.h makes of a URB, a
// control transfer and the ioctls' numbers on an ABI, as gcc gave
// them from the header, with sizeof, offsetof and the USBDEVFS_ macros,
// for x86-64 and for i386 (-m32).
type abi struct {
	urb, urbBuffer, urbUsercontext, isoPacket, ctrl, ctrlData, setInterface    uintptr
	control, setIntf, submit, discard, reap, reapNDelay, claim, release, speed uintptr
}

var (
	lp64 = abi{
		urb: 56, urbBuffer: 16, urbUsercontext: 48, isoPacket: 12, ctrl: 24, ctrlData: 16, setInterface: 8,
		control: 0xc0185500, setIntf: 0x80085504, submit: 0x8038550a, discard: 0x550b,
		reap: 0x4008550c, reapNDelay: 0x4008550d, claim: 0x8004550f, release: 0x80045510, speed: 0x551f,
	}
	ilp32 = abi{
		urb: 44, urbBuffer: 12, urbUsercontext: 40, isoPacket: 12, ctrl: 16, ctrlData: 12, setInterface: 8,
		control: 0xc0105500, setIntf: 0x80085504, submit: 0x802c550a, discard: 0x550b,
		reap: 0x4004550c, reapNDelay: 0x4004550d, claim: 0x8004550f, release: 0x80045510, speed: 0x551f,
	}
)

// TestLayout checks the Go types and the ioctls' numbers against the
// header's on the architecture the test runs on: those of arm64 and amd64
// where pointers take 8 bytes, those of 32-bit arm where they take 4, as
// GOARCH=386 runs them on a computer. abi_linux.go checks every field as
// the package builds for Android.
func TestLayout(t *testing.T) {
	want := lp64
	if unsafe.Sizeof(uintptr(0)) == 4 {
		want = ilp32
	}
	got := abi{
		urb: unsafe.Sizeof(urb{}), urbBuffer: unsafe.Offsetof(urb{}.buffer), urbUsercontext: unsafe.Offsetof(urb{}.usercontext),
		isoPacket: unsafe.Sizeof(isoPacket{}), ctrl: unsafe.Sizeof(ctrlTransfer{}), ctrlData: unsafe.Offsetof(ctrlTransfer{}.data),
		setInterface: unsafe.Sizeof(setInterface{}),
		control:      opControl, setIntf: opSetInterface, submit: opSubmitURB, discard: opDiscardURB,
		reap: opReapURB, reapNDelay: opReapURBNDelay, claim: opClaimInterface, release: opReleaseInterface, speed: opGetSpeed,
	}
	if got != want {
		t.Errorf("layout on %d-bit pointers:\n got %#v\nwant %#v", 8*unsafe.Sizeof(uintptr(0)), got, want)
	}
}
