package usbaudio

import "slices"

// Stream is a streaming interface of a function, with its alt settings
// that carry audio, from the lowest. Its alt setting 0, which carries
// none, is the one the host sets while it doesn't play.
type Stream struct {
	Version   Version
	Interface int
	Alts      []Alt
}

// Playback reports whether s plays to the device: its alt settings send
// to it.
func (s Stream) Playback() bool {
	return len(s.Alts) > 0 && !s.Alts[0].Endpoint.In()
}

// Formats is bmFormats, the formats of type I an alt setting takes, as
// Audio 2.0's Formats document lists them. UAC1's wFormatTag of 1 to 5
// maps to its bit among the first five.
type Formats uint32

const (
	PCM       Formats = 1 << 0
	PCM8      Formats = 1 << 1
	IEEEFloat Formats = 1 << 2
	ALaw      Formats = 1 << 3
	MuLaw     Formats = 1 << 4
	// RawData is TYPE_I_RAW_DATA, which DACs use for native DSD.
	RawData Formats = 1 << 31
)

// Range is a range of rates, in Hz: from Min to Max in steps of Res, or
// Min alone where Res is 0. A clock's RANGE tells its rates so, and a
// UAC1 alt setting's own are read into them.
type Range struct{ Min, Max, Res uint32 }

// Takes reports whether r has rate.
func (r Range) Takes(rate int) bool {
	if rate <= 0 {
		return false
	}
	x := uint64(rate)
	switch {
	case x == uint64(r.Min):
		return true
	case r.Res == 0 || x < uint64(r.Min) || x > uint64(r.Max):
		return false
	}
	return (x-uint64(r.Min))%uint64(r.Res) == 0
}

// Alt is an alt setting of a streaming interface that carries audio:
// its format, its data endpoint, and the endpoint that tells an
// asynchronous one's rate.
type Alt struct {
	// Setting is bAlternateSetting, which the host sets it by.
	Setting int
	// Terminal is bTerminalLink: the terminal of the function it is the
	// stream of, which names its clock on V2.
	Terminal int
	// FormatType is bFormatType: 1 for type I, the PCM and float
	// samples read here.
	FormatType int
	Formats    Formats
	Channels   int
	// Subslot is the bytes of a sample, bSubslotSize (bSubframeSize on
	// V1), from 1 to 4, and Bits the bits of it the sample uses,
	// bBitResolution: the top ones.
	Subslot, Bits int
	// Rates are the rates of a V1 alt setting, as it lists them, one
	// range for each, or a range from its lowest to its highest. A V2 alt
	// setting has none: its clock's RANGE tells them.
	Rates []Range
	// RateControl is set where a V1 alt setting's endpoint takes its rate
	// from a request, SAMPLING_FREQ_CONTROL.
	RateControl bool
	Endpoint    Endpoint
	// Feedback is the endpoint that tells the rate of an asynchronous
	// Endpoint that plays, nil for none: the IN endpoint of the alt
	// setting that bSynchAddress names, or else the one whose Usage is
	// FeedbackUsage, or else one of no usage and no sync, as UAC1 has it.
	Feedback *Endpoint
	// Implicit is set where an asynchronous Endpoint that plays has no
	// Feedback, but another endpoint may tell its rate by the samples in
	// each of its packets: one the function captures by, or an IN one of
	// the same alt setting.
	Implicit bool
}

// unfed reports whether a plays asynchronously with no feedback endpoint.
func (a Alt) unfed() bool {
	return !a.Endpoint.In() && a.Endpoint.Sync() == Async && a.Feedback == nil
}

// tellsRate reports whether e, of a function whose playback is unfed, may
// tell its rate by implicit feedback: an isochronous IN endpoint of that
// usage, or an asynchronous one, as Linux pairs them for the devices it
// knows not to tell the usage.
func (e Endpoint) tellsRate() bool {
	return e.Isochronous() && e.In() && (e.Usage() == ImplicitFeedback || e.Sync() == Async)
}

// markImplicit sets Implicit on the alt settings of f that are unfed,
// where f captures by an endpoint that may tell their rate.
func (f *Function) markImplicit() {
	if !slices.ContainsFunc(f.Streams, func(s Stream) bool {
		return slices.ContainsFunc(s.Alts, func(a Alt) bool { return a.Endpoint.tellsRate() })
	}) {
		return
	}
	for _, s := range f.Streams {
		for i := range s.Alts {
			if s.Alts[i].unfed() {
				s.Alts[i].Implicit = true
			}
		}
	}
}

// The subtypes of AudioStreaming descriptors read here, and of the
// endpoint descriptor of a stream (appendix A of Audio 2.0).
const (
	asGeneral    = 0x01
	asFormatType = 0x02
	epGeneral    = 0x01
)

