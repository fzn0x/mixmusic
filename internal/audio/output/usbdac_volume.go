package output

// The volume of a USB DAC of its own, as MixMusic's own driver plays it
// (#1209, usbdac.go): where the DAC has one that works, it turns the DAC
// down by MixMusic's volume times Android's media volume, and the samples
// reach the DAC as they are at any volume. A DAC with none, or whose own
// doesn't work, plays samples the driver turned down (phoneStream's media).
//
// The level the DAC was found at is the loudest it plays: at full volume
// it plays as loud as the driver found it, as Android played it, and never
// louder. That level goes back before the driver lets the DAC go, as
// Android's own driver leaves a DAC at the level it finds: other apps would
// play as quiet as MixMusic last did, until the DAC is plugged in again.
// So that a MixMusic that is killed doesn't take its own level for the
// DAC's the next time, the found one is on disk before the first change
// (restore.go).

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"sync/atomic"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio/usbaudio"
)

// volumeTimeout is how long a request to a DAC's volume waits. volumeTail
// is how long the driver waits, once the DAC has the last of the louder
// samples, for it to have played them.
const (
	volumeTimeout = 250 * time.Millisecond
	volumeTail    = 20 * time.Millisecond
)

// tooLoud is how much louder than asked a DAC may play, once it took a
// level, before the samples make up for it: 1 dB, which hides the rounding
// of its steps.
const tooLoud usbaudio.Level = 256

// levelSettle is how long the driver waits before it reads the levels again
// of a DAC that tells louder ones than it took, levelReads times at most:
// one that glides to a level tells those on the way. Tests shorten it.
var levelSettle = 30 * time.Millisecond

const levelReads = 4

// errDACMuted is why the driver leaves the volume of a DAC alone that was
// found muted, or at silence: it has no level to play up to.
var errDACMuted = errors.New("output: the USB device's own volume is muted")

// dacUnitID names a volume of a DAC: the feature unit unit of its
// AudioControl interface iface.
type dacUnitID struct{ iface, unit int }

// dacUnit is a volume of a DAC the driver holds.
type dacUnit struct {
	v usbaudio.Volume
	r usbaudio.LevelRange
	// found are the levels it was found at, of each of v's channels, asked
	// those the driver asked for last, and now those it then told, each
	// nil where a request failed, so that nothing is known.
	found, asked, now []usbaudio.Level
}

// levels returns the levels of u that turn it down by db, at most 0, from
// those it was found at, and from 0 dB where it was found louder: never
// louder than either, and at its quietest where it doesn't go as low.
func (u *dacUnit) levels(db float64) []usbaudio.Level {
	out := make([]usbaudio.Level, len(u.found))
	for i, found := range u.found {
		if db >= 0 && found <= 0 {
			// As found, whether or not it is one of the range's steps.
			out[i] = found
			continue
		}
		want := max(float64(min(found, 0))/256+db, u.r.Min().DB())
		out[i] = min(u.r.At(want), found)
	}
	return out
}

// rest returns the gain, at most 1, that the samples need so that u, at
// the levels it's at now, plays no louder than turned down by db.
func (u *dacUnit) rest(db float64) float64 {
	over := 0.0
	for i, now := range u.now {
		want := float64(min(u.found[i], 0))/256 + db
		if by := now.DB() - want; by > tooLoud.DB() {
			over = max(over, by)
		}
	}
	return math.Pow(10, -over/20)
}

// set sets u to levels, unless they're those asked for last, trying once
// more where a request fails, and reads what the DAC made of them.
func (u *dacUnit) set(do usbaudio.Control, levels []usbaudio.Level) error {
	if slices.Equal(u.asked, levels) {
		return nil
	}
	u.asked, u.now = nil, nil
	err := u.v.SetLevels(do, levels)
	if err != nil && !errors.Is(err, errDeviceGone) && !errors.Is(err, errDACStopped) {
		err = u.v.SetLevels(do, levels)
	}
	if err != nil {
		return err
	}
	u.asked, u.now = levels, levels
	for n := range levelReads {
		if n > 0 {
			time.Sleep(levelSettle)
		}
		now, err := u.v.Levels(do)
		if err != nil {
			break
		}
		u.now = now
		if !u.louder() {
			break
		}
	}
	return nil
}

