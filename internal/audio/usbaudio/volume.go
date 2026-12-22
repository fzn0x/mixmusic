package usbaudio

import (
	"errors"
	"fmt"
	"math"
	"slices"
)

// Volume is a volume that a device plays itself, in one of its feature
// units.
type Volume struct {
	Version Version
	// Interface is the number of the AudioControl interface, and Unit the
	// ID of the feature unit, which its requests go to.
	Interface, Unit int
	// Channels are the channels a request sets the level of: 0, the
	// master channel, alone where it has a level, or else every channel,
	// from 1.
	Channels []int
	// Mutes are the channels a request mutes, chosen alike: nil where the
	// unit has no mute for all of them. A mute that only another unit has
	// isn't one.
	Mutes []int
}

// The controls of a feature unit read here, with the same numbers in both
// versions, and V1's requests for the attributes of a level (appendix A.9
// and A.10.2 of Audio 1.0, A.17.7 of Audio 2.0).
const (
	muteControl   = 0x01
	volumeControl = 0x02

	requestGetMin = 0x82
	requestGetMax = 0x83
	requestGetRes = 0x84
)

// sets returns the channels of u whose control a request sets, for a
// stream of n channels: the master channel alone where it has it, or else
// every channel, and nil where one of them hasn't, or where u lists fewer
// than n, as those would play on as they were.
func (u Feature) sets(v Version, control, n int) []int {
	has := func(ch int) bool {
		if v == V1 {
			return u.Controls[ch]>>(control-1)&1 != 0
		}
		return u.Controls[ch]>>(2*(control-1))&3 == 3
	}
	if len(u.Controls) == 0 {
		return nil
	}
	if has(0) {
		return []int{0}
	}
	if len(u.Controls)-1 < n {
		return nil
	}
	var out []int
	for ch := 1; ch < len(u.Controls); ch++ {
		if !has(ch) {
			return nil
		}
		out = append(out, ch)
	}
	return out
}

// passage is what a stream's audio passes on its way to a unit.
type passage struct {
	// reached is set where the stream's audio gets there.
	reached bool
	// bare is set where some of it gets there past no volume.
	bare bool
	// lost is set where some audio comes from a unit that the descriptors
	// don't list, or that isn't read: the stream's, for all they tell.
	lost    bool
	volumes []Volume
}

// Volumes returns the volumes a device plays the alt setting a's audio at,
// which together turn down every output it goes to: the one nearest each
// output, listed once. It returns nil where an output has none, as many
// DACs have none, and where it can't tell, as a unit isn't listed or units
// make a loop: that output would play at full scale whatever the others
// are set to, so MixMusic's own volume is the one to use.
func (f *Function) Volumes(a Alt) []Volume {
	// seen are the passages to each unit so far, nil for one not finished,
	// which a loop of units comes back to.
	seen := map[int]*passage{}
	loop := false
	var to func(id int) passage
	walk := func(id int) passage {
		if t, ok := f.Terminal(id); ok && !t.Output {
			from := id == a.Terminal
			return passage{reached: from, bare: from}
		}
		for _, u := range f.Features {
			if u.ID != id {
				continue
			}
			p := to(u.Source)
			if chs := u.sets(f.Version, volumeControl, a.Channels); p.reached && chs != nil {
				return passage{reached: true, volumes: []Volume{{
					Version: f.Version, Interface: f.Interface, Unit: id,
					Channels: chs, Mutes: u.sets(f.Version, muteControl, a.Channels),
				}}}
			}
			return p
		}
		for _, u := range f.Units {
			if u.ID != id {
				continue
			}
			var p passage
			for _, s := range u.Sources {
				p.join(to(s))
			}
			return p
		}
		return passage{lost: true}
	}
	to = func(id int) passage {
		p, ok := seen[id]
		if !ok {
			seen[id] = nil
			q := walk(id)
			p = &q
			seen[id] = p
		}
		if p == nil {
			loop = true
			return passage{}
		}
		return *p
	}
	var all passage
	for _, t := range f.Terminals {
		// A terminal of the types 0x01xx goes to the host: a recording.
		if t.Output && t.Type>>8 != 0x01 {
			all.join(to(t.Source))
		}
	}
	if all.bare || all.lost || loop {
		return nil
	}
	return all.volumes
}

