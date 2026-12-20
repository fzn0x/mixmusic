//go:build windows && !noasio

// This file is part of MixMusic's asio package, under the GNU General Public
// License, version 3 only (LICENSE). It translates definitions of
// Steinberg's ASIO SDK 2.3.5, (c) 2026 Steinberg Media Technologies GmbH,
// from common/asio.h and common/iasiodrv.h, into Go: changed for MixMusic
// on 2026-12-20.

// Package asio holds what a host needs of Steinberg's ASIO SDK 2.3.5 to
// play through an ASIO driver: its types, the formats of samples, the
// errors, the selectors of the messages a driver sends the host, the
// structures they pass, and IASIO, the interface of a driver, whose
// methods driver_windows.go calls. Each definition names the line of
// common/asio.h or common/iasiodrv.h it translates.
//
// Unlike the rest of MixMusic, this package is under the GNU General Public
// License, version 3 only: Steinberg licenses the SDK it derives from under
// its own ASIO License or the GPL, version 3, and MixMusic takes the GPL
// (LICENSE, LICENSE.asiosdk). A program built with it is under the GPL,
// version 3, as a whole. Building with -tags noasio leaves it out.
//
// ASIO is a registered trademark of Steinberg Media Technologies GmbH.
package asio

import (
	"strconv"
	"unsafe"
)

// The SDK packs its structures to 4 bytes (asio.h:84-87). Those here lay out
// as Go lays them out on 64-bit Windows, their pointers at offsets of 8, as
// asio_test.go checks against the SDK's own sizes (asio.h:1092-1134).

// True and False are the values of ASIOBool, an ASIOInt32 (asio.h:101,
// 144-148).
const (
	False = 0
	True  = 1
)

// SampleType is ASIOSampleType, an ASIOInt32 (asio.h:102, 152): the format
// of a channel's samples, as ChannelInfo tells it.
type SampleType int32

// The formats of samples (asio.h:153-186). MSB's are big-endian, LSB's
// little-endian. The Int32 ones of an alignment hold samples of that many
// bits in 32, at the bottom.
const (
	Int16MSB    SampleType = 0  // asio.h:154
	Int24MSB    SampleType = 1  // asio.h:155
	Int32MSB    SampleType = 2  // asio.h:156
	Float32MSB  SampleType = 3  // asio.h:157
	Float64MSB  SampleType = 4  // asio.h:158
	Int32MSB16  SampleType = 8  // asio.h:162
	Int32MSB18  SampleType = 9  // asio.h:163
	Int32MSB20  SampleType = 10 // asio.h:164
	Int32MSB24  SampleType = 11 // asio.h:165
	Int16LSB    SampleType = 16 // asio.h:167
	Int24LSB    SampleType = 17 // asio.h:168, in 3 bytes
	Int32LSB    SampleType = 18 // asio.h:169
	Float32LSB  SampleType = 19 // asio.h:170
	Float64LSB  SampleType = 20 // asio.h:171
	Int32LSB16  SampleType = 24 // asio.h:175
	Int32LSB18  SampleType = 25 // asio.h:176
	Int32LSB20  SampleType = 26 // asio.h:177
	Int32LSB24  SampleType = 27 // asio.h:178
	DSDInt8LSB1 SampleType = 32 // asio.h:181
	DSDInt8MSB1 SampleType = 33 // asio.h:182
	DSDInt8NER8 SampleType = 40 // asio.h:183
)

var typeNames = map[SampleType]string{
	Int16MSB: "Int16MSB", Int24MSB: "Int24MSB", Int32MSB: "Int32MSB", Float32MSB: "Float32MSB",
	Float64MSB: "Float64MSB", Int32MSB16: "Int32MSB16", Int32MSB18: "Int32MSB18", Int32MSB20: "Int32MSB20",
	Int32MSB24: "Int32MSB24", Int16LSB: "Int16LSB", Int24LSB: "Int24LSB", Int32LSB: "Int32LSB",
	Float32LSB: "Float32LSB", Float64LSB: "Float64LSB", Int32LSB16: "Int32LSB16", Int32LSB18: "Int32LSB18",
	Int32LSB20: "Int32LSB20", Int32LSB24: "Int32LSB24", DSDInt8LSB1: "DSDInt8LSB1", DSDInt8MSB1: "DSDInt8MSB1",
	DSDInt8NER8: "DSDInt8NER8",
}

