//go:build windows && !noasio

// This file is part of MixMusic's asio package, under the GNU General Public
// License, version 3 only (LICENSE).

package asio

import (
	"errors"
	"reflect"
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

// TestSDKNumbers checks the definitions against the numbers of the SDK,
// written out here apart from them, so that a slot or a constant typed
// wrong fails, which the fake driver of the output's tests, built of the
// same definitions, wouldn't catch.
func TestSDKNumbers(t *testing.T) {
	// IASIO's methods, after IUnknown's, in iasiodrv.h's order (lines 29-53).
	slots := []string{"QueryInterface", "AddRef", "Release",
		"Init", "GetDriverName", "GetDriverVersion", "GetErrorMessage", "Start", "Stop", "GetChannels",
		"GetLatencies", "GetBufferSize", "CanSampleRate", "GetSampleRate", "SetSampleRate", "GetClockSources",
		"SetClockSource", "GetSamplePosition", "GetChannelInfo", "CreateBuffers", "DisposeBuffers",
		"ControlPanel", "Future", "OutputReady"}
	ptr := unsafe.Sizeof(uintptr(0))
	vtbl := make([]field, len(slots))
	for i, name := range slots {
		vtbl[i] = field{name, uintptr(i) * ptr}
	}
	checkFields(t, reflect.TypeFor[Vtbl](), vtbl)
	// The structures' fields, in asio.h's order, at the offsets of its
	// 4-byte packing.
	checkFields(t, reflect.TypeFor[Callbacks](), []field{ // asio.h:410-443
		{"BufferSwitch", 0}, {"SampleRateDidChange", ptr}, {"Message", 2 * ptr}, {"BufferSwitchTimeInfo", 3 * ptr},
	})
	checkFields(t, reflect.TypeFor[ChannelInfo](), []field{ // asio.h:792-800
		{"Channel", 0}, {"IsInput", 4}, {"IsActive", 8}, {"ChannelGroup", 12}, {"Type", 16}, {"Name", 20},
	})
	checkFields(t, reflect.TypeFor[BufferInfo](), []field{ // asio.h:841-846
		{"IsInput", 0}, {"ChannelNum", 4}, {"Buffers", 8},
	})
	// The selectors of asioMessage (asio.h:448-483).
	for _, c := range []struct {
		name      string
		got, want int
	}{
		{"SelectorSupported", SelectorSupported, 1},
		{"EngineVersion", EngineVersion, 2},
		{"ResetRequest", ResetRequest, 3},
		{"BufferSizeChange", BufferSizeChange, 4},
		{"ResyncRequest", ResyncRequest, 5},
		{"LatenciesChanged", LatenciesChanged, 6},
		{"SupportsTimeInfo", SupportsTimeInfo, 7},
		{"SupportsTimeCode", SupportsTimeCode, 8},
		{"Overload", Overload, 15},
		{"False", False, 0},
		{"True", True, 1},
		{"DriverNameLength", DriverNameLength, 32},
		{"ErrorMessageLength", ErrorMessageLength, 124},
		{"ChannelNameLength", ChannelNameLength, 32},
		{"TimeSize", TimeSize, 148},
	} {
		if c.got != c.want {
			t.Errorf("%s = %d, want %d", c.name, c.got, c.want)
		}
	}
	// The sample types (asio.h:154-183).
	types := map[SampleType]int32{
		Int16MSB: 0, Int24MSB: 1, Int32MSB: 2, Float32MSB: 3, Float64MSB: 4,
		Int32MSB16: 8, Int32MSB18: 9, Int32MSB20: 10, Int32MSB24: 11,
		Int16LSB: 16, Int24LSB: 17, Int32LSB: 18, Float32LSB: 19, Float64LSB: 20,
		Int32LSB16: 24, Int32LSB18: 25, Int32LSB20: 26, Int32LSB24: 27,
		DSDInt8LSB1: 32, DSDInt8MSB1: 33, DSDInt8NER8: 40,
	}
	if len(types) != 21 {
		t.Errorf("%d sample types, want 21", len(types))
	}
	for typ, want := range types {
		if int32(typ) != want {
			t.Errorf("%v = %d, want %d", typ, int32(typ), want)
		}
	}
	// The errors (asio.h:231-239).
	for _, c := range []struct {
		got  Error
		want int32
	}{
		{OK, 0}, {Success, 0x3f4847a0}, {NotPresent, -1000}, {HWMalfunction, -999}, {InvalidParameter, -998},
		{InvalidMode, -997}, {SPNotAdvancing, -996}, {NoClock, -995}, {NoMemory, -994},
	} {
		if int32(c.got) != c.want {
			t.Errorf("%v = %d, want %d", c.got, int32(c.got), c.want)
		}
	}
}

// field is a field of a structure, by its name, at its offset.
type field struct {
	name   string
	offset uintptr
}

// checkFields checks typ has the fields want, in order.
func checkFields(t *testing.T, typ reflect.Type, want []field) {
	t.Helper()
	if typ.NumField() != len(want) {
		t.Errorf("%s has %d fields, want %d", typ.Name(), typ.NumField(), len(want))
		return
	}
	for i, w := range want {
		if f := typ.Field(i); f.Name != w.name || f.Offset != w.offset {
			t.Errorf("%s's field %d is %s at %d, want %s at %d", typ.Name(), i, f.Name, f.Offset, w.name, w.offset)
		}
	}
}
