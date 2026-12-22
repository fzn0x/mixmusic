//go:build linux && (amd64 || arm64)

package usbfs

// The sizes and offsets of include/uapi/linux/usbdevice_fs.h's
// structures, in bytes, on the 64-bit ABIs, where a pointer takes 8 bytes
// and its alignment pads the URB after flags and the control transfer
// after timeout. gcc gave them from the header, with sizeof and
// offsetof on x86-64; arm64's C ABI lays these types out the same.
const (
	abiURB                = 56
	abiURBStatus          = 4
	abiURBFlags           = 8
	abiURBBuffer          = 16
	abiURBBufferLength    = 24
	abiURBActualLength    = 28
	abiURBStartFrame      = 32
	abiURBNumberOfPackets = 36
	abiURBErrorCount      = 40
	abiURBSignr           = 44
	abiURBUsercontext     = 48
	abiISOPacket          = 12
	abiCtrlTransfer       = 24
	abiCtrlLength         = 6
	abiCtrlTimeout        = 8
	abiCtrlData           = 16
	abiSetInterface       = 8
)
