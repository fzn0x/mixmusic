package usbfs

import "unsafe"

// The structures usbfs reads and writes, as include/uapi/linux/usbdevice_fs.h
// lays them out (Linux 6.12). C's pointers are uintptr here and its ints
// int32, so the same Go types take each ABI's layout: pointers of 8 bytes
// on arm64 and amd64, of 4 on 32-bit arm, where usbfs's compat ioctls
// read the same layout as a 32-bit kernel. abi_linux.go fails to compile
// on any of the three if a size or an offset differs from the header's.

// urb is struct usbdevfs_urb. The header ends it with iso_frame_desc, an
// array of no length: a URB's isoPackets follow it in memory, where the
// kernel reads them at submit and writes their results at reap.
type urb struct {
	typ      uint8
	endpoint uint8
	status   int32
	flags    uint32
	buffer   uintptr
	// bufferLength is the kernel's to set for an isochronous URB: the
	// sum of its packets' lengths.
	bufferLength int32
	actualLength int32
	startFrame   int32
	// numberOfPackets shares its place with stream_id, for bulk streams.
	numberOfPackets int32
	errorCount      int32
	signr           uint32
	usercontext     uintptr
}

// isoPacket is struct usbdevfs_iso_packet_desc. Its status is a negative
// errno, which the kernel writes in an unsigned int.
type isoPacket struct {
	length       uint32
	actualLength uint32
	status       uint32
}

// ctrlTransfer is struct usbdevfs_ctrltransfer: a control transfer on
// endpoint 0, which the ioctl makes and waits for.
type ctrlTransfer struct {
	requestType uint8
	request     uint8
	value       uint16
	index       uint16
	length      uint16
	// timeout is in milliseconds; 0 waits for ever.
	timeout uint32
	data    uintptr
}

// setInterface is struct usbdevfs_setinterface.
type setInterface struct {
	iface uint32
	alt   uint32
}

// The values of a URB's type and flags that this package sends.
const (
	// urbTypeISO is USBDEVFS_URB_TYPE_ISO.
	urbTypeISO = 0
	// urbISOASAP is USBDEVFS_URB_ISO_ASAP: the kernel starts the URB at
	// the next frame free, not at its startFrame, which a zeroed URB
	// would leave in the past, and the kernel would drop.
	urbISOASAP = 0x02
)

// The ioctls' numbers, as asm-generic/ioctl.h's _IOC makes them, which
// arm, arm64 and x86 take: the direction in bits 31..30 (read 2, write
// 1, as the header names them), the size of the argument in bits 29..16,
// usbfs's type, 'U', in bits 15..8 and the ioctl's number in bits 7..0.
// The sizes are the Go types', so each ABI gets its own numbers: the 32-bit
// ones are those usbfs knows as USBDEVFS_SUBMITURB32 and the like.
const (
	iocWrite = 1 << 30
	iocRead  = 2 << 30
	iocSize  = 16
	iocUSB   = 'U' << 8

	// opControl is USBDEVFS_CONTROL: _IOWR('U', 0, struct usbdevfs_ctrltransfer).
	opControl = iocRead | iocWrite | unsafe.Sizeof(ctrlTransfer{})<<iocSize | iocUSB | 0
	// opSetInterface is USBDEVFS_SETINTERFACE: _IOR('U', 4, struct usbdevfs_setinterface).
	opSetInterface = iocRead | unsafe.Sizeof(setInterface{})<<iocSize | iocUSB | 4
	// opSubmitURB is USBDEVFS_SUBMITURB: _IOR('U', 10, struct usbdevfs_urb).
	opSubmitURB = iocRead | unsafe.Sizeof(urb{})<<iocSize | iocUSB | 10
	// opDiscardURB is USBDEVFS_DISCARDURB: _IO('U', 11). Its argument is
	// the URB's address itself.
	opDiscardURB = iocUSB | 11
	// opReapURB is USBDEVFS_REAPURB: _IOW('U', 12, void *). The kernel
	// writes the address of the URB it reaps at the argument.
	opReapURB = iocWrite | unsafe.Sizeof(uintptr(0))<<iocSize | iocUSB | 12
	// opReapURBNDelay is USBDEVFS_REAPURBNDELAY: _IOW('U', 13, void *).
	opReapURBNDelay = iocWrite | unsafe.Sizeof(uintptr(0))<<iocSize | iocUSB | 13
	// opClaimInterface is USBDEVFS_CLAIMINTERFACE: _IOR('U', 15, unsigned int).
	opClaimInterface = iocRead | unsafe.Sizeof(uint32(0))<<iocSize | iocUSB | 15
	// opReleaseInterface is USBDEVFS_RELEASEINTERFACE: _IOR('U', 16, unsigned int).
	opReleaseInterface = iocRead | unsafe.Sizeof(uint32(0))<<iocSize | iocUSB | 16
	// opGetSpeed is USBDEVFS_GET_SPEED: _IO('U', 31), which returns the
	// speed. Linux has it since 4.13.
	opGetSpeed = iocUSB | 31
)
