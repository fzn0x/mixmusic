package usbaudio

import (
	"errors"
	"reflect"
	"slices"
	"testing"
)

// parsed returns the device of the fixture name, parsed.
func parsed(t testing.TB, name string) *Device {
	t.Helper()
	d, err := Parse(fixture(t, name))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return d
}

// playback returns the only stream of d's first configuration's first
// function that plays, with that function.
func playback(t testing.TB, d *Device) (Function, Stream) {
	t.Helper()
	f := d.Configs[0].Functions[0]
	ps := f.Playback()
	if len(ps) != 1 {
		t.Fatalf("%d streams that play; want 1", len(ps))
	}
	return f, ps[0]
}

// samples returns the Sample of each of alts.
func samples(alts []Alt) []Sample {
	var out []Sample
	for _, a := range alts {
		out = append(out, a.Sample())
	}
	return out
}

func TestParseKhadas(t *testing.T) {
	d := parsed(t, "khadas-tone2-pro.txt")
	if d.USB != 0x0200 || d.Vendor != 0x3353 || d.Product != 0xa002 || len(d.Configs) != 2 {
		t.Fatalf("device = %04x %04x:%04x, %d configurations", d.USB, d.Vendor, d.Product, len(d.Configs))
	}
	for _, c := range d.Configs {
		if len(c.Functions) != 1 {
			t.Fatalf("configuration %d: %d functions", c.Value, len(c.Functions))
		}
	}
	f, s := playback(t, d)
	if f.Version != V2 || f.Interface != 0 || s.Interface != 1 || s.Version != V2 {
		t.Fatalf("function V%d on %d, stream on %d", f.Version, f.Interface, s.Interface)
	}
	// Its stream's terminal takes its rate from selector 40, of the one
	// source 41, which a request sets and which tells whether it's valid.
	clock := f.ClockOf(s.Alts[0])
	sel, ok := f.Clock(clock)
	if clock != 40 || !ok || sel.Kind != ClockSelector || !sel.Selects() || !slices.Equal(sel.Sources, []int{41}) {
		t.Errorf("clock of the stream = %d, %+v", clock, sel)
	}
	if src, _ := f.Clock(41); !src.SetsRate() || !src.TellsValid() || src.Attributes&3 != 3 {
		t.Errorf("clock source 41 = %+v", src)
	}
	if got := f.Sources(clock); !slices.Equal(got, []int{41}) {
		t.Errorf("Sources(%d) = %v; want [41]", clock, got)
	}
	if out, ok := f.Terminal(20); !ok || !out.Output || out.Type != 0x0301 || out.Source != 2 {
		t.Errorf("terminal 20 = %+v; want the speaker, of terminal 2", out)
	}
	// 32 bits, 24 in 4 bytes, and raw data for DSD, which isn't PCM.
	if got, want := samples(s.Alts), []Sample{Int32, Int24, NoSample}; !slices.Equal(got, want) {
		t.Errorf("samples = %v; want %v", got, want)
	}
	for _, a := range s.Alts {
		e := a.Endpoint
		if e.Address != 0x01 || e.Sync() != Async || e.Bytes(HighSpeed) != 776 || a.Frames(HighSpeed) != 97 || a.Channels != 2 {
			t.Errorf("alt %d: endpoint %+v, %d frames", a.Setting, e, a.Frames(HighSpeed))
		}
		if fb := a.Feedback; fb == nil || fb.Address != 0x81 || fb.Usage() != FeedbackUsage || fb.Bytes(HighSpeed) != 4 || fb.Period() != 8 {
			t.Errorf("alt %d: feedback %+v", a.Setting, fb)
		}
	}
	if s.Alts[2].Formats != RawData {
		t.Errorf("alt 3's formats = %#x; want RawData", s.Alts[2].Formats)
	}
}

