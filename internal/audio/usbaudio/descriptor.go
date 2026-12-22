package usbaudio

import "errors"

// ErrMalformed is why descriptors, or a device's answer to a request,
// don't parse: their lengths don't add up.
var ErrMalformed = errors.New("usbaudio: malformed descriptors")

// The types of the descriptors read here (USB 2.0 table 9-5; the
// Interface Association Descriptor ECN for the association's; and the
// Audio Class's appendix A for the class-specific ones).
const (
	typeDevice      = 0x01
	typeConfig      = 0x02
	typeInterface   = 0x04
	typeEndpoint    = 0x05
	typeAssociation = 0x0B
	typeCSInterface = 0x24
	typeCSEndpoint  = 0x25
)

// split returns the descriptors of b in turn, each as long as its
// bLength says, up to the first one shorter than its own two bytes of
// length and type, or longer than what is left of b, which ends them.
// Linux's usb_parse_configuration ends a configuration there too, so a
// device whose wTotalLength counts junk at its end still plays; and usbfs
// still hands the host all wTotalLength bytes, the junk with them. The
// descriptors are parts of b, not copies.
func split(b []byte) [][]byte {
	var out [][]byte
	for at := 0; at < len(b); {
		n := int(b[at])
		if n < 2 || n > len(b)-at {
			break
		}
		out = append(out, b[at:at+n])
		at += n
	}
	return out
}

func le16(b []byte) uint16 { return uint16(b[0]) | uint16(b[1])<<8 }

func le24(b []byte) uint32 { return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 }

func le32(b []byte) uint32 {
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
}

// Speed is the speed of the bus a device runs at, which the descriptors
// don't tell: usbfs does. Its values are Linux's enum usb_device_speed
// (include/uapi/linux/usb/ch9.h), which usbfs's USBDEVFS_GET_SPEED
// answers, so a speed usbfs reads converts as it is.
type Speed int

const (
	// FullSpeed has a frame each millisecond, as USB 1.1 had.
	FullSpeed Speed = 2
	// HighSpeed has a microframe each 125 µs, eight a millisecond.
	HighSpeed Speed = 3
)

// Frames returns the (micro)frames of s in a second: 1,000 at full speed,
// 8,000 at high speed.
func (s Speed) Frames() int {
	if s == HighSpeed {
		return 8000
	}
	return 1000
}

// Sync is how an isochronous endpoint keeps its rate (USB 2.0 table
// 9-13, bits 3..2 of bmAttributes).
type Sync int

const (
	// NoSync is an endpoint that tells none.
	NoSync Sync = 0
	// Async is a DAC that keeps its own clock and tells the host how many
	// frames it takes: on a feedback endpoint, by implicit feedback, or not
	// at all, as Alt.Feedback and Alt.Implicit tell.
	Async Sync = 1
	// Adaptive is a DAC that follows the rate the host sends at.
	Adaptive Sync = 2
	// Synchronous is a DAC whose clock follows the bus's frames.
	Synchronous Sync = 3
)

// Usage is what an isochronous endpoint carries (USB 2.0 table 9-13,
// bits 5..4 of bmAttributes).
type Usage int

const (
	// Data is samples.
	Data Usage = 0
	// FeedbackUsage is the rate an asynchronous DAC asks for.
	FeedbackUsage Usage = 1
	// ImplicitFeedback is samples, whose number in each packet is the
	// rate of another endpoint.
	ImplicitFeedback Usage = 2
)

// Endpoint is an endpoint of an alt setting, as its descriptor tells it
// (USB 2.0 table 9-13, and Audio 1.0's for Refresh and SynchAddress).
type Endpoint struct {
	// Address is bEndpointAddress: the number, with bit 7 set for IN.
	Address uint8
	// Attributes is bmAttributes: the transfer type, Sync and Usage.
	Attributes uint8
	// MaxPacket is wMaxPacketSize as it is: the bytes of a packet in
	// bits 10..0, and, at high speed, the packets of a microframe beyond
	// the first in bits 12..11.
	MaxPacket uint16
	// Interval is bInterval: a packet each 2^(Interval-1) (micro)frames.
	Interval int
	// Refresh is a UAC1 feedback endpoint's bRefresh: it tells the rate
	// each 2^Refresh milliseconds.
	Refresh int
	// SynchAddress is a UAC1 data endpoint's bSynchAddress: the address
	// of the endpoint that tells its rate, 0 for none.
	SynchAddress uint8
}

// endpoint returns the endpoint of the descriptor d, of 7 bytes at least.
func endpoint(d []byte) Endpoint {
	e := Endpoint{Address: d[2], Attributes: d[3], MaxPacket: le16(d[4:]), Interval: int(d[6])}
	if len(d) >= 9 {
		e.Refresh, e.SynchAddress = int(d[7]), d[8]
	}
	return e
}

// In reports whether e sends to the host.
func (e Endpoint) In() bool { return e.Address&0x80 != 0 }

// Isochronous reports whether e is an isochronous endpoint.
func (e Endpoint) Isochronous() bool { return e.Attributes&3 == 1 }

// Sync returns how e keeps its rate.
func (e Endpoint) Sync() Sync { return Sync(e.Attributes >> 2 & 3) }

// Usage returns what e carries.
func (e Endpoint) Usage() Usage { return Usage(e.Attributes >> 4 & 3) }

// Bytes returns the bytes e takes in each packet period at speed s: a
// packet's, times the packets of a microframe at high speed.
func (e Endpoint) Bytes(s Speed) int {
	n := int(e.MaxPacket & 0x7ff)
	if s == HighSpeed {
		n *= 1 + int(e.MaxPacket>>11&3)
	}
	return n
}

// Period returns the (micro)frames between e's packets: 2^(Interval-1),
// with Interval taken from 1 to 16, as USB 2.0 has it for isochronous
// endpoints.
func (e Endpoint) Period() int {
	return 1 << (min(max(e.Interval, 1), 16) - 1)
}
