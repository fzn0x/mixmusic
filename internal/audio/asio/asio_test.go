//go:build windows && !noasio

// This file is part of MixMusic's asio package, under the GNU General Public
// License, version 3 only (LICENSE).

package asio

import (
	"errors"
	"testing"
	"unsafe"
)

// TestLayouts checks the structures against the sizes the SDK asserts
// (asio.h:1092-1134), and their fields at the offsets of its 4-byte
// packing (asio.h:84-87), on 64-bit Windows and 32-bit.
func TestLayouts(t *testing.T) {
	ptr := unsafe.Sizeof(uintptr(0))
	for _, c := range []struct {
		name      string
		got, want uintptr
	}{
		// ASIOBufferInfo: 24 bytes on 64-bit, 16 on 32-bit (asio.h:1098, 1105).
		{"BufferInfo", unsafe.Sizeof(BufferInfo{}), 8 + 2*ptr},
		{"BufferInfo.ChannelNum", unsafe.Offsetof(BufferInfo{}.ChannelNum), 4},
		{"BufferInfo.Buffers", unsafe.Offsetof(BufferInfo{}.Buffers), 8},
		// ASIOCallbacks: 32 bytes on 64-bit, 16 on 32-bit (asio.h:1096, 1103).
		{"Callbacks", unsafe.Sizeof(Callbacks{}), 4 * ptr},
		{"Callbacks.BufferSwitchTimeInfo", unsafe.Offsetof(Callbacks{}.BufferSwitchTimeInfo), 3 * ptr},
		// ASIOChannelInfo: 52 bytes (asio.h:1111).
		{"ChannelInfo", unsafe.Sizeof(ChannelInfo{}), 52},
		{"ChannelInfo.Type", unsafe.Offsetof(ChannelInfo{}.Type), 16},
		{"ChannelInfo.Name", unsafe.Offsetof(ChannelInfo{}.Name), 20},
		// IASIO's methods follow IUnknown's 3 (iasiodrv.h:27-54).
		{"Vtbl", unsafe.Sizeof(Vtbl{}), 24 * ptr},
		{"Vtbl.Init", unsafe.Offsetof(Vtbl{}.Init), 3 * ptr},
		{"Vtbl.CanSampleRate", unsafe.Offsetof(Vtbl{}.CanSampleRate), 12 * ptr},
		{"Vtbl.CreateBuffers", unsafe.Offsetof(Vtbl{}.CreateBuffers), 19 * ptr},
		{"Vtbl.OutputReady", unsafe.Offsetof(Vtbl{}.OutputReady), 23 * ptr},
	} {
		if c.got != c.want {
			t.Errorf("%s: %d bytes, want %d", c.name, c.got, c.want)
		}
	}
}

func TestErrorsAndTypesName(t *testing.T) {
	var err error = NoClock
	if !errors.Is(err, NoClock) || err.Error() != "asio: the driver has no clock for that rate (ASE_NoClock)" {
		t.Errorf("NoClock = %q", err)
	}
	if got := Error(-5).Error(); got != "asio: error -5" {
		t.Errorf("Error(-5) = %q", got)
	}
	if got := Int32LSB24.String(); got != "Int32LSB24" {
		t.Errorf("Int32LSB24 = %q", got)
	}
	if got := SampleType(99).String(); got != "type 99" {
		t.Errorf("SampleType(99) = %q", got)
	}
}