func TestParseMSI(t *testing.T) {
	d := parsed(t, "msi-usb-audio.txt")
	f := d.Configs[0].Functions[0]
	if f.Version != V2 || len(f.Streams) != 6 || len(f.Clocks) != 6 {
		t.Fatalf("V%d, %d streams, %d clocks", f.Version, len(f.Streams), len(f.Clocks))
	}
	var plays []int
	for _, s := range f.Playback() {
		plays = append(plays, s.Interface)
	}
	if !slices.Equal(plays, []int{4, 5, 6}) {
		t.Fatalf("streams that play = %v; want 4, 5 and 6", plays)
	}
	s := f.Playback()[0]
	var channels []int
	for _, a := range s.Alts {
		channels = append(channels, a.Channels)
		if a.Endpoint.Sync() != Adaptive || a.Feedback != nil || f.ClockOf(a) != 4 {
			t.Errorf("alt %d: sync %d, feedback %v, clock %d", a.Setting, a.Endpoint.Sync(), a.Feedback, f.ClockOf(a))
		}
	}
	if want := []int{2, 2, 2, 4, 4, 4, 6, 6, 6, 8, 8, 8}; !slices.Equal(channels, want) {
		t.Errorf("channels = %v; want %v", channels, want)
	}
	if got, want := samples(s.Alts[:3]), []Sample{Int16, Packed24, Int32}; !slices.Equal(got, want) {
		t.Errorf("samples = %v; want %v", got, want)
	}
	if a := s.Alts[11]; a.Frames(HighSpeed) != 31 {
		t.Errorf("alt 12 holds %d frames; want 992 bytes / 32", a.Frames(HighSpeed))
	}
	// Interface 6's last alt setting is of type III, for S/PDIF.
	last := f.Playback()[2].Alts[8]
	if last.FormatType != 3 || last.Sample() != NoSample {
		t.Errorf("interface 6, alt %d: type %d, %v", last.Setting, last.FormatType, last.Sample())
	}
	if u := f.Features[3]; u.ID != 22 || u.Source != 10 || len(u.Controls) != 9 || u.Controls[1] != 0x0c {
		t.Errorf("feature unit = %+v; want 22, of terminal 10, volume on 8 channels", u)
	}
}

func TestParseProDigy(t *testing.T) {
	d := parsed(t, "prodigy-cube.txt")
	if d.USB != 0x0110 {
		t.Errorf("bcdUSB = %04x", d.USB)
	}
	f, s := playback(t, d)
	if f.Version != V1 || f.Interface != 1 || s.Interface != 3 || len(f.Streams) != 2 {
		t.Fatalf("function V%d on %d, stream on %d, %d streams", f.Version, f.Interface, s.Interface, len(f.Streams))
	}
	// 16 bits, 24 in 3 bytes, and AC-3 of type III.
	if got, want := samples(s.Alts), []Sample{Int16, Packed24, NoSample}; !slices.Equal(got, want) {
		t.Errorf("samples = %v; want %v", got, want)
	}
	a := s.Alts[0]
	want := []Range{{8000, 8000, 0}, {16000, 16000, 0}, {32000, 32000, 0}, {44100, 44100, 0}, {48000, 48000, 0}, {96000, 96000, 0}}
	if !slices.Equal(a.Rates, want) || !a.RateControl || a.Terminal != 9 {
		t.Errorf("alt 1: rates %v, rate control %v, terminal %d", a.Rates, a.RateControl, a.Terminal)
	}
	if e := a.Endpoint; e.Address != 0x03 || e.Sync() != Adaptive || a.Feedback != nil || a.Frames(FullSpeed) != 97 {
		t.Errorf("alt 1: endpoint %+v, feedback %v, %d frames", e, a.Feedback, a.Frames(FullSpeed))
	}
	if it, ok := f.Terminal(9); !ok || it.Type != 0x0101 || it.Channels != 2 {
		t.Errorf("terminal 9 = %+v; want the host's stream", it)
	}
	if u := f.Features[1]; u.ID != 16 || u.Source != 9 || !slices.Equal(u.Controls, []uint32{1, 2, 2}) {
		t.Errorf("feature unit = %+v; want 16, of terminal 9: mute, and volume on each channel", u)
	}
}

func TestParseXone(t *testing.T) {
	d := parsed(t, "xone-23c.txt")
	f, s := playback(t, d)
	if f.Version != V1 || len(s.Alts) != 1 {
		t.Fatalf("V%d, %d alt settings; want its vendor's alt setting 2 left out", f.Version, len(s.Alts))
	}
	a := s.Alts[0]
	if a.Sample() != Packed24 || !slices.Equal(a.Rates, []Range{{48000, 48000, 0}}) || a.Endpoint.Period() != 8 {
		t.Errorf("alt 1: %v, rates %v, period %d", a.Sample(), a.Rates, a.Endpoint.Period())
	}
	// Its feedback endpoint is named by bSynchAddress, as UAC1 has it,
	// without the usage that UAC2 gives it.
	if fb := a.Feedback; a.Endpoint.Sync() != Async || fb == nil || fb.Address != 0x85 || fb.Usage() != Data ||
		fb.Bytes(HighSpeed) != 3 || fb.Refresh != 5 {
		t.Errorf("alt 1: endpoint %+v, feedback %+v", a.Endpoint, fb)
	}
}

