package usbaudio

import (
	"errors"
	"math"
	"reflect"
	"slices"
	"testing"
)

// units returns the IDs of the feature units of vs.
func units(vs []Volume) []int {
	var out []int
	for _, v := range vs {
		out = append(out, v.Unit)
	}
	return out
}

// TestVolumesOfDevices finds the volumes of each stream that plays, of
// each device in testdata.
func TestVolumesOfDevices(t *testing.T) {
	for _, c := range []struct {
		name string
		want [][]Volume
	}{
		// No feature unit: this DAC has no volume over USB.
		{"khadas-tone2-pro.txt", [][]Volume{nil, nil}},
		// A unit for each of its outputs, with a mute for all channels
		// and a level for each: speakers of eight and headphones. Its
		// S/PDIF's unit has the mute alone.
		{"msi-usb-audio.txt", [][]Volume{
			{{Version: V2, Unit: 22, Channels: []int{1, 2, 3, 4, 5, 6, 7, 8}, Mutes: []int{0}}},
			{{Version: V2, Unit: 23, Channels: []int{1, 2}, Mutes: []int{0}}},
			nil,
		}},
		{"prodigy-cube.txt", [][]Volume{{{Version: V1, Interface: 1, Unit: 16, Channels: []int{1, 2}, Mutes: []int{0}}}}},
		{"xone-23c.txt", [][]Volume{nil}},
	} {
		var got [][]Volume
		for _, cfg := range parsed(t, c.name).Configs {
			for _, f := range cfg.Functions {
				for _, s := range f.Playback() {
					got = append(got, f.Volumes(s.Alts[0]))
				}
			}
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v; want %+v", c.name, got, c.want)
		}
	}
}

// The controls of a channel, V2's: a level and a mute that requests set,
// and a level that requests only read.
const (
	v2Mute     = 3
	v2Level    = 3 << 2
	v2LevelGet = 1 << 2
)

