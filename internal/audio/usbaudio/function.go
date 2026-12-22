package usbaudio

// Version is the version of the USB Audio Class a function follows.
type Version int

const (
	// V1 is USB Audio Class 1.0, whose alt settings list their rates.
	V1 Version = 1
	// V2 is USB Audio Class 2.0, whose rates are its clocks'.
	V2 Version = 2
)

// Function is an audio function of a configuration: its AudioControl
// interface, the terminals, units and clocks that interface lists, and
// its streaming interfaces.
type Function struct {
	Version Version
	// Interface is the number of its AudioControl interface, which the
	// control requests of its clocks and units go to.
	Interface int
	Terminals []Terminal
	Features  []Feature
	// Units are its other units, which audio passes through.
	Units []Unit
	// Clocks are its clock sources, selectors and multipliers: V2 only.
	Clocks  []Clock
	Streams []Stream
}

// The subtypes of AudioControl descriptors read here (appendix A of
// Audio 1.0 and 2.0).
const (
	acHeader          = 0x01
	acInputTerminal   = 0x02
	acOutputTerminal  = 0x03
	acFeatureUnit     = 0x06
	acClockSource     = 0x0A
	acClockSelector   = 0x0B
	acClockMultiplier = 0x0C
)

// Terminal is an input or output terminal: where a function's audio
// comes in, as from the host's stream or a microphone, or goes out, as to
// a speaker or the host.
type Terminal struct {
	ID     int
	Output bool
	// Type is wTerminalType: 0x0101 for the host's stream, 0x03xx for
	// speakers and headphones, 0x06xx for connectors (Terminal Types 1.0
	// and 2.0).
	Type uint16
	// Assoc is bAssocTerminal: the terminal paired with it, 0 for none.
	Assoc int
	// Source is an output terminal's bSourceID: the unit or terminal it
	// plays.
	Source int
	// Clock is bCSourceID on V2: the clock entity its rate comes from.
	Clock int
	// Channels is an input terminal's bNrChannels.
	Channels int
	// Controls is bmControls on V2.
	Controls uint16
}

// Feature is a feature unit: the volume, mute and other controls of the
// audio that passes through it.
type Feature struct {
	ID     int
	Source int
	// Controls are its bmaControls: the controls of the master channel,
	// then of each channel. On V1 each bit is a control, bit 0 mute and
	// bit 1 volume; on V2 each takes two bits, 0..1 mute and 2..3 volume,
	// 1 where it can be read and 3 where it can be set too.
	Controls []uint32
}

// ClockKind is the kind of a clock entity of V2.
type ClockKind int

const (
	// ClockSource makes a rate, as the DAC's oscillator does.
	ClockSource ClockKind = iota + 1
	// ClockSelector picks one of its Sources, which a request sets.
	ClockSelector
	// ClockMultiplier makes a rate of its one Source's.
	ClockMultiplier
)

// Clock is a clock entity of V2 (Audio 2.0 4.7.2.1 to 4.7.2.3).
type Clock struct {
	ID   int
	Kind ClockKind
	// Attributes is a source's bmAttributes: its type in bits 1..0,
	// 0 external, 1 internal fixed, 2 internal variable, 3 internal
	// programmable, and bit 2 set where it follows the bus's frames.
	Attributes uint8
	// Controls is bmControls: for a source, the rate's control in bits
	// 1..0 and the validity's in 3..2; for a selector, its own in 1..0;
	// 1 where it can be read, 3 where it can be set too.
	Controls uint8
	// Sources are the clocks a selector picks between, in the order of
	// its pins, or a multiplier's one source.
	Sources []int
	// Terminal is a source's bAssocTerminal.
	Terminal int
}

// SetsRate reports whether c is a source whose rate a request sets.
func (c Clock) SetsRate() bool { return c.Kind == ClockSource && c.Controls&3 == 3 }

// TellsValid reports whether c is a source that tells whether its rate is
// valid, as CLOCK_VALID.
func (c Clock) TellsValid() bool { return c.Kind == ClockSource && c.Controls>>2&3 != 0 }

// Selects reports whether c is a selector whose pin a request sets.
func (c Clock) Selects() bool { return c.Kind == ClockSelector && c.Controls&3 == 3 }