func TestParseSynchAddressWithoutIn(t *testing.T) {
	// The Xone:23C's bSynchAddress, 0x85, written without bit 7 for IN,
	// as some UAC1 devices do: it still names endpoint 0x85.
	b := fixture(t, "xone-23c.txt")
	at := -1
	for i := 18; i+9 <= len(b); i++ {
		if b[i] == 9 && b[i+1] == typeEndpoint && b[i+2]&0x80 == 0 && b[i+8] == 0x85 {
			at = i + 8
		}
	}
	if at < 0 {
		t.Fatal("no data endpoint of bSynchAddress 0x85")
	}
	b[at] = 0x05
	d, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	if _, s := playback(t, d); s.Alts[0].Feedback == nil || s.Alts[0].Feedback.Address != 0x85 {
		t.Errorf("feedback = %+v; want endpoint 0x85", s.Alts[0].Feedback)
	}
}

// config returns the descriptors ds as a configuration of value 1: its
// own descriptor, then them.
func config(ds ...[]byte) []byte {
	n := 9
	for _, d := range ds {
		n += len(d)
	}
	b := []byte{9, typeConfig, byte(n), byte(n >> 8), 1, 1, 0, 0x80, 50}
	for _, d := range ds {
		b = append(b, d...)
	}
	return b
}

// desc returns a descriptor of type typ, of the bytes b.
func desc(typ byte, b ...byte) []byte { return append([]byte{byte(2 + len(b)), typ}, b...) }

// v1Stream returns the descriptors of a V1 function of interface 0, of
// one stream on interface 1, whose alt setting 1 has the class-specific
// descriptors cs before its adaptive OUT endpoint.
func v1Stream(cs ...[]byte) []byte {
	ds := [][]byte{
		desc(typeInterface, 0, 0, 0, classAudio, subclassControl, protocolV1, 0),
		desc(typeCSInterface, acHeader, 0, 1, 9, 0, 1, 1),
		desc(typeInterface, 1, 0, 0, classAudio, subclassStreaming, protocolV1, 0),
		desc(typeInterface, 1, 1, 1, classAudio, subclassStreaming, protocolV1, 0),
	}
	ds = append(ds, cs...)
	ds = append(ds, desc(typeEndpoint, 0x01, 0x09, 0xc4, 0, 1, 0, 0))
	return config(ds...)
}

func TestParseTwoFunctions(t *testing.T) {
	// fn returns the descriptors of a V1 function on interface ac whose
	// header lists the interfaces members, or that has no header for
	// nil, and of its stream on interface as.
	fn := func(ac, as byte, members []byte) [][]byte {
		ds := [][]byte{desc(typeInterface, ac, 0, 0, classAudio, subclassControl, protocolV1, 0)}
		if members != nil {
			h := append([]byte{acHeader, 0, 1, byte(8 + len(members)), 0, byte(len(members))}, members...)
			ds = append(ds, desc(typeCSInterface, h...))
		}
		return append(ds,
			desc(typeInterface, as, 0, 0, classAudio, subclassStreaming, protocolV1, 0),
			desc(typeInterface, as, 1, 1, classAudio, subclassStreaming, protocolV1, 0),
			desc(typeCSInterface, asGeneral, 1, 1, 1, 0),
			desc(typeCSInterface, asFormatType, 1, 2, 2, 16, 1, 0x80, 0xbb, 0),
			desc(typeEndpoint, as, 0x09, 0xc4, 0, 1, 0, 0))
	}
	for name, second := range map[string][]byte{
		// Each header lists its own stream.
		"listed": {3},
		// The second lists none: it takes the streams the first didn't.
		"no header": nil,
	} {
		c, err := ParseConfig(config(slices.Concat(fn(0, 1, []byte{1}), fn(2, 3, second))...))
		if err != nil {
			t.Fatal(err)
		}
		var got [][]int
		for _, f := range c.Functions {
			var streams []int
			for _, s := range f.Streams {
				streams = append(streams, s.Interface)
			}
			got = append(got, []int{f.Interface}, streams)
		}
		if want := [][]int{{0}, {1}, {2}, {3}}; !reflect.DeepEqual(got, want) {
			t.Errorf("%s: functions and their streams = %v; want %v", name, got, want)
		}
	}
}