// join adds the passage q to p, listing each volume once.
func (p *passage) join(q passage) {
	p.reached = p.reached || q.reached
	p.bare = p.bare || q.bare
	p.lost = p.lost || q.lost
	for _, v := range q.volumes {
		if !slices.ContainsFunc(p.volumes, func(o Volume) bool { return o.Unit == v.Unit }) {
			p.volumes = append(p.volumes, v)
		}
	}
}

// Level is a level of a volume, in steps of 1/256 dB, as both versions
// have it: 0 for 0 dB, which changes nothing.
type Level int16

// Silence is the level that plays nothing, which a device may be at though
// its range doesn't have it.
const Silence Level = -0x8000

// DB returns l in dB.
func (l Level) DB() float64 { return float64(l) / 256 }

// LevelSteps are the levels from Min to Max, each Res above the one
// before.
type LevelSteps struct {
	Min, Max Level
	Res      int
}

// LevelRange is the range of a volume: one LevelSteps, or, on V2, several,
// from the quietest to the loudest.
type LevelRange []LevelSteps

// Min returns the quietest level of r.
func (r LevelRange) Min() Level { return r[0].Min }

// Max returns the loudest level of r.
func (r LevelRange) Max() Level { return r[len(r)-1].Max }

// At returns the level of r for db: its loudest step or most that is no
// louder than db, or its quietest where all are louder. For Silence's
// -128 dB or less it returns Silence, so that a device found at it stays
// there.
func (r LevelRange) At(db float64) Level {
	if db <= Silence.DB() {
		return Silence
	}
	want := math.Floor(db * 256)
	out := r.Min()
	for _, s := range r {
		switch {
		case !(want >= float64(s.Min)): // NaN too
			return out
		case want >= float64(s.Max):
			out = s.Max
		default:
			out = s.Min + Level((int(want)-int(s.Min))/s.Res*s.Res)
		}
	}
	return out
}

// ErrNoVolume is a volume that MixMusic can't use: its levels are all one,
// none is below 0 dB, its loudest is next to silence, or the device takes
// a level and stays as it was. Devices list such volumes.
var ErrNoVolume = errors.New("usbaudio: the device's volume doesn't work")

// ErrNoMute is what SetMuted and SetMutes return for a volume without
// Mutes.
var ErrNoMute = errors.New("usbaudio: the device's volume has no mute")

// faintest is a level at which 16-bit sound is all but silent. A volume
// whose most is that or less tells its range wrong: at full, nothing would
// be heard.
const faintest Level = -96 * 256

// checked returns r, or why it isn't a range a volume can be set in.
func (r LevelRange) checked() (LevelRange, error) {
	for i := range r {
		s := &r[i]
		if s.Min > s.Max || i > 0 && s.Min < r[i-1].Max {
			return nil, fmt.Errorf("%w: a volume from %v to %v dB", ErrMalformed, s.Min.DB(), s.Max.DB())
		}
		s.Res = max(s.Res, 1)
	}
	if len(r) == 0 || r.Min() >= 0 || r.Min() == r.Max() || r.Max() <= faintest {
		return nil, ErrNoVolume
	}
	return r, nil
}

// Control makes a control request of the setup packet s: it sends data
// for one from the host, and returns what the device answers to one to
// it, at most s.Length bytes.
type Control func(s Setup, data []byte) ([]byte, error)

// get returns the request that reads the control of the channel ch of v,
// n bytes.
func (v Volume) get(request uint8, control, ch, n int) Setup {
	return Setup{getFromInterface, request, uint16(control)<<8 | uint16(uint8(ch)), entity(v.Interface, v.Unit), uint16(n)}
}

