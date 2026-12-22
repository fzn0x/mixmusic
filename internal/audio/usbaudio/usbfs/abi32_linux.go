//go:build linux && arm

package usbfs

// The sizes and offsets of include/uapi/linux/usbdevice_fs.h's
// structures, in bytes, on 32-bit arm, where a pointer takes 4 bytes and
// nothing is padded, as a 32-bit kernel reads them, and a 64-bit one too
// for a 32-bit app, as struct usbdevfs_urb32 and the other compat
// structures of include/linux/usbdevice_fs.h. gcc gave them from the
// header for i386, whose C ABI
// lays these types, none wider than 4 bytes, out as 32-bit arm's EABI
// does.
const (
	abiURB                = 44
	abiURBStatus          = 4
	abiURBFlags           = 8
	abiURBBuffer          = 12
	abiURBBufferLength    = 16
	abiURBActualLength    = 20
	abiURBStartFrame      = 24
	abiURBNumberOfPackets = 28
	abiURBErrorCount      = 32
	abiURBSignr           = 36
	abiURBUsercontext     = 40
	abiISOPacket          = 12
	abiCtrlTransfer       = 16
	abiCtrlLength         = 6
	abiCtrlTimeout        = 8
	abiCtrlData           = 12
	abiSetInterface       = 8
)