// TestParseProtocols reads functions by the protocols of their interfaces:
// what isn't V2's or V3's is V1's, where its header is V1's too.
func TestParseProtocols(t *testing.T) {
	for _, c := range []struct {
		control, streaming byte
		adc                byte    // the major version of the header's bcdADC, 0 for no header
		want               Version // 0 for no function
		streams            int
	}{
		{protocolV1, protocolV1, 1, V1, 1},
		{protocolV1, protocolV1, 0, V1, 1},
		{0x04, protocolV1, 1, V1, 1},
		{protocolV1, 0x04, 1, V1, 1},
		{0xff, 0xff, 1, V1, 1},
		{0xff, 0xff, 0, 0, 0},
		{0x40, 0x40, 4, 0, 0},
		{protocolV2, protocolV2, 2, V2, 1},
		{protocolV2, protocolV1, 2, V2, 0},
		{protocolV1, protocolV2, 1, V1, 0},
		{protocolV1, protocolV3, 1, V1, 0},
		{protocolV3, protocolV3, 3, 0, 0},
	} {
		ds := [][]byte{desc(typeInterface, 0, 0, 0, classAudio, subclassControl, c.control, 0)}
		if c.adc != 0 {
			ds = append(ds, desc(typeCSInterface, acHeader, 0, c.adc, 9, 0, 1, 1))
		}
		cfg, err := ParseConfig(config(append(ds,
			desc(typeInterface, 1, 0, 0, classAudio, subclassStreaming, c.streaming, 0),
			desc(typeInterface, 1, 1, 1, classAudio, subclassStreaming, c.streaming, 0),
			desc(typeEndpoint, 1, 0x09, 0xc0, 0, 1, 0, 0))...))
		if err != nil {
			t.Fatal(err)
		}
		var got Version
		streams := 0
		for _, f := range cfg.Functions {
			got = f.Version
			streams += len(f.Streams)
		}
		if got != c.want || streams != c.streams {
			t.Errorf("protocols %#02x and %#02x, bcdADC %d.00: V%d with %d streams; want V%d with %d",
				c.control, c.streaming, c.adc, got, streams, c.want, c.streams)
		}
		if want := c.control == protocolV3; cfg.Class3 != want {
			t.Errorf("protocols %#02x and %#02x: Class3 = %v; want %v", c.control, c.streaming, cfg.Class3, want)
		}
	}
}

// TestParseProtocolNoHeader leaves a function its stream, which an
// AudioControl interface of an unknown protocol and no header before it
// doesn't take.
func TestParseProtocolNoHeader(t *testing.T) {
	c, err := ParseConfig(config(
		desc(typeInterface, 0, 0, 0, classAudio, subclassControl, 0xff, 0),
		desc(typeInterface, 2, 0, 0, classAudio, subclassControl, protocolV1, 0),
		desc(typeCSInterface, acHeader, 0, 1, 9, 0, 1, 3),
		desc(typeInterface, 3, 0, 0, classAudio, subclassStreaming, protocolV1, 0)))
	if err != nil {
		t.Fatal(err)
	}
	if fs := c.Functions; len(fs) != 1 || fs[0].Interface != 2 || len(fs[0].Streams) != 1 || fs[0].Streams[0].Interface != 3 {
		t.Errorf("functions = %+v; want one, on 2, with the stream of 3", fs)
	}
}

// TestParseClass3 tells the configurations of Class 3 of a device that has
// one of Class 2 too, as a DAC of Class 3 must have one of Class 1 or 2,
// and a function of Class 3 beside one of Class 2.
func TestParseClass3(t *testing.T) {
	control := func(num, protocol byte) []byte {
		return desc(typeInterface, num, 0, 0, classAudio, subclassControl, protocol, 0)
	}
	d, err := Parse(slices.Concat(
		config(control(0, protocolV2)),
		config(control(0, protocolV3)),
		config(control(0, protocolV3), control(2, protocolV2))))
	if err != nil {
		t.Fatal(err)
	}
	type has struct {
		class3    bool
		functions int
	}
	var got []has
	for _, c := range d.Configs {
		got = append(got, has{c.Class3, len(c.Functions)})
	}
	if want := []has{{false, 1}, {true, 0}, {true, 1}}; !slices.Equal(got, want) {
		t.Errorf("Class 3 and functions of each configuration = %v; want %v", got, want)
	}
}

