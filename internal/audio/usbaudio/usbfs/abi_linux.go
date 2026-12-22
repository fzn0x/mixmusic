//go:build linux && (amd64 || arm64 || arm)

package usbfs

import "unsafe"

// The offsets that are the same on both ABIs, as no pointer comes before
// them, which gcc gave for x86-64 and for i386.
const (
	abiURBType          = 0
	abiURBEndpoint      = 1
	abiISOLength        = 0
	abiISOActualLength  = 4
	abiISOStatus        = 8
	abiCtrlRequestType  = 0
	abiCtrlRequest      = 1
	abiCtrlValue        = 2
	abiCtrlIndex        = 4
	abiSetInterfaceIntf = 0
	abiSetInterfaceAlt  = 4
)

// Each line below fails to compile unless the Go type's size or offset
// is the header's, abi64_linux.go's or abi32_linux.go's or one above, as
// a constant index other than 0 is outside the array. So building for
// android or linux on arm64, arm or amd64, or go vet for one of them,
// checks every field of each structure usbfs reads before any of it
// runs.
var (
	_ = [1]struct{}{}[unsafe.Sizeof(urb{})^abiURB]
	_ = [1]struct{}{}[unsafe.Offsetof(urb{}.typ)^abiURBType]
	_ = [1]struct{}{}[unsafe.Offsetof(urb{}.endpoint)^abiURBEndpoint]
	_ = [1]struct{}{}[unsafe.Offsetof(urb{}.status)^abiURBStatus]
	_ = [1]struct{}{}[unsafe.Offsetof(urb{}.flags)^abiURBFlags]
	_ = [1]struct{}{}[unsafe.Offsetof(urb{}.buffer)^abiURBBuffer]
	_ = [1]struct{}{}[unsafe.Offsetof(urb{}.bufferLength)^abiURBBufferLength]
	_ = [1]struct{}{}[unsafe.Offsetof(urb{}.actualLength)^abiURBActualLength]
	_ = [1]struct{}{}[unsafe.Offsetof(urb{}.startFrame)^abiURBStartFrame]
	_ = [1]struct{}{}[unsafe.Offsetof(urb{}.numberOfPackets)^abiURBNumberOfPackets]
	_ = [1]struct{}{}[unsafe.Offsetof(urb{}.errorCount)^abiURBErrorCount]
	_ = [1]struct{}{}[unsafe.Offsetof(urb{}.signr)^abiURBSignr]
	_ = [1]struct{}{}[unsafe.Offsetof(urb{}.usercontext)^abiURBUsercontext]
	_ = [1]struct{}{}[unsafe.Sizeof(isoPacket{})^abiISOPacket]
	_ = [1]struct{}{}[unsafe.Offsetof(isoPacket{}.length)^abiISOLength]
	_ = [1]struct{}{}[unsafe.Offsetof(isoPacket{}.actualLength)^abiISOActualLength]
	_ = [1]struct{}{}[unsafe.Offsetof(isoPacket{}.status)^abiISOStatus]
	_ = [1]struct{}{}[unsafe.Sizeof(ctrlTransfer{})^abiCtrlTransfer]
	_ = [1]struct{}{}[unsafe.Offsetof(ctrlTransfer{}.requestType)^abiCtrlRequestType]
	_ = [1]struct{}{}[unsafe.Offsetof(ctrlTransfer{}.request)^abiCtrlRequest]
	_ = [1]struct{}{}[unsafe.Offsetof(ctrlTransfer{}.value)^abiCtrlValue]
	_ = [1]struct{}{}[unsafe.Offsetof(ctrlTransfer{}.index)^abiCtrlIndex]
	_ = [1]struct{}{}[unsafe.Offsetof(ctrlTransfer{}.length)^abiCtrlLength]
	_ = [1]struct{}{}[unsafe.Offsetof(ctrlTransfer{}.timeout)^abiCtrlTimeout]
	_ = [1]struct{}{}[unsafe.Offsetof(ctrlTransfer{}.data)^abiCtrlData]
	_ = [1]struct{}{}[unsafe.Sizeof(setInterface{})^abiSetInterface]
	_ = [1]struct{}{}[unsafe.Offsetof(setInterface{}.iface)^abiSetInterfaceIntf]
	_ = [1]struct{}{}[unsafe.Offsetof(setInterface{}.alt)^abiSetInterfaceAlt]
)