// String names t as the SDK does, without its ASIOST, or by its number.
func (t SampleType) String() string {
	if name, ok := typeNames[t]; ok {
		return name
	}
	return "type " + strconv.Itoa(int(t))
}

// Error is ASIOError, an ASIOInt32 (asio.h:103): what a driver's method
// returns.
type Error int32

// The errors (asio.h:230-240).
const (
	OK               Error = 0          // ASE_OK, asio.h:231: the call succeeded
	Success          Error = 0x3f4847a0 // ASE_SUCCESS, asio.h:232: Future's success
	NotPresent       Error = -1000      // ASE_NotPresent, asio.h:233
	HWMalfunction    Error = -999       // ASE_HWMalfunction, asio.h:234
	InvalidParameter Error = -998       // ASE_InvalidParameter, asio.h:235
	InvalidMode      Error = -997       // ASE_InvalidMode, asio.h:236
	SPNotAdvancing   Error = -996       // ASE_SPNotAdvancing, asio.h:237
	NoClock          Error = -995       // ASE_NoClock, asio.h:238
	NoMemory         Error = -994       // ASE_NoMemory, asio.h:239
)

func (e Error) Error() string {
	switch e {
	case OK, Success:
		return "asio: no error"
	case NotPresent:
		return "asio: the driver has no input or output there (ASE_NotPresent)"
	case HWMalfunction:
		return "asio: the hardware doesn't work (ASE_HWMalfunction)"
	case InvalidParameter:
		return "asio: the driver refused what it was given (ASE_InvalidParameter)"
	case InvalidMode:
		return "asio: the hardware is in a mode that doesn't allow it (ASE_InvalidMode)"
	case SPNotAdvancing:
		return "asio: the hardware isn't running (ASE_SPNotAdvancing)"
	case NoClock:
		return "asio: the driver has no clock for that rate (ASE_NoClock)"
	case NoMemory:
		return "asio: the driver is out of memory (ASE_NoMemory)"
	}
	return "asio: error " + strconv.Itoa(int(e))
}

// The selectors of the messages a driver sends the host through
// Callbacks.Message (asio.h:446-486), those a host answers.
const (
	SelectorSupported = 1  // kAsioSelectorSupported, asio.h:448: is the selector in value answered?
	EngineVersion     = 2  // kAsioEngineVersion, asio.h:450: the host's ASIO, 2 or higher
	ResetRequest      = 3  // kAsioResetRequest, asio.h:452: close the driver, and open it again
	BufferSizeChange  = 4  // kAsioBufferSizeChange, asio.h:462
	ResyncRequest     = 5  // kAsioResyncRequest, asio.h:466
	LatenciesChanged  = 6  // kAsioLatenciesChanged, asio.h:471: ask for the latencies again
	SupportsTimeInfo  = 7  // kAsioSupportsTimeInfo, asio.h:473: call BufferSwitchTimeInfo?
	SupportsTimeCode  = 8  // kAsioSupportsTimeCode, asio.h:476
	Overload          = 15 // kAsioOverload, asio.h:483: the driver missed a buffer
)

// The lengths of the strings a driver writes, with their terminating 0.
const (
	DriverNameLength   = 32  // kASIODriverNameLength, asio.h:496
	ErrorMessageLength = 124 // kASIOErrorMessageLength, asio.h:497
	ChannelNameLength  = 32  // kASIOChannelInfoNameLength, asio.h:789
)

// ChannelInfo is ASIOChannelInfo (asio.h:792-800): the host sets Channel and
// IsInput, the driver the rest.
type ChannelInfo struct {
	Channel      int32
	IsInput      int32 // an ASIOBool
	IsActive     int32 // an ASIOBool: set while the channel has buffers
	ChannelGroup int32
	Type         SampleType
	Name         [ChannelNameLength]byte
}

// BufferInfo is ASIOBufferInfo (asio.h:841-846): the host sets IsInput and
// ChannelNum, and the driver, in CreateBuffers, Buffers, the two halves of
// the channel's buffer.
type BufferInfo struct {
	IsInput    int32 // an ASIOBool
	ChannelNum int32
	Buffers    [2]unsafe.Pointer
}