// TestParseVirtualDAC reads the configuration of QEMU's usb-audio, as its
// version 2.12 has it, which Android's emulator is made from: V1 at full
// speed, 16 bits at 48 kHz, synchronous, in packets that hold a
// millisecond's 48 frames and none more.
func TestParseVirtualDAC(t *testing.T) {
	c, err := ParseConfig(config(
		desc(typeInterface, 0, 0, 0, classAudio, subclassControl, 0x04, 5),
		desc(typeCSInterface, acHeader, 0x00, 0x01, 0x2b, 0, 1, 1),
		desc(typeCSInterface, acInputTerminal, 1, 0x01, 0x01, 0, 2, 3, 0, 0, 6),
		desc(typeCSInterface, acFeatureUnit, 2, 1, 2, 1, 0, 2, 0, 2, 0, 7),
		desc(typeCSInterface, acOutputTerminal, 3, 0x01, 0x03, 0, 2, 8),
		desc(typeInterface, 1, 0, 0, classAudio, subclassStreaming, protocolV1, 9),
		desc(typeInterface, 1, 1, 1, classAudio, subclassStreaming, protocolV1, 10),
		desc(typeCSInterface, asGeneral, 1, 0, 1, 0),
		desc(typeCSInterface, asFormatType, 1, 2, 2, 16, 1, 0x80, 0xbb, 0),
		desc(typeEndpoint, 0x01, 0x0d, 192, 0, 1, 0, 0),
		desc(typeCSEndpoint, epGeneral, 0, 0, 0, 0)))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Functions) != 1 || len(c.Functions[0].Playback()) != 1 {
		t.Fatalf("functions = %+v; want one that plays", c.Functions)
	}
	f := c.Functions[0]
	a, ok := f.Playback()[0].AltFor(Int16, 2, 48000, nil, FullSpeed)
	if !ok || a.Setting != 1 || a.RateControl || a.Endpoint.Sync() != Synchronous {
		t.Fatalf("16 bits at 48 kHz: %+v, %v; want alt setting 1, synchronous, its rate fixed", a, ok)
	}
	p := NewPackets(48000, a, FullSpeed)
	for i := range 1000 {
		if n := p.Next(); n != 48 {
			t.Fatalf("packet %d of %d frames; want 48", i, n)
		}
	}
	if u := f.Features; len(u) != 1 || u[0].ID != 2 || !slices.Equal(u[0].Controls, []uint32{1, 2, 2}) {
		t.Errorf("feature units = %+v; want 2: mute, and volume on each channel", u)
	}
}

func TestFeedbackEndpoint(t *testing.T) {
	data := Endpoint{Address: 0x01, Attributes: 0x05, SynchAddress: 0x82}
	for name, c := range map[string]struct {
		fb   Endpoint
		want bool
	}{
		"named":                   {Endpoint{Address: 0x82, Attributes: 0x01}, true},
		"of feedback usage":       {Endpoint{Address: 0x83, Attributes: 0x11}, true},
		"named, not isochronous":  {Endpoint{Address: 0x82, Attributes: 0x03}, false},
		"of feedback usage, bulk": {Endpoint{Address: 0x83, Attributes: 0x12}, false},
		"of feedback usage, OUT":  {Endpoint{Address: 0x03, Attributes: 0x11}, false},
		"of no usage or sync":     {Endpoint{Address: 0x83, Attributes: 0x01}, true},
		"that captures":           {Endpoint{Address: 0x83, Attributes: 0x05}, false},
		"of implicit feedback":    {Endpoint{Address: 0x83, Attributes: 0x21}, false},
	} {
		got := feedback([]Endpoint{data, c.fb}, 0)
		if (got != nil) != c.want || got != nil && *got != c.fb {
			t.Errorf("%s: feedback = %+v; want it %v", name, got, c.want)
		}
	}
	// One of no usage or sync is an adaptive endpoint's only where named.
	if got := feedback([]Endpoint{{Address: 0x01, Attributes: 0x09}, {Address: 0x83, Attributes: 0x01}}, 0); got != nil {
		t.Errorf("an adaptive endpoint: feedback = %+v", got)
	}
	// bSynchAddress names an OUT endpoint, which tells the host nothing.
	if got := feedback([]Endpoint{{Address: 0x01, Attributes: 0x05, SynchAddress: 0x02}, {Address: 0x02, Attributes: 0x01}}, 0); got != nil {
		t.Errorf("an OUT endpoint named: feedback = %+v", got)
	}
}