// TestVolumesOnThePath follows streams through units to the outputs. The
// stream's terminal is 1; 2 is a microphone's.
func TestVolumesOnThePath(t *testing.T) {
	speaker := func(source int) Terminal { return Terminal{ID: 90, Output: true, Type: 0x0301, Source: source} }
	phones := func(source int) Terminal { return Terminal{ID: 91, Output: true, Type: 0x0302, Source: source} }
	host := func(source int) Terminal { return Terminal{ID: 92, Output: true, Type: 0x0101, Source: source} }
	level := func(id, source int) Feature {
		return Feature{ID: id, Source: source, Controls: []uint32{v2Level | v2Mute, 0, 0}}
	}
	for _, c := range []struct {
		name     string
		outputs  []Terminal
		features []Feature
		units    []Unit
		want     []int
	}{
		{"one", []Terminal{speaker(10)}, []Feature{level(10, 1)}, nil, []int{10}},
		{"straight to the output", []Terminal{speaker(1)}, []Feature{level(10, 1)}, nil, nil},
		{"the nearest the output", []Terminal{speaker(11)}, []Feature{level(10, 1), level(11, 10)}, nil, []int{11}},
		{"past one without a level", []Terminal{speaker(11)},
			[]Feature{level(10, 1), {ID: 11, Source: 10, Controls: []uint32{v2Mute}}}, nil, []int{10}},
		{"mixed with a microphone", []Terminal{speaker(20)}, []Feature{level(10, 1), level(11, 2)}, []Unit{{20, []int{11, 10}}}, []int{10}},
		{"after the mixer", []Terminal{speaker(12)}, []Feature{level(10, 1), level(12, 20)}, []Unit{{20, []int{2, 10}}}, []int{12}},
		{"a microphone's only", []Terminal{speaker(20)}, []Feature{level(11, 2)}, []Unit{{20, []int{11, 1}}}, nil},
		{"through a chain of units", []Terminal{speaker(22)}, []Feature{level(10, 1)}, []Unit{{22, []int{21}}, {21, []int{20}}, {20, []int{10}}}, []int{10}},
		{"two outputs, one for both", []Terminal{speaker(10), phones(10)}, []Feature{level(10, 1)}, nil, []int{10}},
		{"two outputs, one each", []Terminal{speaker(10), phones(11)}, []Feature{level(10, 1), level(11, 1)}, nil, []int{10, 11}},
		{"two outputs, one without", []Terminal{speaker(10), phones(1)}, []Feature{level(10, 1)}, nil, nil},
		{"two ways, one without", []Terminal{speaker(20)}, []Feature{level(10, 1)}, []Unit{{20, []int{10, 1}}}, nil},
		{"another stream's output", []Terminal{speaker(10), phones(2)}, []Feature{level(10, 1)}, nil, []int{10}},
		{"back to the host", []Terminal{speaker(10), host(1)}, []Feature{level(10, 1)}, nil, []int{10}},
		{"back to the host, its maker's way", []Terminal{speaker(10), {ID: 93, Output: true, Type: 0x01FF, Source: 1}},
			[]Feature{level(10, 1)}, nil, []int{10}},
		{"only to the host", []Terminal{host(10)}, []Feature{level(10, 1)}, nil, nil},
		{"a loop", []Terminal{speaker(20)}, []Feature{level(10, 20)}, []Unit{{20, []int{10}}}, nil},
		{"a loop beside it", []Terminal{speaker(20)}, []Feature{level(10, 1)}, []Unit{{20, []int{20, 10}}}, nil},
		{"a loop of one output", []Terminal{speaker(30), phones(10)}, []Feature{level(30, 20), level(10, 20), level(11, 1)},
			[]Unit{{20, []int{10, 11}}}, nil},
		{"that loop, the outputs swapped", []Terminal{phones(10), speaker(30)}, []Feature{level(30, 20), level(10, 20), level(11, 1)},
			[]Unit{{20, []int{10, 11}}}, nil},
		{"a unit that isn't there", []Terminal{speaker(33)}, []Feature{level(10, 1)}, nil, nil},
		{"two outputs, one past a unit that isn't there", []Terminal{speaker(10), phones(33)}, []Feature{level(10, 1)}, nil, nil},
		{"mixed with a unit that isn't there", []Terminal{speaker(20)}, []Feature{level(10, 1)}, []Unit{{20, []int{10, 33}}}, nil},
		{"after such a mixer", []Terminal{speaker(12)}, []Feature{level(10, 1), level(12, 20)}, []Unit{{20, []int{10, 33}}}, []int{12}},
		{"an output as a source", []Terminal{speaker(10), phones(91)}, []Feature{level(10, 1), {ID: 91, Source: 1, Controls: []uint32{v2Mute}}}, nil, nil},
		{"a volume past a unit that isn't there", []Terminal{speaker(10)}, []Feature{level(10, 33)}, nil, nil},
	} {
		f := Function{Version: V2, Features: c.features, Units: c.units,
			Terminals: append([]Terminal{{ID: 1, Type: 0x0101}, {ID: 2, Type: 0x0201}}, c.outputs...)}
		if got := units(f.Volumes(Alt{Terminal: 1})); !slices.Equal(got, c.want) {
			t.Errorf("%s: units %v; want %v", c.name, got, c.want)
		}
	}
}

// TestVolumeChannels picks the channels whose level and mute a request
// sets.
func TestVolumeChannels(t *testing.T) {
	for _, c := range []struct {
		name            string
		v               Version
		controls        []uint32
		channels, mutes []int
	}{
		{"V2, master alone", V2, []uint32{v2Level | v2Mute, 0, 0}, []int{0}, []int{0}},
		{"V2, master and each", V2, []uint32{v2Level, v2Level | v2Mute, v2Level | v2Mute}, []int{0}, []int{1, 2}},
		{"V2, each", V2, []uint32{0, v2Level, v2Level}, []int{1, 2}, nil},
		{"V2, one side", V2, []uint32{v2Mute, v2Level, 0}, nil, nil},
		{"V2, one channel of two", V2, []uint32{0, v2Level}, nil, nil},
		{"V2, a mute of one channel of two", V2, []uint32{v2Level, v2Mute}, []int{0}, nil},
		{"V2, more than the stream's", V2, []uint32{0, v2Level, v2Level, v2Level}, []int{1, 2, 3}, nil},
		{"V2, only read", V2, []uint32{v2LevelGet, 0, 0}, nil, nil},
		{"V2, none", V2, nil, nil, nil},
		{"V1, each", V1, []uint32{1, 2, 2}, []int{1, 2}, []int{0}},
		{"V1, master", V1, []uint32{3}, []int{0}, []int{0}},
		{"V1, bass and treble", V1, []uint32{0x14, 0, 0}, nil, nil},
	} {
		f := Function{Version: c.v, Interface: 3, Features: []Feature{{ID: 10, Source: 1, Controls: c.controls}},
			Terminals: []Terminal{{ID: 1, Type: 0x0101}, {ID: 2, Output: true, Type: 0x0301, Source: 10}}}
		var want []Volume
		if c.channels != nil {
			want = []Volume{{Version: c.v, Interface: 3, Unit: 10, Channels: c.channels, Mutes: c.mutes}}
		}
		if got := f.Volumes(Alt{Terminal: 1, Channels: 2}); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v; want %+v", c.name, got, want)
		}
	}
}