// louder reports whether u tells it's louder than asked, by more than
// tooLoud.
func (u *dacUnit) louder() bool {
	for i, now := range u.now {
		if int(now) > int(u.asked[i])+int(tooLoud) {
			return true
		}
	}
	return false
}

// giveBack sets u to the levels it was found at. It leaves a DAC that is at
// others than those the driver set, as its own knob set it since: they may
// be quieter, and the user's.
func (u *dacUnit) giveBack(do usbaudio.Control) error {
	if u.now != nil && !slices.Equal(u.asked, u.found) {
		now, err := u.v.Levels(do)
		if err == nil && !slices.Equal(now, u.now) && !slices.Equal(now, u.asked) {
			return nil
		}
	}
	return u.set(do, u.found)
}

// volumeControl makes the request s to a volume of x's DAC, as a
// usbaudio.Control.
func (x *dacHold) volumeControl(s usbaudio.Setup, data []byte) ([]byte, error) {
	b, err := controlWithin(x.ctl, s, data, volumeTimeout)
	return b, usbErr(err)
}

// ownVolume returns the volume of its own that x's DAC plays a stream of c
// at, ready to open, or why there's none to use: usbaudio.ErrNoVolume where
// the DAC has none, or one that doesn't move; errDACMuted; or the error of
// a request that failed, as some devices list a volume and refuse what's
// asked of it. What failed isn't tried again until the DAC is plugged in
// again. The DAC then is at the levels it was found at. It tries a volume
// once each time the DAC is plugged in, by moving it, so it's for before
// the stream's first samples.
func (x *dacHold) ownVolume(c dacChoice) (*dacVolume, error) {
	v, err := x.findVolume(c)
	if err != nil {
		if errors.Is(err, errDeviceGone) {
			return nil, err
		}
		// A volume a stream before played at, or a MixMusic that was
		// killed, may have the DAC turned down.
		if err := x.volumesBack(); err != nil {
			dacLog("%s: its own volume didn't go back: %v", x.info.id, err)
		}
		return nil, err
	}
	return v, nil
}

func (x *dacHold) findVolume(c dacChoice) (*dacVolume, error) {
	vols := c.fn.Volumes(c.alt)
	if len(vols) == 0 {
		return nil, usbaudio.ErrNoVolume
	}
	v := &dacVolume{x: x, wake: make(chan struct{}, 1), stop: make(chan struct{}), done: make(chan struct{})}
	for _, vol := range vols {
		id := dacUnitID{vol.Interface, vol.Unit}
		if err := x.tried[id]; err != nil {
			return nil, err
		}
		u := x.units[id]
		if u == nil {
			var err error
			if u, err = x.readUnit(vol); err != nil {
				return nil, x.noVolume(id, err)
			}
			x.units[id] = u
		}
		v.units = append(v.units, u)
	}
	// On disk first: trying a volume moves it.
	x.keepVolumes()
	for _, u := range v.units {
		id := dacUnitID{u.v.Interface, u.v.Unit}
		if _, ok := x.tried[id]; ok {
			continue
		}
		if err := u.v.Try(x.volumeControl, u.r); err != nil {
			u.asked, u.now = nil, nil
			return nil, x.noVolume(id, err)
		}
		x.tried[id] = nil
		dacLog("%s has a volume of its own, unit %d, from %.2f to %.2f dB, found at %v", x.info.id, id.unit, u.r.Min().DB(),
			u.r.Max().DB(), decibels(u.found))
	}
	return v, nil
}

// noVolume keeps err as why the driver doesn't use the volume id of x's
// DAC, until the DAC is plugged in again, but where it's gone, or was found
// muted, which the user may change.
func (x *dacHold) noVolume(id dacUnitID, err error) error {
	if !errors.Is(err, errDeviceGone) && !errors.Is(err, errDACMuted) {
		x.tried[id] = err
	}
	dacLog("%s: its own volume, unit %d, isn't used: %v", x.info.id, id.unit, err)
	return err
}

