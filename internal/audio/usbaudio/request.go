package usbaudio

import "fmt"

// Setup is the setup packet of a control request (USB 2.0 9.3): what a
// usbfs control transfer sends before its data.
type Setup struct {
	// RequestType is bmRequestType: the direction in bit 7, set for
	// device to host, the class in bits 6..5, and whether the request
	// goes to an interface (1) or an endpoint (2) in bits 4..0.
	RequestType uint8
	Request     uint8
	Value       uint16
	Index       uint16
	// Length is wLength: the bytes of data sent or asked for.
	Length uint16
}

// Bytes returns s as it goes on the bus: its fields in turn,
// little-endian.
func (s Setup) Bytes() [8]byte {
	return [8]byte{s.RequestType, s.Request, byte(s.Value), byte(s.Value >> 8),
		byte(s.Index), byte(s.Index >> 8), byte(s.Length), byte(s.Length >> 8)}
}

// The request types of the class's requests: to an interface or an
// endpoint, from the host or to it.
const (
	setToInterface   = 0x21
	getFromInterface = 0xA1
	setToEndpoint    = 0x22
	getFromEndpoint  = 0xA2
)

// The requests and controls read here: V2's CUR and RANGE, and the
// controls of a clock source and a selector; V1's SET_CUR and GET_CUR,
// and the rate control of an endpoint (appendix A of Audio 2.0 and 1.0).
const (
	requestCur        = 0x01
	requestRange      = 0x02
	samFreqControl    = 0x01
	clockValidControl = 0x02
	selectorControl   = 0x01

	requestSetCur       = 0x01
	requestGetCur       = 0x81
	samplingFreqControl = 0x01
)

// entity returns the wIndex of a request to the entity id of the
// AudioControl interface iface.
func entity(iface, id int) uint16 { return uint16(uint8(id))<<8 | uint16(uint8(iface)) }

// le32Bytes returns v in four bytes, little-endian.
func le32Bytes(v uint32) []byte { return []byte{byte(v), byte(v >> 8), byte(v >> 16), byte(v >> 24)} }

// SetClockRate returns the request that sets the rate of the V2 clock
// source clock of the AudioControl interface iface to rate, in Hz, and
// its data. A host reads ClockValid after it, and the rate back.
func SetClockRate(iface, clock, rate int) (Setup, []byte) {
	return Setup{setToInterface, requestCur, samFreqControl << 8, entity(iface, clock), 4}, le32Bytes(uint32(rate))
}

// ClockRate returns the request that reads the rate of a V2 clock source,
// four bytes, which ParseRate reads.
func ClockRate(iface, clock int) Setup {
	return Setup{getFromInterface, requestCur, samFreqControl << 8, entity(iface, clock), 4}
}

// ClockRanges returns the request that reads the rates a V2 clock source
// takes, length bytes of them, at most maxControl: 2 first, which
// RangesLength reads the whole length from, then that, which ParseRanges
// reads.
func ClockRanges(iface, clock, length int) Setup {
	return Setup{getFromInterface, requestRange, samFreqControl << 8, entity(iface, clock), uint16(min(max(length, 0), maxControl))}
}

// ClockValid returns the request that reads whether a V2 clock source's
// rate is valid, one byte, which ParseValid reads.
func ClockValid(iface, clock int) Setup {
	return Setup{getFromInterface, requestCur, clockValidControl << 8, entity(iface, clock), 1}
}

// SelectorPin returns the request that reads the pin a V2 clock selector
// picks, one byte, from 1 for the first of its Sources.
func SelectorPin(iface, selector int) Setup {
	return Setup{getFromInterface, requestCur, selectorControl << 8, entity(iface, selector), 1}
}

// SetSelectorPin returns the request that sets the pin a V2 clock
// selector picks, from 1, and its data.
func SetSelectorPin(iface, selector, pin int) (Setup, []byte) {
	return Setup{setToInterface, requestCur, selectorControl << 8, entity(iface, selector), 1}, []byte{byte(pin)}
}

// SetEndpointRate returns the request that sets the rate of the V1
// endpoint at address, in Hz, three bytes, and its data: for an alt
// setting whose RateControl is set.
func SetEndpointRate(address uint8, rate int) (Setup, []byte) {
	return Setup{setToEndpoint, requestSetCur, samplingFreqControl << 8, uint16(address), 3},
		[]byte{byte(rate), byte(rate >> 8), byte(rate >> 16)}
}

// EndpointRate returns the request that reads the rate of a V1 endpoint,
// three bytes, which ParseRate reads.
func EndpointRate(address uint8) Setup {
	return Setup{getFromEndpoint, requestGetCur, samplingFreqControl << 8, uint16(address), 3}
}

// ParseRate returns the rate a device answered ClockRate or EndpointRate
// with: four bytes, or three on V1, little-endian.
func ParseRate(b []byte) (int, error) {
	switch len(b) {
	case 3:
		return int(le24(b)), nil
	case 4:
		if v := le32(b); v <= 1<<31-1 {
			return int(v), nil
		}
	}
	return 0, fmt.Errorf("%w: a rate of % x", ErrMalformed, b)
}

// ParseValid returns whether a device answered ClockValid with a valid
// clock: a byte not 0.
func ParseValid(b []byte) (bool, error) {
	if len(b) != 1 {
		return false, fmt.Errorf("%w: a clock's validity of % x", ErrMalformed, b)
	}
	return b[0] != 0, nil
}

// maxControl is the longest control transfer usbfs makes: Linux's
// drivers/usb/core/devio.c refuses a wLength above the kernel's page
// size, which is 4,096 bytes on Android's kernels or more.
const maxControl = 4096

// maxRanges is the most subranges an answer to RANGE of at most
// maxControl bytes holds: two bytes of their number, then twelve each,
// 341, where a DAC lists a handful.
const maxRanges = (maxControl - 2) / 12

// RangesLength returns the length of the whole answer to RANGE whose
// first two bytes are b, wNumSubRanges: two bytes, then twelve for each
// subrange, at most maxControl bytes.
func RangesLength(b []byte) (int, error) {
	if len(b) < 2 {
		return 0, fmt.Errorf("%w: a RANGE of %d bytes", ErrMalformed, len(b))
	}
	return 2 + 12*min(int(le16(b)), maxRanges), nil
}

// ParseRanges returns the rates a V2 clock source answered RANGE with,
// as a device sends them (Audio 2.0 5.2.3.3): wNumSubRanges, then for
// each its least rate, its most, and the step between its rates, four
// bytes each. It returns an error wrapping ErrMalformed for an answer
// shorter than its subranges, which ClockRanges asks for again with
// RangesLength's length.
func ParseRanges(b []byte) ([]Range, error) {
	n, err := RangesLength(b)
	if err != nil {
		return nil, err
	}
	if len(b) < n {
		return nil, fmt.Errorf("%w: a RANGE of %d bytes, of %d", ErrMalformed, len(b), n)
	}
	out := make([]Range, (n-2)/12)
	for i := range out {
		p := b[2+12*i:]
		out[i] = Range{Min: le32(p), Max: le32(p[4:]), Res: le32(p[8:])}
	}
	return out, nil
}