func TestLevelRangeAt(t *testing.T) {
	half := LevelRange{{Min: -60 * 256, Max: 0, Res: 128}}
	for _, c := range []struct {
		name string
		r    LevelRange
		db   float64
		want Level
	}{
		{"full", half, 0, 0},
		{"past full", half, 6, 0},
		{"on a step", half, -10.5, -10.5 * 256},
		{"never louder", half, -10.1, -10.5 * 256},
		{"never louder, by a hair", half, -10.501, -11 * 256},
		{"least", half, -60, -60 * 256},
		{"below it", half, -90, -60 * 256},
		{"nothing", half, math.Inf(-1), Silence},
		{"silence, as a device was at", half, Silence.DB(), Silence},
		{"next to silence", half, -127.99, -60 * 256},
		{"no number", half, math.NaN(), -60 * 256},
		// The most is a level of the device's, on a step or not.
		{"a most off the steps", LevelRange{{-1000, -1, 300}}, 0, -1},
		{"that most itself", LevelRange{{-1000, -1, 300}}, -1.0 / 256, -1},
		{"below a most off the steps", LevelRange{{-1000, -1, 300}}, -2.0 / 256, -100},
		{"a wide range", LevelRange{{-0x7fff, 0x7fff, 1}}, 0, 0},
		{"coarse, then fine", LevelRange{{-100 * 256, -50 * 256, 5 * 256}, {-50 * 256, 0, 256}}, -52, -55 * 256},
		{"fine, after coarse", LevelRange{{-100 * 256, -50 * 256, 5 * 256}, {-50 * 256, 0, 256}}, -48.5, -49 * 256},
		{"between two", LevelRange{{-100, -100, 1}, {-50, -50, 1}}, -60.0 / 256, -100},
	} {
		r, err := c.r.checked()
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := r.At(c.db); got != c.want {
			t.Errorf("%s: At(%v) = %d; want %d", c.name, c.db, got, c.want)
		}
	}
	// A level the device had is one At gives back: what keeps a stream
	// that opens at that level from changing it.
	for l := half.Min(); l <= half.Max(); l += 128 {
		if got := half.At(l.DB()); got != l {
			t.Errorf("At(%v dB) = %v dB", l.DB(), got.DB())
		}
	}
}

// fakeVolume is the feature unit 10 of the interface 3 of a device of
// version v, whose requests do answers.
type fakeVolume struct {
	t *testing.T
	v Version
	// ranges is V2's answer to RANGE; least, most and res V1's.
	ranges           []LevelSteps
	least, most, res Level
	// noRes makes the request of V1's step fail, and refuses the levels
	// of that channel, 0 for none.
	noRes   bool
	refuses int
	// stuck is a channel that takes levels and stays as it was; step and
	// floor, where not 0, the step the levels are rounded down to and the
	// least they go to, whatever ranges tells.
	stuck       int
	step, floor Level
	// late makes the first level it takes fail once taken; deaf fails
	// each read of a level after it.
	late, deaf bool
	levels     map[int]Level
	mutes      map[int]byte
	asked      []Setup
	// set are the levels it took, in turn.
	set []Level
}

var errStall = errors.New("stall")