// cur returns the request that reads what a control is set to: V1 has
// one for each direction, V2 one for both.
func (v Volume) cur() uint8 {
	if v.Version == V1 {
		return requestGetCur
	}
	return requestCur
}

// set sets the control of the channel ch of v to b: SET_CUR on V1 and CUR
// on V2 are one number.
func (v Volume) set(do Control, control, ch int, b ...byte) error {
	_, err := do(Setup{setToInterface, requestCur, uint16(control)<<8 | uint16(uint8(ch)), entity(v.Interface, v.Unit), uint16(len(b))}, b)
	return err
}

// level makes the request, which reads a level of the channel ch of v.
func (v Volume) level(do Control, request uint8, ch int) (Level, error) {
	b, err := do(v.get(request, volumeControl, ch, 2), nil)
	if err != nil {
		return 0, err
	}
	if len(b) != 2 {
		return 0, fmt.Errorf("%w: a level of % x", ErrMalformed, b)
	}
	return Level(le16(b)), nil
}

// Range reads the range of v, that of its first channel, which its others
// are taken to share: from V1's three requests, where a device that
// doesn't tell its step is asked for any level, or V2's RANGE. It returns
// an error wrapping ErrNoVolume for a volume that can't turn the device
// down, and ErrMalformed for an answer that makes no sense.
func (v Volume) Range(do Control) (LevelRange, error) {
	ch := v.Channels[0]
	if v.Version == V1 {
		least, err := v.level(do, requestGetMin, ch)
		if err != nil {
			return nil, err
		}
		most, err := v.level(do, requestGetMax, ch)
		if err != nil {
			return nil, err
		}
		res, err := v.level(do, requestGetRes, ch)
		if err != nil {
			res = 1
		}
		return LevelRange{{Min: least, Max: most, Res: int(res)}}.checked()
	}
	// One subrange first, as nearly every device has, then all of them.
	n := 1
	for {
		b, err := do(v.get(requestRange, volumeControl, ch, 2+6*n), nil)
		if err != nil {
			return nil, err
		}
		r, more, err := parseLevels(b)
		if err != nil {
			return nil, err
		}
		if more > n && n == 1 {
			n = more
			continue
		}
		if len(r) < more {
			return nil, fmt.Errorf("%w: %d subranges of a volume's RANGE, of %d", ErrMalformed, len(r), more)
		}
		return r.checked()
	}
}

// maxLevels is the most subranges an answer to a volume's RANGE of at
// most maxControl bytes holds: two bytes of their number, then six each.
const maxLevels = (maxControl - 2) / 6

// parseLevels returns the levels a V2 volume answered RANGE with (Audio
// 2.0 5.2.3.2): wNumSubRanges, then for each its least, its most and its
// step, two bytes each. Its first ones where it holds only those, and
// how many there are.
func parseLevels(b []byte) (LevelRange, int, error) {
	if len(b) < 2 {
		return nil, 0, fmt.Errorf("%w: a volume's RANGE of %d bytes", ErrMalformed, len(b))
	}
	n := min(int(le16(b)), maxLevels)
	got := min(n, (len(b)-2)/6)
	if n > 0 && got == 0 {
		return nil, 0, fmt.Errorf("%w: a volume's RANGE of %d bytes", ErrMalformed, len(b))
	}
	r := make(LevelRange, got)
	for i := range r {
		p := b[2+6*i:]
		r[i] = LevelSteps{Min: Level(le16(p)), Max: Level(le16(p[2:])), Res: int(le16(p[4:]))}
	}
	return r, n, nil
}

// Try checks that the device's levels move, each of v's Channels in turn:
// it sets one to other levels of its range r until it reads another than
// it had, and gives it back what it had. It returns ErrNoVolume where none
// moves it, as some devices take a level and do nothing. It is for before
// a stream starts, as it would be heard in one.
func (v Volume) Try(do Control, r LevelRange) error {
	had, err := v.Levels(do)
	if err != nil {
		return err
	}
	for i, ch := range v.Channels {
		moved, err := v.moves(do, ch, had[i], r.others(had[i]))
		// Given back after an error too: a request that fails may have
		// done what it asked.
		if err := errors.Join(err, v.setLevel(do, ch, had[i])); err != nil {
			return err
		}
		if !moved {
			return ErrNoVolume
		}
	}
	return nil
}