// Callbacks is ASIOCallbacks (asio.h:410-443): the host's functions a
// driver calls, as from syscall.NewCallback.
type Callbacks struct {
	// BufferSwitch is void (ASIOInt32 doubleBufferIndex, ASIOBool
	// directProcess) (asio.h:412): fill the half of the index.
	BufferSwitch uintptr
	// SampleRateDidChange is void (ASIOSampleRate sRate) (asio.h:429): the
	// rate changed, to sRate, a double, 0 when unknown.
	SampleRateDidChange uintptr
	// Message is ASIOInt32 (ASIOInt32 selector, ASIOInt32 value, void*
	// message, double* opt) (asio.h:434), of the selectors above.
	Message uintptr
	// BufferSwitchTimeInfo is ASIOTime* (ASIOTime* params, ASIOInt32
	// doubleBufferIndex, ASIOBool directProcess) (asio.h:438), which a
	// driver calls in BufferSwitch's place once the host answered
	// SupportsTimeInfo.
	BufferSwitchTimeInfo uintptr
}

// TimeSize is the size of the ASIOTime (asio.h:289-294) a driver passes
// BufferSwitchTimeInfo, packed to 4 bytes (asio.h:1124): a host that reads
// none of it needs only its size.
const TimeSize = 148

// Vtbl is the table of IASIO's methods (iasiodrv.h:27-54), after
// IUnknown's, in order.
type Vtbl struct {
	QueryInterface, AddRef, Release uintptr

	Init              uintptr // ASIOBool init(void* sysHandle), iasiodrv.h:29
	GetDriverName     uintptr // void getDriverName(char* name), iasiodrv.h:31
	GetDriverVersion  uintptr // ASIOInt32 getDriverVersion(), iasiodrv.h:32
	GetErrorMessage   uintptr // void getErrorMessage(char* string), iasiodrv.h:34
	Start             uintptr // ASIOError start(), iasiodrv.h:35
	Stop              uintptr // ASIOError stop(), iasiodrv.h:36
	GetChannels       uintptr // ASIOError getChannels(ASIOInt32* in, ASIOInt32* out), iasiodrv.h:37
	GetLatencies      uintptr // ASIOError getLatencies(ASIOInt32* in, ASIOInt32* out), iasiodrv.h:38
	GetBufferSize     uintptr // ASIOError getBufferSize(min, max, preferred, granularity *ASIOInt32), iasiodrv.h:39
	CanSampleRate     uintptr // ASIOError canSampleRate(ASIOSampleRate), iasiodrv.h:41
	GetSampleRate     uintptr // ASIOError getSampleRate(ASIOSampleRate*), iasiodrv.h:42
	SetSampleRate     uintptr // ASIOError setSampleRate(ASIOSampleRate), iasiodrv.h:43
	GetClockSources   uintptr // ASIOError getClockSources(ASIOClockSource*, ASIOInt32*), iasiodrv.h:44
	SetClockSource    uintptr // ASIOError setClockSource(ASIOInt32), iasiodrv.h:45
	GetSamplePosition uintptr // ASIOError getSamplePosition(ASIOSamples*, ASIOTimeStamp*), iasiodrv.h:46
	GetChannelInfo    uintptr // ASIOError getChannelInfo(ASIOChannelInfo*), iasiodrv.h:47
	CreateBuffers     uintptr // ASIOError createBuffers(ASIOBufferInfo*, ASIOInt32 n, ASIOInt32 size, ASIOCallbacks*), iasiodrv.h:48
	DisposeBuffers    uintptr // ASIOError disposeBuffers(), iasiodrv.h:50
	ControlPanel      uintptr // ASIOError controlPanel(), iasiodrv.h:51
	Future            uintptr // ASIOError future(ASIOInt32 selector, void* opt), iasiodrv.h:52
	OutputReady       uintptr // ASIOError outputReady(), iasiodrv.h:53
}

// Driver is an IASIO (iasiodrv.h:27), a COM object whose first word is its
// table of methods.
type Driver struct{ Vtbl *Vtbl }