// TestParseImplicit refuses a DAC whose capture may tell the rate of its
// playback, which stays with Android's own driver: that follows it on V2
// where the next interface's endpoint has the usage, and on the devices it
// knows by their IDs. Nothing in their descriptors tells the others apart.
func TestParseImplicit(t *testing.T) {
	// iface returns alt setting 1 of the streaming interface num, 16 bits
	// at 48 kHz, with isochronous endpoints of the attributes in eps, each
	// after its address.
	iface := func(num byte, eps ...byte) [][]byte {
		ds := [][]byte{
			desc(typeInterface, num, 1, byte(len(eps)/2), classAudio, subclassStreaming, protocolV1, 0),
			desc(typeCSInterface, asGeneral, 1, 1, 1, 0),
			desc(typeCSInterface, asFormatType, 1, 2, 2, 16, 1, 0x80, 0xbb, 0),
		}
		for i := 0; i < len(eps); i += 2 {
			ds = append(ds, desc(typeEndpoint, eps[i], eps[i+1], 0xc4, 0, 1, 0, 0))
		}
		return ds
	}
	control := func(num byte, members ...byte) [][]byte {
		h := append([]byte{acHeader, 0, 1, byte(8 + len(members)), 0, byte(len(members))}, members...)
		return [][]byte{desc(typeInterface, num, 0, 0, classAudio, subclassControl, protocolV1, 0), desc(typeCSInterface, h...)}
	}
	one := func(streams ...[][]byte) [][]byte { return append(control(0, 1, 2), slices.Concat(streams...)...) }
	for _, c := range []struct {
		name               string
		ds                 [][]byte
		implicit, feedback bool
		plays              bool
	}{
		{"no capture", one(iface(1, 0x01, 0x05)), false, false, true},
		{"capture of implicit feedback", one(iface(1, 0x01, 0x05), iface(2, 0x82, 0x25)), true, false, false},
		{"capture first", one(iface(1, 0x81, 0x25), iface(2, 0x02, 0x05)), true, false, false},
		{"adaptive capture of implicit feedback", one(iface(1, 0x01, 0x05), iface(2, 0x82, 0x29)), true, false, false},
		{"asynchronous capture", one(iface(1, 0x01, 0x05), iface(2, 0x82, 0x05)), true, false, false},
		{"adaptive capture", one(iface(1, 0x01, 0x05), iface(2, 0x82, 0x09)), false, false, true},
		{"capture beside feedback", one(iface(1, 0x01, 0x05, 0x81, 0x11), iface(2, 0x82, 0x05)), false, true, true},
		{"capture beside adaptive playback", one(iface(1, 0x01, 0x09), iface(2, 0x82, 0x25)), false, false, true},
		{"implicit feedback in the alt setting", one(iface(1, 0x01, 0x05, 0x81, 0x25)), true, false, false},
		{"capture in the alt setting", one(iface(1, 0x01, 0x05, 0x81, 0x09)), true, false, false},
		{"feedback of no usage", one(iface(1, 0x01, 0x05, 0x81, 0x01)), false, true, true},
		{"capture of another function", slices.Concat(control(0, 1), iface(1, 0x01, 0x05), control(2, 3), iface(3, 0x83, 0x25)), false, false, true},
	} {
		cfg, err := ParseConfig(config(c.ds...))
		if err != nil {
			t.Fatal(err)
		}
		ps := cfg.Functions[0].Playback()
		if len(ps) != 1 || len(ps[0].Alts) != 1 {
			t.Fatalf("%s: playback = %+v; want one alt setting", c.name, ps)
		}
		if a := ps[0].Alts[0]; a.Implicit != c.implicit || (a.Feedback != nil) != c.feedback {
			t.Errorf("%s: Implicit = %v, Feedback = %+v; want %v, and feedback %v", c.name, a.Implicit, a.Feedback, c.implicit, c.feedback)
		}
		if _, ok := ps[0].AltFor(Int16, 2, 48000, nil, FullSpeed); ok != c.plays {
			t.Errorf("%s: plays = %v; want %v", c.name, ok, c.plays)
		}
	}
}

func TestParseImplicitV2(t *testing.T) {
	for capture, plays := range map[byte]bool{0x25: false, 0x05: false, 0x09: true} {
		ds := [][]byte{
			desc(typeInterface, 0, 0, 0, classAudio, subclassControl, protocolV2, 0),
			desc(typeCSInterface, acHeader, 0, 2, 8, 9, 0, 0),
		}
		for num, ep := range [][]byte{{0x01, 0x05}, {0x82, capture}} {
			ds = append(ds,
				desc(typeInterface, byte(num+1), 1, 1, classAudio, subclassStreaming, protocolV2, 0),
				desc(typeCSInterface, asGeneral, 1, 0, 1, 1, 0, 0, 0, 2, 3, 0, 0, 0, 0),
				desc(typeCSInterface, asFormatType, 1, 2, 16),
				desc(typeEndpoint, ep[0], ep[1], 0xc4, 0, 1))
		}
		c, err := ParseConfig(config(ds...))
		if err != nil {
			t.Fatal(err)
		}
		ps := c.Functions[0].Playback()
		if len(ps) != 1 {
			t.Fatalf("playback = %+v; want one stream", ps)
		}
		if _, ok := ps[0].AltFor(Int16, 2, 48000, discrete(48000), HighSpeed); ok != plays {
			t.Errorf("capture of %#02x: plays = %v; want %v", capture, ok, plays)
		}
	}
}