// moves reports whether one of levels moves the channel ch of v from had.
func (v Volume) moves(do Control, ch int, had Level, levels []Level) (bool, error) {
	for _, l := range levels {
		if err := v.setLevel(do, ch, l); err != nil {
			return false, err
		}
		now, err := v.level(do, v.cur(), ch)
		if err != nil {
			return false, err
		}
		if now != had {
			return true, nil
		}
	}
	return false, nil
}

// others returns the levels of r to try a device at had with: the quietest
// first, then louder ones, each twice as far from had as the one before,
// up to 0 dB. A device may work in coarser steps than it tells, or not go
// as low as it tells, and then stays at had for the nearest of them.
func (r LevelRange) others(had Level) []Level {
	var out []Level
	if had != r.Min() {
		out = append(out, r.Min())
	}
	last, top := max(had, r.Min()), min(int(r.Max()), 0)
	for far := r[0].Res; int(last) < top; far *= 2 {
		to := min(int(had)+far, top)
		if l := r.At(float64(to) / 256); l > last {
			out = append(out, l)
			last = l
		}
		if to == top {
			break
		}
	}
	return out
}

// setLevel sets the level of the channel ch of v.
func (v Volume) setLevel(do Control, ch int, l Level) error {
	return v.set(do, volumeControl, ch, byte(l), byte(l>>8))
}

// Levels reads the level of each of v's Channels, in turn.
func (v Volume) Levels(do Control) ([]Level, error) {
	out := make([]Level, len(v.Channels))
	for i, ch := range v.Channels {
		l, err := v.level(do, v.cur(), ch)
		if err != nil {
			return nil, err
		}
		out[i] = l
	}
	return out, nil
}

// SetLevels sets the level of each of v's Channels, in turn, as Levels
// read them. One the device refuses doesn't keep the others from theirs,
// so a device that answers nothing takes do's whole timeout for each.
func (v Volume) SetLevels(do Control, levels []Level) error {
	var errs []error
	for i, ch := range v.Channels[:min(len(v.Channels), len(levels))] {
		errs = append(errs, v.setLevel(do, ch, levels[i]))
	}
	return errors.Join(errs...)
}

// SetLevel sets the level of all of v's Channels to l.
func (v Volume) SetLevel(do Control, l Level) error {
	return v.SetLevels(do, slices.Repeat([]Level{l}, len(v.Channels)))
}

// Muted reads whether each of v's Mutes is muted, in turn.
func (v Volume) Muted(do Control) ([]bool, error) {
	out := make([]bool, len(v.Mutes))
	for i, ch := range v.Mutes {
		b, err := do(v.get(v.cur(), muteControl, ch, 1), nil)
		if err != nil {
			return nil, err
		}
		if len(b) != 1 {
			return nil, fmt.Errorf("%w: a mute of % x", ErrMalformed, b)
		}
		out[i] = b[0] != 0
	}
	return out, nil
}

// SetMutes mutes or unmutes each of v's Mutes, in turn, as Muted read them.
// It returns ErrNoMute where v has none.
func (v Volume) SetMutes(do Control, on []bool) error {
	if len(v.Mutes) == 0 {
		return ErrNoMute
	}
	var errs []error
	for i, ch := range v.Mutes[:min(len(v.Mutes), len(on))] {
		b := byte(0)
		if on[i] {
			b = 1
		}
		errs = append(errs, v.set(do, muteControl, ch, b))
	}
	return errors.Join(errs...)
}

// SetMuted mutes all of v's Mutes, or unmutes them. It returns ErrNoMute
// where v has none: the stream then has to play silence itself.
func (v Volume) SetMuted(do Control, on bool) error {
	return v.SetMutes(do, slices.Repeat([]bool{on}, len(v.Mutes)))
}