// readUnit reads the volume v of x's DAC: its range, and the levels it was
// found at, which are those on disk where a MixMusic that was killed left
// the DAC at its own.
func (x *dacHold) readUnit(v usbaudio.Volume) (*dacUnit, error) {
	r, err := v.Range(x.volumeControl)
	if err != nil {
		return nil, err
	}
	now, err := v.Levels(x.volumeControl)
	if err != nil {
		return nil, err
	}
	u := &dacUnit{v: v, r: r, found: now, asked: now, now: now}
	if levels := x.foundBefore(v); levels != nil {
		u.found = levels
	}
	if len(v.Mutes) > 0 {
		if muted, err := v.Muted(x.volumeControl); err == nil && slices.Contains(muted, true) {
			return nil, errDACMuted
		}
	}
	if slices.Contains(u.found, usbaudio.Silence) {
		return nil, errDACMuted
	}
	return u, nil
}

// usbRecord returns the record of x's DAC, of no volume yet.
func (x *dacHold) usbRecord() *usbRecord {
	return &usbRecord{Path: x.info.path, Boot: x.boot, Vendor: x.info.vendor, Product: x.info.product}
}

// foundBefore returns the levels the volume v of x's DAC was found at by a
// MixMusic that didn't give them back, or nil.
func (x *dacHold) foundBefore(v usbaudio.Volume) []usbaudio.Level {
	r, ok := x.records.record(x.info.id)
	if !ok || !r.USB.same(x.usbRecord()) {
		return nil
	}
	for _, o := range r.USB.Volumes {
		if o.Interface == v.Interface && o.Unit == v.Unit && len(o.Levels) == len(v.Channels) {
			return slices.Clone(o.Levels)
		}
	}
	return nil
}

// keepVolumes keeps the levels x's volumes were found at on disk, until
// volumesBack gives them back.
func (x *dacHold) keepVolumes() {
	r := x.usbRecord()
	for _, u := range x.sortedUnits() {
		r.Volumes = append(r.Volumes, usbVolumeRecord{Interface: u.v.Interface, Unit: u.v.Unit, Levels: u.found})
	}
	if had, ok := x.records.record(x.info.id); ok && reflect.DeepEqual(had.USB, r) {
		return
	}
	x.records.put(deviceRecord{Device: x.info.id, USB: r})
}

// sortedUnits returns x's volumes, by their numbers.
func (x *dacHold) sortedUnits() []*dacUnit {
	return slices.SortedFunc(maps.Values(x.units), func(a, b *dacUnit) int {
		return (a.v.Interface-b.v.Interface)<<8 + a.v.Unit - b.v.Unit
	})
}