// readControl reads the class-specific descriptors cs of the
// AudioControl interface of f into f, and returns the numbers of the
// interfaces of f: its header's on V1, its association's among assocs on
// V2, nil where they list none.
func (f *Function) readControl(cs [][]byte, assocs []association) []int {
	var members []int
	if f.Version == V2 {
		for _, a := range assocs {
			if a.first == f.Interface && a.class == classAudio {
				members = make([]int, 0, a.count)
				for n := a.first; n < a.first+a.count && n < 256; n++ {
					members = append(members, n)
				}
				break
			}
		}
	}
	for _, d := range cs {
		if len(d) < 4 {
			continue
		}
		switch v1 := f.Version == V1; d[2] {
		case acHeader:
			if v1 && len(d) >= 8 && members == nil {
				n := min(int(d[7]), len(d)-8)
				members = make([]int, n)
				for i := range n {
					members[i] = int(d[8+i])
				}
			}
		case acInputTerminal:
			switch {
			case v1 && len(d) >= 12:
				f.Terminals = append(f.Terminals, Terminal{ID: int(d[3]), Type: le16(d[4:]), Assoc: int(d[6]), Channels: int(d[7])})
			case !v1 && len(d) >= 17:
				f.Terminals = append(f.Terminals, Terminal{ID: int(d[3]), Type: le16(d[4:]), Assoc: int(d[6]), Clock: int(d[7]),
					Channels: int(d[8]), Controls: le16(d[14:])})
			}
		case acOutputTerminal:
			switch {
			case v1 && len(d) >= 9:
				f.Terminals = append(f.Terminals, Terminal{ID: int(d[3]), Output: true, Type: le16(d[4:]), Assoc: int(d[6]), Source: int(d[7])})
			case !v1 && len(d) >= 12:
				f.Terminals = append(f.Terminals, Terminal{ID: int(d[3]), Output: true, Type: le16(d[4:]), Assoc: int(d[6]),
					Source: int(d[7]), Clock: int(d[8]), Controls: le16(d[9:])})
			}
		case acFeatureUnit:
			if u, ok := readFeature(f.Version, d); ok {
				f.Features = append(f.Features, u)
			}
		case acClockSource:
			if !v1 && len(d) >= 8 {
				f.Clocks = append(f.Clocks, Clock{ID: int(d[3]), Kind: ClockSource, Attributes: d[4], Controls: d[5], Terminal: int(d[6])})
			}
		case acClockSelector:
			if !v1 && len(d) >= 7 && len(d) >= 7+int(d[4]) {
				p := int(d[4])
				c := Clock{ID: int(d[3]), Kind: ClockSelector, Controls: d[5+p], Sources: make([]int, p)}
				for i := range p {
					c.Sources[i] = int(d[5+i])
				}
				f.Clocks = append(f.Clocks, c)
			}
		case acClockMultiplier:
			if !v1 && len(d) >= 7 {
				f.Clocks = append(f.Clocks, Clock{ID: int(d[3]), Kind: ClockMultiplier, Controls: d[5], Sources: []int{int(d[4])}})
			}
		default:
			if u, ok := readUnit(f.Version, d); ok {
				f.Units = append(f.Units, u)
			}
		}
	}
	return members
}

// readFeature reads the feature unit of the descriptor d, of version v:
// on V1, bControlSize bytes of controls for each channel, of which it
// keeps the first four; on V2, four bytes each.
func readFeature(v Version, d []byte) (Feature, bool) {
	u := Feature{ID: int(d[3])}
	if len(d) < 6 {
		return u, false
	}
	u.Source = int(d[4])
	at, size := 5, 4
	if v == V1 {
		if len(d) < 7 || d[5] == 0 {
			return u, false
		}
		at, size = 6, int(d[5])
	}
	// The controls end before iFeature, the last byte.
	n := (len(d) - 1 - at) / size
	u.Controls = make([]uint32, n)
	for i := range n {
		p := d[at+i*size:]
		for j := range min(size, 4) {
			u.Controls[i] |= uint32(p[j]) << (8 * j)
		}
	}
	return u, true
}

// Terminal returns the terminal of f whose ID is id.
func (f *Function) Terminal(id int) (Terminal, bool) {
	for _, t := range f.Terminals {
		if t.ID == id {
			return t, true
		}
	}
	return Terminal{}, false
}

// Clock returns the clock entity of f whose ID is id.
func (f *Function) Clock(id int) (Clock, bool) {
	for _, c := range f.Clocks {
		if c.ID == id {
			return c, true
		}
	}
	return Clock{}, false
}

// ClockOf returns the ID of the clock entity a stream's alt setting a
// plays by: the clock of the terminal it links, on V2; 0 for none.
func (f *Function) ClockOf(a Alt) int {
	t, ok := f.Terminal(a.Terminal)
	if !ok {
		return 0
	}
	return t.Clock
}

// Sources returns the clock sources the clock entity id takes its rate
// from: itself for a source, and those of each pin of a selector in the
// order of its pins. Each is listed once, and a loop of entities, which a
// device may describe, ends. A multiplier has none: its rate is its
// source's times a numerator over a denominator, so its source's RANGE
// isn't its own.
func (f *Function) Sources(id int) []int {
	var out []int
	seen := map[int]bool{}
	var walk func(id int)
	walk = func(id int) {
		if seen[id] {
			return
		}
		seen[id] = true
		c, ok := f.Clock(id)
		if !ok {
			return
		}
		switch c.Kind {
		case ClockSource:
			out = append(out, id)
			return
		case ClockMultiplier:
			return
		}
		for _, s := range c.Sources {
			walk(s)
		}
	}
	walk(id)
	return out
}

// Playback returns the streams of f that play to the device.
func (f *Function) Playback() []Stream {
	var out []Stream
	for _, s := range f.Streams {
		if s.Playback() {
			out = append(out, s)
		}
	}
	return out
}