func (d *fakeVolume) do(s Setup, data []byte) ([]byte, error) {
	d.t.Helper()
	d.asked = append(d.asked, s)
	if s.Index != 10<<8|3 {
		d.t.Fatalf("a request to %#04x; want unit 10 of interface 3", s.Index)
	}
	ch, control := int(s.Value&0xff), s.Value>>8
	if s.RequestType == 0x21 {
		if s.Request != 0x01 || int(s.Length) != len(data) {
			d.t.Fatalf("set by %+v, with % x", s, data)
		}
		if ch == d.refuses && ch != 0 {
			return nil, errStall
		}
		switch {
		case control == 1 && len(data) == 1:
			d.mutes[ch] = data[0]
		case control == 2 && len(data) == 2 && ch == d.stuck && ch != 0:
		case control == 2 && len(data) == 2:
			l := Level(uint16(data[0]) | uint16(data[1])<<8)
			d.set = append(d.set, l)
			if d.step != 0 && l != Silence {
				l = Level(math.Floor(float64(l)/float64(d.step))) * d.step
			}
			if d.floor != 0 {
				l = max(l, d.floor)
			}
			d.levels[ch] = l
			if d.late && len(d.set) == 1 {
				return nil, errStall
			}
		default:
			d.t.Fatalf("set control %d to % x", control, data)
		}
		return nil, nil
	}
	if s.RequestType != 0xa1 || data != nil {
		d.t.Fatalf("read by %+v, with % x", s, data)
	}
	level := func(l Level) []byte { return []byte{byte(l), byte(uint16(l) >> 8)} }
	var b []byte
	switch r := s.Request; {
	case d.v == V1 && r == 0x81 && control == 1, d.v == V2 && r == 0x01 && control == 1:
		b = []byte{d.mutes[ch]}
	case d.v == V1 && r == 0x81 && control == 2, d.v == V2 && r == 0x01 && control == 2:
		if d.deaf && len(d.set) > 0 {
			return nil, errStall
		}
		b = level(d.levels[ch])
	case d.v == V1 && r == 0x82 && control == 2:
		b = level(d.least)
	case d.v == V1 && r == 0x83 && control == 2:
		b = level(d.most)
	case d.v == V1 && r == 0x84 && control == 2:
		if d.noRes {
			return nil, errStall
		}
		b = level(d.res)
	case d.v == V2 && r == 0x02 && control == 2:
		b = []byte{byte(len(d.ranges)), byte(len(d.ranges) >> 8)}
		for _, x := range d.ranges {
			b = append(append(append(b, level(x.Min)...), level(x.Max)...), level(Level(x.Res))...)
		}
	default:
		d.t.Fatalf("no request of version %d: %+v", d.v, s)
	}
	return b[:min(len(b), int(s.Length))], nil
}