// volumesBack gives x's volumes back the levels they were found at, and
// forgets their record once they have them, or once the DAC is gone, whose
// levels went with its power.
func (x *dacHold) volumesBack() error {
	if len(x.units) == 0 {
		return nil
	}
	var errs []error
	for _, u := range x.sortedUnits() {
		if err := u.giveBack(x.volumeControl); err != nil {
			if errors.Is(err, errDeviceGone) {
				errs = nil
				break
			}
			errs = append(errs, err)
		}
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	x.records.drop(x.info.id)
	return nil
}

// dacVolume is the volume of its own a DAC plays a stream at. A goroutine
// of its own sets it, as each request may wait on the DAC: the stream asks
// for a gain (ask), and turns its samples down by what the DAC doesn't
// (samples).
type dacVolume struct {
	x *dacHold
	// units are the volumes that turn it down, together, for each output.
	units []*dacUnit
	// want is the gain asked for last, and rest the gain the samples need
	// now, 1 while the DAC does it all: their bits.
	want, rest atomic.Uint64
	// reads counts the periods samples was read for, and stream is the
	// stream they're written to: quieted waits on both.
	reads  atomic.Int64
	stream *dacStream
	// wake holds a token once want changed; stop closes to end run, which
	// closes done.
	wake       chan struct{}
	stop, done chan struct{}
	// failed is set once the DAC's volume failed as it played: the samples
	// then play the volume. last is the gain the DAC took last. They're
	// run's.
	failed bool
	last   float64
}

// open sets the DAC to gain, before the stream's first samples, and starts
// to follow what ask asks for, until close. Where the DAC refuses, its
// levels go back, and the stream plays without v.
func (v *dacVolume) open(gain float64) error {
	v.want.Store(math.Float64bits(gain))
	if err := v.move(gain, v.x.volumeControl); err != nil {
		v.giveUp(err)
		if back := v.x.volumesBack(); back != nil {
			dacLog("%s: its own volume didn't go back: %v", v.x.info.id, back)
		}
		return err
	}
	go v.run()
	return nil
}

// ask asks for gain, from 0 to 1, and returns at once.
func (v *dacVolume) ask(gain float64) {
	if b := math.Float64bits(gain); v.want.Swap(b) != b {
		select {
		case v.wake <- struct{}{}:
		default:
		}
	}
}

// samples returns the gain the samples of the next period need: 1 while the
// DAC plays the whole volume. The stream reads it once before each period
// it writes.
func (v *dacVolume) samples() float64 {
	v.reads.Add(1)
	return math.Float64frombits(v.rest.Load())
}

// quieted waits until the DAC played the samples written before those the
// gain stored in rest last turned down, however long it takes them, and
// reports whether it did, before v closed.
func (v *dacVolume) quieted() bool {
	wait := func(d time.Duration) bool {
		select {
		case <-v.stop:
			return false
		case <-time.After(d):
			return true
		}
	}
	// The period read first glides to the gain; it's written once the
	// stream reads for the one after.
	for from := v.reads.Load(); v.reads.Load() < from+2; {
		if !wait(5 * time.Millisecond) {
			return false
		}
	}
	for to := v.stream.written(); v.stream.heard() < to; {
		if !wait(5 * time.Millisecond) {
			return false
		}
	}
	return wait(volumeTail)
}

// close stops following what ask asks for, once a request under way is
// done: the DAC stays at its level, for the next stream.
func (v *dacVolume) close() {
	close(v.stop)
	<-v.done
}

// control makes the request s, unless v is closed.
func (v *dacVolume) control(s usbaudio.Setup, data []byte) ([]byte, error) {
	select {
	case <-v.stop:
		return nil, errDACStopped
	default:
		return v.x.volumeControl(s, data)
	}
}

// run moves the DAC to the gain asked for last, each time it changes, those
// asked for meanwhile passed over.
func (v *dacVolume) run() {
	defer close(v.done)
	for {
		select {
		case <-v.stop:
			return
		case <-v.wake:
		}
		gain := math.Float64frombits(v.want.Load())
		if v.failed {
			v.rest.Store(math.Float64bits(gain))
			continue
		}
		err := v.move(gain, v.control)
		switch {
		case err == nil:
			continue
		case errors.Is(err, errDeviceGone), errors.Is(err, errDACStopped):
			// The stream ends, or says so itself.
			continue
		}
		// The samples play the volume from here on. The louder ones
		// written before play out first, as the DAC is turned up again: a
		// stream that ends before leaves that to letGoHeld, or to the next.
		v.giveUp(err)
		v.rest.Store(math.Float64bits(min(gain, v.last)))
		if !v.quieted() {
			return
		}
		if err := v.x.volumesBack(); err != nil {
			dacLog("%s: its own volume didn't go back: %v", v.x.info.id, err)
		}
		v.rest.Store(v.want.Load())
	}
}

// giveUp has the driver use v's volumes no more, for err, until the DAC is
// plugged in again.
func (v *dacVolume) giveUp(err error) {
	v.failed = true
	for _, u := range v.units {
		_ = v.x.noVolume(dacUnitID{u.v.Interface, u.v.Unit}, err)
	}
}

// move sets the DAC to gain, and then the samples to what it doesn't do:
// in that order, neither step plays louder than the louder of the two
// volumes, as both go the same way. None at all is the samples' alone, as
// not every DAC has a mute, or goes as low as silence.
func (v *dacVolume) move(gain float64, do usbaudio.Control) error {
	rest := 0.0
	if gain > 0 {
		db := min(20*math.Log10(gain), 0)
		rest = 1
		for _, u := range v.units {
			if err := u.set(do, u.levels(db)); err != nil {
				return fmt.Errorf("output: the USB device's own volume: %w", err)
			}
			rest = min(rest, u.rest(db))
		}
	}
	v.rest.Store(math.Float64bits(rest))
	v.last = gain
	return nil
}

// decibels are levels in dB, for the log.
func decibels(levels []usbaudio.Level) []float64 {
	out := make([]float64, len(levels))
	for i, l := range levels {
		out[i] = l.DB()
	}
	return out
}