// readAlt reads the alt setting in of a streaming interface of version
// v: false for one with no isochronous data endpoint, as alt setting 0.
func readAlt(v Version, in *iface) (Alt, bool) {
	data := -1
	for i, e := range in.eps {
		if e.Isochronous() && e.Usage() != FeedbackUsage {
			data = i
			break
		}
	}
	if data < 0 {
		return Alt{}, false
	}
	a := Alt{Setting: in.alt, Endpoint: in.eps[data]}
	for _, d := range in.cs {
		if len(d) < 4 {
			continue
		}
		switch d[2] {
		case asGeneral:
			switch {
			case v == V1 && len(d) >= 7:
				a.Terminal = int(d[3])
				if tag := le16(d[5:]); tag >= 1 && tag <= 5 {
					a.Formats = 1 << (tag - 1)
				}
			case v == V2 && len(d) >= 16:
				a.Terminal, a.FormatType, a.Formats, a.Channels = int(d[3]), int(d[5]), Formats(le32(d[6:])), int(d[10])
			}
		case asFormatType:
			switch {
			case v == V1 && len(d) >= 8:
				if a.FormatType = int(d[3]); a.FormatType == 1 {
					a.Channels, a.Subslot, a.Bits = int(d[4]), int(d[5]), int(d[6])
					a.Rates = listedRates(d)
				}
			case v == V2 && len(d) >= 6 && d[3] == 1:
				a.Subslot, a.Bits = int(d[4]), int(d[5])
			}
		}
	}
	if d := in.csEP[data]; v == V1 && len(d) >= 7 && d[2] == epGeneral {
		a.RateControl = d[3]&1 != 0
	}
	if !a.Endpoint.In() {
		a.Feedback = feedback(in.eps, data)
		a.Implicit = a.unfed() && slices.ContainsFunc(in.eps, func(e Endpoint) bool { return e.Isochronous() && e.In() })
	}
	return a, true
}

// listedRates returns the rates of a V1 format type I descriptor d:
// bSamFreqType of them, three bytes each, as many as d holds, or, for
// none, the range from tLowerSamFreq to tUpperSamFreq.
func listedRates(d []byte) []Range {
	n := int(d[7])
	if n == 0 {
		if len(d) < 14 {
			return nil
		}
		return []Range{{Min: le24(d[8:]), Max: le24(d[11:]), Res: 1}}
	}
	n = min(n, (len(d)-8)/3)
	out := make([]Range, n)
	for i := range n {
		r := le24(d[8+3*i:])
		out[i] = Range{Min: r, Max: r}
	}
	return out
}

// feedback returns the endpoint among eps that tells the rate of the one
// at data: the IN isochronous one bSynchAddress names, with or without
// its bit 7 for IN, as Linux takes it, or else the one whose Usage is
// FeedbackUsage, or else, for an asynchronous one, one of no usage and no
// sync: UAC1 has no usages, and its bSynchAddress may be left 0. It is nil
// for none.
func feedback(eps []Endpoint, data int) *Endpoint {
	synch := eps[data].SynchAddress
	for _, by := range []func(Endpoint) bool{
		func(e Endpoint) bool { return synch != 0 && e.Address == synch|0x80 },
		func(e Endpoint) bool { return e.Usage() == FeedbackUsage },
		func(e Endpoint) bool { return eps[data].Sync() == Async && e.Usage() == Data && e.Sync() == NoSync },
	} {
		for i, e := range eps {
			if i != data && e.Isochronous() && e.In() && by(e) {
				return &e
			}
		}
	}
	return nil
}

// Sample is a format of samples an alt setting takes, as
// internal/audio/output packs them for an Exclusive stream: little-endian,
// integers in the top bits of their bytes, or floats.
type Sample int

const (
	NoSample Sample = iota
	// Int16 is 16 bits in 2 bytes.
	Int16
	// Packed24 is 24 bits in 3 bytes.
	Packed24
	// Int24 is 24 bits in the top of 4 bytes.
	Int24
	// Int32 is 32 bits.
	Int32
	// Float32 is 32-bit floats.
	Float32
)

func (s Sample) String() string {
	switch s {
	case Int16:
		return "16 bits"
	case Packed24:
		return "24 bits in 3 bytes"
	case Int24:
		return "24 bits in 4 bytes"
	case Int32:
		return "32 bits"
	case Float32:
		return "32-bit floats"
	}
	return "no samples"
}

// Sample returns the format of a's samples: NoSample for one not of
// type I, of raw data such as DSD, or of a size that holds none of them.
// A sample of fewer bits than its bytes hold plays in the top ones, so
// one of 20 bits in 3 bytes takes Packed24, and one of 24 bits in 4
// bytes takes Int24.
func (a Alt) Sample() Sample {
	if a.FormatType != 1 || a.Formats&RawData != 0 || a.Bits > 8*a.Subslot {
		return NoSample
	}
	switch {
	case a.Formats&PCM != 0:
		switch {
		case a.Subslot == 2:
			return Int16
		case a.Subslot == 3:
			return Packed24
		case a.Subslot == 4 && a.Bits <= 24 && a.Bits > 0:
			return Int24
		case a.Subslot == 4:
			return Int32
		}
	case a.Formats&IEEEFloat != 0 && a.Subslot == 4 && (a.Bits == 32 || a.Bits == 0):
		return Float32
	}
	return NoSample
}

// FrameBytes returns the bytes of a frame of a: a sample of each channel.
func (a Alt) FrameBytes() int { return a.Channels * a.Subslot }

// Frames returns the frames a packet of a's endpoint holds at speed s.
func (a Alt) Frames(s Speed) int {
	if a.FrameBytes() <= 0 {
		return 0
	}
	return a.Endpoint.Bytes(s) / a.FrameBytes()
}