func TestParseRateControl(t *testing.T) {
	// SAMPLING_FREQ_CONTROL is bit 0 of the endpoint's bmAttributes; bit
	// 1 is pitch control.
	for attributes, want := range map[byte]bool{0: false, 1: true, 2: false, 3: true} {
		c, err := ParseConfig(config(
			desc(typeInterface, 0, 0, 0, classAudio, subclassControl, protocolV1, 0),
			desc(typeCSInterface, acHeader, 0, 1, 9, 0, 1, 1),
			desc(typeInterface, 1, 1, 1, classAudio, subclassStreaming, protocolV1, 0),
			desc(typeCSInterface, asGeneral, 1, 1, 1, 0),
			desc(typeCSInterface, asFormatType, 1, 2, 2, 16, 1, 0x80, 0xbb, 0),
			desc(typeEndpoint, 0x01, 0x09, 0xc4, 0, 1, 0, 0),
			desc(typeCSEndpoint, epGeneral, attributes, 0, 0, 0)))
		if err != nil {
			t.Fatal(err)
		}
		if got := c.Functions[0].Streams[0].Alts[0].RateControl; got != want {
			t.Errorf("bmAttributes %#x: RateControl %v; want %v", attributes, got, want)
		}
	}
}

func TestParseV1Formats(t *testing.T) {
	general := desc(typeCSInterface, asGeneral, 1, 1, 1, 0)
	c, err := ParseConfig(v1Stream(general, desc(typeCSInterface, asFormatType, 1, 2, 2, 16, 0, 0x40, 0x1f, 0, 0x00, 0x77, 0x01)))
	if err != nil {
		t.Fatal(err)
	}
	a := c.Functions[0].Streams[0].Alts[0]
	if a.Sample() != Int16 || !slices.Equal(a.Rates, []Range{{8000, 96000, 1}}) {
		t.Errorf("continuous: %v, rates %v; want 8 to 96 kHz", a.Sample(), a.Rates)
	}
	if !a.Rates[0].Takes(44100) || a.Rates[0].Takes(96001) {
		t.Errorf("rates %v take 44.1 kHz and not 96.001", a.Rates)
	}
	// bSamFreqType says 3 rates, and bLength holds 1.
	c, err = ParseConfig(v1Stream(general, desc(typeCSInterface, asFormatType, 1, 2, 2, 16, 3, 0x44, 0xac, 0)))
	if err != nil {
		t.Fatal(err)
	}
	if a := c.Functions[0].Streams[0].Alts[0]; !slices.Equal(a.Rates, []Range{{44100, 44100, 0}}) {
		t.Errorf("rates = %v; want only the one bLength holds", a.Rates)
	}
	// A format descriptor too short for its fields is left out, and its
	// alt setting has no format.
	c, err = ParseConfig(v1Stream(general, desc(typeCSInterface, asFormatType, 1, 2, 2)))
	if err != nil {
		t.Fatal(err)
	}
	if a := c.Functions[0].Streams[0].Alts[0]; a.Sample() != NoSample || a.Channels != 0 {
		t.Errorf("short format: %v, %d channels", a.Sample(), a.Channels)
	}
}

func TestParseMalformed(t *testing.T) {
	good := fixture(t, "prodigy-cube.txt")
	cfg := good[18:]
	short := func(b []byte, n int) []byte { return append([]byte(nil), b[:n]...) }
	set := func(b []byte, at int, v byte) []byte {
		b = append([]byte(nil), b...)
		b[at] = v
		return b
	}
	total := len(cfg)
	for name, b := range map[string][]byte{
		"empty":                     nil,
		"a device descriptor alone": good[:18],
		"a short device descriptor": set(good[:18], 0, 17),
		"cut in the device":         short(good, 10),
		"cut in a descriptor":       short(good, 18+total-3),
		"cut at a descriptor":       short(good, 18+9+9),
		"configuration bLength 0":   set(good, 18, 0),
		"configuration bLength 2":   set(good, 18, 2),
		"wTotalLength past the end": set(good, 18+2, byte(total+1)),
		"wTotalLength under 9":      set(set(good, 18+2, 8), 18+3, 0),
		"no configuration":          set(good, 18+1, typeInterface),
		"bytes after":               append(append([]byte(nil), good...), 9),
	} {
		if d, err := Parse(b); !errors.Is(err, ErrMalformed) {
			t.Errorf("%s: Parse = %v, %v; want ErrMalformed", name, d, err)
		}
	}
	// A configuration cut in its own descriptor, read on its own, which
	// no wTotalLength checks.
	for _, n := range []int{0, 5} {
		if c, err := ParseConfig(cfg[:n]); !errors.Is(err, ErrMalformed) {
			t.Errorf("ParseConfig of %d bytes of %d = %+v, %v; want ErrMalformed", n, total, c, err)
		}
	}
	// A feature unit whose bControlSize is 0, which a division by it
	// would panic on, is left out.
	fu := desc(typeCSInterface, acFeatureUnit, 2, 1, 0, 0)
	b := config(desc(typeInterface, 0, 0, 0, classAudio, subclassControl, protocolV1, 0), fu)
	if c, err := ParseConfig(b); err != nil || len(c.Functions[0].Features) != 0 {
		t.Errorf("bControlSize 0: %+v, %v", c, err)
	}
}

