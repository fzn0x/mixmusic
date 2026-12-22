package usbaudio

import (
	"fmt"
	"slices"
)

// Device is a USB device, as its descriptors tell it.
type Device struct {
	// USB is bcdUSB: the version of USB it follows, 0x0200 for 2.0.
	USB uint16
	// Vendor and Product are idVendor and idProduct.
	Vendor, Product uint16
	// Configs are its configurations, in the order of its descriptors.
	Configs []Config
}

// Config is a configuration of a device, with its audio functions.
type Config struct {
	// Value is bConfigurationValue, which the host sets it by.
	Value int
	// Functions are its audio functions, one for each AudioControl
	// interface of USB Audio Class 1 or 2, in the order of their
	// interfaces.
	Functions []Function
	// Class3 is true where it has an audio function of USB Audio Class 3,
	// which isn't read here. Linux may set a DAC that has one to it,
	// though another configuration of the DAC's is of Class 2.
	Class3 bool
}

// Parse reads the descriptors of a device, as usbfs gives them and
// Android's UsbDeviceConnection.getRawDescriptors returns them: the device
// descriptor, then each configuration's, wTotalLength bytes each. b may
// also start at a configuration's. It returns an error wrapping
// ErrMalformed where no configuration descriptor starts, or for a
// wTotalLength under 9 or past the end of b. Inside a configuration, a
// descriptor of a bLength under 2 or past its end ends it, as Linux has
// it, and what comes before it is read. It leaves out what it doesn't
// read, as a class-specific descriptor too short for its fields, or a
// format it doesn't know.
func Parse(b []byte) (*Device, error) {
	d := &Device{}
	if len(b) >= 2 && b[1] == typeDevice {
		n := int(b[0])
		if n < 18 || n > len(b) {
			return nil, fmt.Errorf("%w: a device descriptor of %d bytes, of %d", ErrMalformed, n, len(b))
		}
		d.USB, d.Vendor, d.Product = le16(b[2:]), le16(b[8:]), le16(b[10:])
		b = b[n:]
	}
	for len(b) > 0 {
		if len(b) < 9 || b[1] != typeConfig {
			return nil, fmt.Errorf("%w: no configuration descriptor where one starts", ErrMalformed)
		}
		total := int(le16(b[2:]))
		if total < 9 || total > len(b) {
			return nil, fmt.Errorf("%w: a configuration of %d bytes, of %d", ErrMalformed, total, len(b))
		}
		c, err := ParseConfig(b[:total])
		if err != nil {
			return nil, err
		}
		d.Configs = append(d.Configs, c)
		b = b[total:]
	}
	if len(d.Configs) == 0 {
		return nil, fmt.Errorf("%w: no configuration", ErrMalformed)
	}
	return d, nil
}

// iface is an alt setting of an interface, as the descriptors of a
// configuration list it.
type iface struct {
	num, alt, class, subclass, protocol int
	// cs are its class-specific descriptors.
	cs [][]byte
	// eps are its endpoints, and csEP the class-specific descriptor of
	// each, nil for none.
	eps  []Endpoint
	csEP [][]byte
}

// association is an interface association: the interfaces of a function.
type association struct{ first, count, class int }

// The class of audio interfaces and its subclasses, and the protocols of
// the versions of the class (appendix A of Audio 2.0 and 3.0).
const (
	classAudio        = 0x01
	subclassControl   = 0x01
	subclassStreaming = 0x02
	protocolV1        = 0x00
	protocolV2        = 0x20
	protocolV3        = 0x30
)

// version returns the version of the class that the audio interface in
// follows, 0 for V3, which isn't read here. Some devices of V1 have another
// protocol than protocolV1, as QEMU's virtual DAC, which has 0x04 in the
// version Android's emulator is made from. Linux takes each it doesn't know
// for V1, and so does this.
func (in *iface) version() Version {
	switch in.protocol {
	case protocolV2:
		return V2
	case protocolV3:
		return 0
	}
	return V1
}

// v1Header reports whether the AudioControl interface in has the header of
// V1, bcdADC 1.00: what tells one of V1 with a protocol of its own from one
// of a later version, or of no version at all.
func (in *iface) v1Header() bool {
	return slices.ContainsFunc(in.cs, func(d []byte) bool {
		return len(d) >= 8 && d[2] == acHeader && le16(d[3:]) == 0x0100
	})
}

// ParseConfig reads the descriptors of a configuration, wTotalLength
// bytes, as Parse does: an error wrapping ErrMalformed only where b
// doesn't start with a configuration descriptor.
func ParseConfig(b []byte) (Config, error) {
	ds := split(b)
	if len(ds) == 0 || ds[0][1] != typeConfig || len(ds[0]) < 9 {
		return Config{}, fmt.Errorf("%w: no configuration descriptor", ErrMalformed)
	}
	c := Config{Value: int(ds[0][5])}
	var ifaces []*iface
	var assocs []association
	var cur *iface
	for _, d := range ds[1:] {
		switch d[1] {
		case typeAssociation:
			if len(d) >= 8 {
				assocs = append(assocs, association{first: int(d[2]), count: int(d[3]), class: int(d[4])})
			}
		case typeInterface:
			cur = nil
			if len(d) >= 9 {
				cur = &iface{num: int(d[2]), alt: int(d[3]), class: int(d[5]), subclass: int(d[6]), protocol: int(d[7])}
				ifaces = append(ifaces, cur)
			}
		case typeCSInterface:
			if cur != nil {
				cur.cs = append(cur.cs, d)
			}
		case typeEndpoint:
			if cur != nil && len(d) >= 7 {
				cur.eps = append(cur.eps, endpoint(d))
				cur.csEP = append(cur.csEP, nil)
			}
		case typeCSEndpoint:
			if cur != nil && len(cur.eps) > 0 && cur.csEP[len(cur.eps)-1] == nil {
				cur.csEP[len(cur.eps)-1] = d
			}
		}
	}
	claimed := map[int]bool{}
	for _, in := range ifaces {
		if in.class != classAudio || in.subclass != subclassControl || claimed[in.num] {
			continue
		}
		v := in.version()
		c.Class3 = c.Class3 || v == 0
		if v == 0 || v == V1 && in.protocol != protocolV1 && !in.v1Header() {
			continue
		}
		claimed[in.num] = true
		f := Function{Version: v, Interface: in.num}
		members := f.readControl(in.cs, assocs)
		f.Streams = streams(v, ifaces, members, claimed)
		f.markImplicit()
		c.Functions = append(c.Functions, f)
	}
	return c, nil
}

// streams returns the streaming interfaces of a function of version v
// among ifaces that no other function claimed: those of members, or,
// where it lists none, all of v. It marks them claimed.
func streams(v Version, ifaces []*iface, members []int, claimed map[int]bool) []Stream {
	streaming := func(in *iface) bool {
		return in.class == classAudio && in.subclass == subclassStreaming && in.version() == v
	}
	mine := map[int]bool{}
	for _, in := range ifaces {
		if streaming(in) && !claimed[in.num] && (members == nil || slices.Contains(members, in.num)) {
			mine[in.num] = true
		}
	}
	for n := range mine {
		claimed[n] = true
	}
	var out []Stream
	for _, in := range ifaces {
		if !streaming(in) || !mine[in.num] {
			continue
		}
		i := slices.IndexFunc(out, func(s Stream) bool { return s.Interface == in.num })
		if i < 0 {
			out = append(out, Stream{Version: v, Interface: in.num})
			i = len(out) - 1
		}
		if a, ok := readAlt(v, in); ok {
			out[i].Alts = append(out[i].Alts, a)
		}
	}
	return out
}