func TestVolumeRange(t *testing.T) {
	one := []LevelSteps{{-60 * 256, 0, 128}}
	three := []LevelSteps{{-90 * 256, -60 * 256, 1280}, {-60 * 256, -20 * 256, 256}, {-20 * 256, 6 * 256, 128}}
	for _, c := range []struct {
		name  string
		d     fakeVolume
		want  LevelRange
		err   error
		asked int
	}{
		{"V2", fakeVolume{v: V2, ranges: one}, one, nil, 1},
		{"V2, three subranges", fakeVolume{v: V2, ranges: three}, three, nil, 2},
		{"V2, no step", fakeVolume{v: V2, ranges: []LevelSteps{{-100, 0, 0}}}, LevelRange{{-100, 0, 1}}, nil, 1},
		{"V2, no subrange", fakeVolume{v: V2}, nil, ErrNoVolume, 1},
		{"V2, one level", fakeVolume{v: V2, ranges: []LevelSteps{{-100, -100, 1}}}, nil, ErrNoVolume, 1},
		{"V2, silent at full", fakeVolume{v: V2, ranges: []LevelSteps{{-127 * 256, -96 * 256, 256}}}, nil, ErrNoVolume, 1},
		{"V2, faint at full", fakeVolume{v: V2, ranges: []LevelSteps{{-127 * 256, -95 * 256, 256}}}, LevelRange{{-127 * 256, -95 * 256, 256}}, nil, 1},
		{"V2, only louder", fakeVolume{v: V2, ranges: []LevelSteps{{0, 100, 1}}}, nil, ErrNoVolume, 1},
		{"V2, upside down", fakeVolume{v: V2, ranges: []LevelSteps{{0, -100, 1}}}, nil, ErrMalformed, 1},
		{"V2, out of order", fakeVolume{v: V2, ranges: []LevelSteps{{-50, 0, 1}, {-100, -60, 1}}}, nil, ErrMalformed, 2},
		{"V1", fakeVolume{v: V1, least: -0x7f00, most: 0, res: 0x30}, LevelRange{{-0x7f00, 0, 0x30}}, nil, 3},
		{"V1, no step", fakeVolume{v: V1, least: -100, most: 0, noRes: true}, LevelRange{{-100, 0, 1}}, nil, 3},
		{"V1, one level", fakeVolume{v: V1}, nil, ErrNoVolume, 3},
	} {
		c.d.t = t
		v := Volume{Version: c.d.v, Interface: 3, Unit: 10, Channels: []int{1, 2}}
		got, err := v.Range(c.d.do)
		if !errors.Is(err, c.err) || !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, %v; want %v, %v", c.name, got, err, c.want, c.err)
		}
		if len(c.d.asked) != c.asked {
			t.Errorf("%s: %d requests; want %d", c.name, len(c.d.asked), c.asked)
		}
		for _, s := range c.d.asked {
			if ch := s.Value & 0xff; ch != 1 {
				t.Errorf("%s: asked channel %d; want the first, 1", c.name, ch)
			}
		}
	}
	// Answers cut short, and requests that fail.
	v := Volume{Version: V2, Interface: 3, Unit: 10, Channels: []int{0}}
	for _, b := range [][]byte{nil, {1}, {1, 0}, {1, 0, 0, 0, 0, 0, 0}} {
		if _, err := v.Range(func(Setup, []byte) ([]byte, error) { return b, nil }); !errors.Is(err, ErrMalformed) {
			t.Errorf("RANGE of % x: %v; want ErrMalformed", b, err)
		}
	}
	// Three subranges told, and one sent when asked for all.
	cut := []byte{3, 0, 0, 0xa6, 0, 0xc4, 0, 5}
	if r, err := v.Range(func(Setup, []byte) ([]byte, error) { return cut, nil }); !errors.Is(err, ErrMalformed) {
		t.Errorf("RANGE of one subrange of three: %v, %v; want ErrMalformed", r, err)
	}
	for _, version := range []Version{V1, V2} {
		v.Version = version
		if _, err := v.Range(func(Setup, []byte) ([]byte, error) { return nil, errStall }); !errors.Is(err, errStall) {
			t.Errorf("V%d, a stall: %v", version, err)
		}
	}
}