// TestParseEndsAtJunk reads a configuration as Linux does: one whose
// wTotalLength counts junk after its descriptors, which usbfs hands the
// host all the same, ends at the junk, and what came before it plays.
func TestParseEndsAtJunk(t *testing.T) {
	good := fixture(t, "prodigy-cube.txt")
	want := parsed(t, "prodigy-cube.txt").Configs[0]
	total := len(good) - 18
	// junk returns the fixture with b after its configuration, counted
	// in its wTotalLength.
	junk := func(b ...byte) []byte {
		out := append(append([]byte(nil), good...), b...)
		n := total + len(b)
		out[18+2], out[18+3] = byte(n), byte(n>>8)
		return out
	}
	for name, b := range map[string][]byte{
		"a zero":                    junk(0),
		"two zeros":                 junk(0, 0),
		"three zeros":               junk(0, 0, 0),
		"bLength 1":                 junk(1, 0x24),
		"a descriptor past the end": junk(9, typeEndpoint, 0x03),
	} {
		d, err := Parse(b)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if got := d.Configs[0]; !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v; want %+v", name, got, want)
		}
	}
	// A bLength of 0 right after the configuration's own descriptor ends
	// it there: a configuration of no functions.
	b := append([]byte(nil), good...)
	b[18+9] = 0
	if d, err := Parse(b); err != nil || len(d.Configs[0].Functions) != 0 {
		t.Errorf("bLength 0 first: %+v, %v; want no functions", d, err)
	}
	// One past the end at the last descriptor, the AC-3 alt setting's
	// endpoint's: the streams before it are whole.
	b = append([]byte(nil), good...)
	b[18+total-7] = 0xff
	d, err := Parse(b)
	if err != nil {
		t.Fatalf("bLength past the end: %v", err)
	}
	if _, s := playback(t, d); len(s.Alts) != 3 || s.Alts[2].RateControl || !s.Alts[1].RateControl {
		t.Errorf("bLength past the end: alt settings %+v", s.Alts)
	}
}

func TestSourcesLoop(t *testing.T) {
	// A selector that picks itself, and multipliers that take each
	// other's rate, as a device may describe them.
	f := Function{Clocks: []Clock{
		{ID: 1, Kind: ClockSelector, Sources: []int{1, 2, 4, 3}},
		{ID: 2, Kind: ClockMultiplier, Sources: []int{4}},
		{ID: 4, Kind: ClockMultiplier, Sources: []int{2}},
		{ID: 3, Kind: ClockSource},
		{ID: 5, Kind: ClockSource},
	}}
	if got := f.Sources(1); !slices.Equal(got, []int{3}) {
		t.Errorf("Sources(1) = %v; want [3]", got)
	}
	if got := f.Sources(9); got != nil {
		t.Errorf("Sources of no clock = %v", got)
	}
	// A multiplier's rate isn't its source's: it has none, and a
	// selector's pin of one adds none.
	f = Function{Clocks: []Clock{
		{ID: 1, Kind: ClockSelector, Sources: []int{2, 3}},
		{ID: 2, Kind: ClockMultiplier, Sources: []int{4}},
		{ID: 3, Kind: ClockSource},
		{ID: 4, Kind: ClockSource},
	}}
	if got := f.Sources(1); !slices.Equal(got, []int{3}) {
		t.Errorf("Sources(1) = %v; want [3], not multiplier 2's source 4", got)
	}
	if got := f.Sources(2); got != nil {
		t.Errorf("Sources of a multiplier = %v", got)
	}
}
