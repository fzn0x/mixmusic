//go:build linux && (amd64 || arm64 || arm)

package usbfs

import "unsafe"

// Each line below fails to compile unless the Go type's size or offset
// is the header's, abi64_linux.go's or abi32_linux.go's: a constant index
// other than 0 is outside the array. So building for android or linux on
// arm64, arm or amd64, or go vet for one of them, checks the layout of
// each structure usbfs reads before any of it runs.
var (
	_ = [1]struct{}{}[unsafe.Sizeof(urb{})^abiURB]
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
	_ = [1]struct{}{}[unsafe.Sizeof(ctrlTransfer{})^abiCtrlTransfer]
	_ = [1]struct{}{}[unsafe.Offsetof(ctrlTransfer{}.length)^abiCtrlLength]
	_ = [1]struct{}{}[unsafe.Offsetof(ctrlTransfer{}.timeout)^abiCtrlTimeout]
	_ = [1]struct{}{}[unsafe.Offsetof(ctrlTransfer{}.data)^abiCtrlData]
	_ = [1]struct{}{}[unsafe.Sizeof(setInterface{})^abiSetInterface]
)