// TestVolumeSet sets a volume's levels and mute, reads them, and gives
// them back.
func TestVolumeSet(t *testing.T) {
	for _, version := range []Version{V1, V2} {
		d := &fakeVolume{t: t, v: version, levels: map[int]Level{1: -2560, 2: -1280}, mutes: map[int]byte{}}
		v := Volume{Version: version, Interface: 3, Unit: 10, Channels: []int{1, 2}, Mutes: []int{0}}
		had, err := v.Levels(d.do)
		if err != nil || !slices.Equal(had, []Level{-2560, -1280}) {
			t.Fatalf("V%d: Levels = %v, %v", version, had, err)
		}
		if err := v.SetLevel(d.do, -300); err != nil || d.levels[1] != -300 || d.levels[2] != -300 {
			t.Errorf("V%d: SetLevel(-300): %v, %v", version, d.levels, err)
		}
		if on, err := v.Muted(d.do); !slices.Equal(on, []bool{false}) || err != nil {
			t.Errorf("V%d: Muted = %v, %v before", version, on, err)
		}
		if err := v.SetMuted(d.do, true); err != nil || d.mutes[0] != 1 {
			t.Errorf("V%d: SetMuted(true): %v, %v", version, d.mutes, err)
		}
		if on, err := v.Muted(d.do); !slices.Equal(on, []bool{true}) || err != nil {
			t.Errorf("V%d: Muted = %v, %v after", version, on, err)
		}
		if err := v.SetMuted(d.do, false); err != nil || d.mutes[0] != 0 {
			t.Errorf("V%d: SetMuted(false): %v, %v", version, d.mutes, err)
		}
		// Channel 1 refuses: channel 2 still gets its own back.
		d.refuses = 1
		if err := v.SetLevels(d.do, had); !errors.Is(err, errStall) || d.levels[2] != -1280 {
			t.Errorf("V%d: SetLevels(%v): %v, %v", version, had, d.levels, err)
		}
	}
	// One side was muted: it gets that back, and the other its own.
	d := &fakeVolume{t: t, v: V2, mutes: map[int]byte{1: 1, 2: 0}}
	v := Volume{Version: V2, Interface: 3, Unit: 10, Mutes: []int{1, 2}}
	had, err := v.Muted(d.do)
	if err != nil || !slices.Equal(had, []bool{true, false}) {
		t.Errorf("Muted = %v, %v with one of two", had, err)
	}
	if err := v.SetMuted(d.do, true); err != nil || d.mutes[1] != 1 || d.mutes[2] != 1 {
		t.Errorf("SetMuted(true): %v, %v", d.mutes, err)
	}
	if err := v.SetMutes(d.do, had); err != nil || d.mutes[1] != 1 || d.mutes[2] != 0 {
		t.Errorf("SetMutes(%v): %v, %v", had, d.mutes, err)
	}
	v.Mutes = nil
	if on, err := v.Muted(d.do); len(on) != 0 || err != nil {
		t.Errorf("Muted = %v, %v with no mute", on, err)
	}
	if err := v.SetMuted(d.do, true); !errors.Is(err, ErrNoMute) {
		t.Errorf("SetMuted with no mute: %v; want ErrNoMute", err)
	}
	// Answers of the wrong length.
	v = Volume{Version: V2, Channels: []int{0}, Mutes: []int{0}}
	short := func(Setup, []byte) ([]byte, error) { return nil, nil }
	if _, err := v.Levels(short); !errors.Is(err, ErrMalformed) {
		t.Errorf("Levels of nothing: %v", err)
	}
	if _, err := v.Muted(short); !errors.Is(err, ErrMalformed) {
		t.Errorf("Muted of nothing: %v", err)
	}
}

// TestVolumeTry tells a volume that moves from one that takes levels and
// does nothing, and leaves the device as it was.
func TestVolumeTry(t *testing.T) {
	r := LevelRange{{-60 * 256, 0, 1}}
	for _, c := range []struct {
		name string
		d    fakeVolume
		had  [2]Level
		// tried are the levels of the first channel.
		tried []Level
		err   error
	}{
		{"moves", fakeVolume{}, [2]Level{-2560, -1280}, []Level{-60 * 256}, nil},
		{"at its quietest", fakeVolume{}, [2]Level{-60 * 256, -60 * 256}, []Level{-60*256 + 1}, nil},
		{"at its quietest, in steps of 1 dB", fakeVolume{step: 256}, [2]Level{-60 * 256, -60 * 256},
			[]Level{-15359, -15358, -15356, -15352, -15344, -15328, -15296, -15232, -15104}, nil},
		{"at the least it goes to, above what it tells", fakeVolume{step: 256, floor: -40 * 256}, [2]Level{-40 * 256, -40 * 256},
			[]Level{-15360, -10239, -10238, -10236, -10232, -10224, -10208, -10176, -10112, -9984}, nil},
		{"at silence", fakeVolume{}, [2]Level{Silence, Silence}, []Level{-60 * 256}, nil},
		{"at full", fakeVolume{}, [2]Level{0, 0}, []Level{-60 * 256}, nil},
		{"does nothing, at full", fakeVolume{stuck: 1}, [2]Level{0, 0}, nil, ErrNoVolume},
		{"does nothing, at its quietest", fakeVolume{stuck: 1}, [2]Level{-60 * 256, 0}, nil, ErrNoVolume},
		{"one side does nothing", fakeVolume{stuck: 2}, [2]Level{0, 0}, []Level{-60 * 256}, ErrNoVolume},
		{"refuses", fakeVolume{refuses: 1}, [2]Level{0, 0}, nil, errStall},
		{"fails once taken", fakeVolume{late: true}, [2]Level{-2560, -2560}, []Level{-60 * 256}, errStall},
		{"doesn't tell its level then", fakeVolume{deaf: true}, [2]Level{-2560, -2560}, []Level{-60 * 256}, errStall},
	} {
		d := &c.d
		d.t, d.v, d.levels = t, V2, map[int]Level{1: c.had[0], 2: c.had[1]}
		v := Volume{Version: V2, Interface: 3, Unit: 10, Channels: []int{1, 2}}
		if err := v.Try(d.do, r); !errors.Is(err, c.err) {
			t.Errorf("%s: %v; want %v", c.name, err, c.err)
		}
		if d.levels[1] != c.had[0] || d.levels[2] != c.had[1] {
			t.Errorf("%s: left at %v; want %v", c.name, d.levels, c.had)
		}
		if n := len(c.tried); len(d.set) < n || !slices.Equal(d.set[:n], c.tried) || n > 0 && d.set[n] != c.had[0] {
			t.Errorf("%s: set %v; want %v, then %v", c.name, d.set, c.tried, c.had[0])
		}
	}
}

func TestLevelRangeOthers(t *testing.T) {
	for _, c := range []struct {
		name string
		r    LevelRange
		had  Level
		want []Level
	}{
		{"up to 0 dB", LevelRange{{-100, 100, 30}}, -70, []Level{-100, -40, -10}},
		{"up to its most", LevelRange{{-100, -20, 30}}, -100, []Level{-70, -40, -20}},
		{"separate levels", LevelRange{{-100, -100, 1}, {-50, 0, 1}}, -100, []Level{-36, 0}},
		{"a level told twice", LevelRange{{-100, -100, 1}, {-100, 0, 10}}, -100, []Level{-90, -70, -40, 0}},
		{"a coarse range", LevelRange{{-100, 0, 300}}, -100, []Level{0}},
		{"fine, then coarse, off its steps", LevelRange{{-100, -90, 1}, {-90, 0, 30}}, -70, []Level{-100, -60, -30, 0}},
		{"louder than its range", LevelRange{{-100, -50, 10}}, 0, []Level{-100}},
		{"louder ones above 0 dB only", LevelRange{{-100, -100, 1}, {50, 50, 1}}, -100, nil},
		{"the whole span", LevelRange{{-0x7fff, 0x7fff, 0x4000}}, 0x7fff, []Level{-0x7fff}},
	} {
		if got := c.r.others(c.had); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v; want %v", c.name, got, c.want)
		}
	}
}

// TestVolumeRequests checks the setup packets on the bus.
func TestVolumeRequests(t *testing.T) {
	for _, c := range []struct {
		v    Version
		want [][8]byte
	}{
		{V1, [][8]byte{
			{0xa1, 0x82, 1, 2, 3, 10, 2, 0}, {0xa1, 0x83, 1, 2, 3, 10, 2, 0}, {0xa1, 0x84, 1, 2, 3, 10, 2, 0},
			{0xa1, 0x81, 1, 2, 3, 10, 2, 0}, {0x21, 0x01, 1, 2, 3, 10, 2, 0},
			{0xa1, 0x81, 0, 1, 3, 10, 1, 0}, {0x21, 0x01, 0, 1, 3, 10, 1, 0},
		}},
		{V2, [][8]byte{
			{0xa1, 0x02, 1, 2, 3, 10, 8, 0},
			{0xa1, 0x01, 1, 2, 3, 10, 2, 0}, {0x21, 0x01, 1, 2, 3, 10, 2, 0},
			{0xa1, 0x01, 0, 1, 3, 10, 1, 0}, {0x21, 0x01, 0, 1, 3, 10, 1, 0},
		}},
	} {
		d := &fakeVolume{t: t, v: c.v, least: -100, ranges: []LevelSteps{{-100, 0, 1}}, levels: map[int]Level{}, mutes: map[int]byte{}}
		v := Volume{Version: c.v, Interface: 3, Unit: 10, Channels: []int{1}, Mutes: []int{0}}
		_, err1 := v.Range(d.do)
		_, err2 := v.Levels(d.do)
		err3 := v.SetLevel(d.do, -100)
		_, err4 := v.Muted(d.do)
		if err := errors.Join(err1, err2, err3, err4, v.SetMuted(d.do, true)); err != nil {
			t.Fatalf("V%d: %v", c.v, err)
		}
		var got [][8]byte
		for _, s := range d.asked {
			got = append(got, s.Bytes())
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("V%d: % x; want % x", c.v, got, c.want)
		}
	}
}
