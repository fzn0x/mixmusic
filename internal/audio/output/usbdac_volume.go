package output

// The volume of a USB DAC of its own, as MixMusic's own driver plays it
// (#1209, usbdac.go): where the DAC has one that works, it turns the DAC
// down by MixMusic's volume times Android's media volume, and the samples
// reach the DAC as they are at any volume. A DAC with none, or whose own
// doesn't work, plays samples the driver turned down (phoneStream's media).
//
// Samples as they are, on a DAC that isn't turned down, play at full scale.
// So the driver never takes the DAC's level for granted, as some go back to
// their loudest at a new rate or at the first packets: it sets it before
// each stream, sends the DAC silence, sets it again once the DAC played
// some, and sends samples once the DAC, as it plays, tells its level. It
// looks at the level for as long as the stream plays. What the DAC plays
// too loud by, the samples are turned down by.
//
// The level the DAC was found at is the loudest it plays: at full volume
// it plays as loud as the driver found it, as Android played it, and never
// louder. That level goes back before the driver lets the DAC go, as
// Android's own driver leaves a DAC at the level it finds: other apps would
// play as quiet as MixMusic last did, until the DAC is plugged in again.
// So that a MixMusic that is killed doesn't take its own level for the
// DAC's the next time, the found one is on disk before the first change
// (restore.go).
//
// A DAC with a knob, or buttons, may turn its own level down as it plays.
// That's the user's: the driver has it as much lower at every volume after,
// and as it gives the level back, as it would be had the samples played the
// volume. It doesn't let the DAC go above the volume asked for, which it
// can't tell from a DAC that turned itself up.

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
	"github.com/fzn0x/mixmusic/internal/audio/usbaudio/usbfs"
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
// one that glides to a level tells those on the way. levelChecks are how
// long after a stream opened, or the volume moved, each after the one
// before, it looks at the levels again, and the last how often from then
// on. Tests shorten them.
var (
	levelSettle = 30 * time.Millisecond
	levelChecks = []time.Duration{100 * time.Millisecond, 400 * time.Millisecond, time.Second}
)

const levelReads = 4

// leastStep and mostStep are the steps of a DAC's volume, in 1/256 dB, that
// the driver tries above its quietest level, for the first that isn't its
// quietest: some work in coarser ones than they tell.
const (
	leastStep = 128
	mostStep  = 8 * 256
)

// maxResets is how many times a stream sets a DAC's level again that the
// DAC turned up by itself, before the samples play the volume.
const maxResets = 2

var (
	// errDACMuted is why the driver leaves the volume of a DAC alone that
	// was found muted, or at silence: it has no level to play up to.
	errDACMuted = errors.New("output: the USB device's own volume is muted")
	// errDACResets is why it leaves alone one that doesn't stay where it's
	// set.
	errDACResets = errors.New("output: the USB device turns its own volume up by itself")
	// errDACKnown is why it leaves alone one known not to work.
	errDACKnown = errors.New("output: the USB device's own volume is known not to work")
)

// usbModel is a DAC's idVendor and idProduct.
type usbModel struct{ vendor, product int }

// badVolumes are the DACs whose own volume the driver doesn't touch, as
// what they tell of it isn't so, as Linux knows them.
var badVolumes = map[usbModel]bool{
	// The firmware locks up at a request to it: KEF X300A, Arcam rPAC;
	// or once it's at its quietest: Dell's docks with an ALC4020.
	{0x27ac, 0x1000}: true, {0x25c4, 0x0003}: true, {0x0bda, 0x4014}: true,
	// It turns down some of the channels alone: Audient iD14, iD14 MkII and
	// iD24, whose left output stays at 0 dB.
	{0x2708, 0x0002}: true, {0x2708, 0x0008}: true, {0x2708, 0x000d}: true,
	// It's too loud or silent: Plantronics GameCom 780.
	{0x047f, 0xc010}: true,
	// Its levels aren't in 1/256 dB, or its range isn't its own: Bose
	// Companion 5 and SoundLink Revolve+, Sennheiser PC 8, ASUS's DAC by
	// ESS, C-Media's CM102-A+ and 102S+, JBL Pebbles, Hotone Pulze Mini.
	{0x05a7, 0x1020}: true, {0x05a7, 0x40fa}: true, {0x1395, 0x0025}: true, {0x0495, 0x3042}: true, {0x0d8c, 0x0103}: true,
	{0x05fc, 0x0231}: true, {0x84ef, 0x0082}: true,
}

// muteUnder are the levels below which a DAC is silent, though its range
// goes lower: Moondrop's Quark2 and JU Jiu, Huawei's CM-Q3, PDP's
// Riffmasters.
var muteUnder = map[usbModel]usbaudio.Level{
	{0x3302, 0x12db}: -14208, {0x31b2, 0x0111}: -10880, {0x12d1, 0x3a07}: -11264, {0x0e6f, 0x024a}: -2560, {0x0e6f, 0x0249}: -2560,
}

// dacUnitID names a volume of a DAC: the feature unit unit of its
// AudioControl interface iface.
type dacUnitID struct{ iface, unit int }

// dacUnit is a volume of a DAC the driver holds.
type dacUnit struct {
	v usbaudio.Volume
	r usbaudio.LevelRange
	// floor is the quietest level the driver sets, a step above the
	// quietest of the range, which is silence on many.
	floor usbaudio.Level
	// found are the levels it was found at, of each of v's channels, asked
	// those the driver asked for last, now those it told last, and told
	// those it told once it was where the driver set it: each nil where
	// nothing is known.
	found, asked, now, told []usbaudio.Level
	// db is what the driver turned it down by last, and turn how much
	// lower than that its own knob has each channel, at most 0, or nil.
	db   float64
	turn []float64
}

// floorOf returns the quietest level the driver sets a volume of range r of
// the DAC m to, step above its quietest.
func floorOf(r usbaudio.LevelRange, m usbModel, step int) usbaudio.Level {
	l := r.At(float64(int(r.Min())+max(r[0].Res, step)) / 256)
	if under, ok := muteUnder[m]; ok {
		l = max(l, under)
	}
	return l
}

// levels returns the levels of u that turn it down by db, at most 0, from
// those it was found at, less what its knob turned it down by: never
// louder than found, and at its floor where it doesn't go as low.
func (u *dacUnit) levels(db float64) []usbaudio.Level {
	out := u.plain(db)
	for i, turn := range u.turn {
		switch {
		case math.IsInf(turn, -1):
			out[i] = usbaudio.Silence
		case turn < 0:
			out[i] = min(u.r.At(max(u.found[i].DB()+turn+db, u.floor.DB())), u.found[i])
		}
	}
	return out
}

// plain returns levels of db with the knob left out.
func (u *dacUnit) plain(db float64) []usbaudio.Level {
	out := make([]usbaudio.Level, len(u.found))
	for i, found := range u.found {
		if db >= 0 {
			// As found, whether or not it is one of the range's steps.
			out[i] = found
			continue
		}
		out[i] = min(u.r.At(max(found.DB()+db, u.floor.DB())), found)
	}
	return out
}

// rest returns the gain, at most 1, that the samples need so that u, at
// the levels it's at now, plays no louder than turned down by db: 0 for
// none, -Inf dB.
func (u *dacUnit) rest(db float64) float64 {
	over := 0.0
	for i, now := range u.now {
		want := u.found[i].DB() + db
		if u.turn != nil {
			want += u.turn[i]
		}
		if by := now.DB() - want; by > tooLoud.DB() {
			over = max(over, by)
		}
	}
	return math.Pow(10, -over/20)
}

// again reports whether a request that failed for err is worth another:
// not where the DAC didn't answer, which takes as long again, or is gone.
func again(err error) bool {
	return err != nil && !errors.Is(err, errDeviceGone) && !errors.Is(err, errDACStopped) && !errors.Is(err, usbfs.ETIMEDOUT)
}

// read reads the levels u is at, once more where the DAC refused.
func (u *dacUnit) read(do usbaudio.Control) ([]usbaudio.Level, error) {
	now, err := u.v.Levels(do)
	if again(err) {
		now, err = u.v.Levels(do)
	}
	return now, err
}

// move turns u down by db, and by what its knob turned it down by, up to
// now. It reports whether that changed.
func (u *dacUnit) move(do usbaudio.Control, db float64) (turned bool, err error) {
	if u.told != nil {
		// A DAC that doesn't tell its level fails to set.
		if now, err := u.read(do); err == nil {
			turned = u.knob(do, now)
		}
	}
	u.db = db
	return turned, u.set(do, u.levels(db))
}

// set sets u to levels, unless they're those asked for last, and reads what
// the DAC made of them. It tries once more where the DAC refused.
func (u *dacUnit) set(do usbaudio.Control, levels []usbaudio.Level) error {
	if slices.Equal(u.asked, levels) {
		return nil
	}
	u.asked, u.now, u.told = nil, nil, nil
	err := u.v.SetLevels(do, levels)
	if again(err) {
		err = u.v.SetLevels(do, levels)
	}
	if err != nil {
		return err
	}
	for n := range levelReads {
		if n > 0 {
			time.Sleep(levelSettle)
		}
		now, err := u.read(do)
		if err != nil {
			// It takes levels, and doesn't tell them: nothing says it
			// did as asked.
			u.now = nil
			return err
		}
		u.now = now
		if !louder(now, levels) {
			break
		}
	}
	u.asked = levels
	if alike(u.now, levels) {
		u.told = u.now
	}
	return nil
}

// liftFloor sets u to its floor, and raises that by a step twice as wide
// each time the DAC then is at its quietest: it works in coarser steps than
// it tells.
func (u *dacUnit) liftFloor(do usbaudio.Control, m usbModel) error {
	for step := leastStep; ; step *= 2 {
		u.floor = floorOf(u.r, m, step)
		levels := u.levels(math.Inf(-1))
		if err := u.set(do, levels); err != nil {
			return err
		}
		silent := false
		for i, now := range u.now {
			silent = silent || now <= u.r.Min() && levels[i] > u.r.Min()
		}
		if !silent || step >= mostStep {
			return nil
		}
	}
}

// louder reports whether one of a is louder than that of b by more than
// tooLoud.
func louder(a, b []usbaudio.Level) bool {
	for i := range a {
		if int(a[i]) > int(b[i])+int(tooLoud) {
			return true
		}
	}
	return false
}

// alike reports whether a and b are the same levels, but for a DAC's
// rounding.
func alike(a, b []usbaudio.Level) bool {
	return len(a) == len(b) && !louder(a, b) && !louder(b, a)
}

// knob reports whether u, which tells now, was turned by its own knob since
// the driver set it, and has the levels after as much lower: it stays at
// others than those it told, no louder than the driver turned it down to.
func (u *dacUnit) knob(do usbaudio.Control, now []usbaudio.Level) bool {
	plain := u.plain(u.db)
	if u.told == nil || alike(now, u.told) || louder(now, plain) {
		return false
	}
	// Not on its way, as one that glides?
	time.Sleep(levelSettle)
	if again, err := u.read(do); err != nil || !slices.Equal(again, now) {
		return false
	}
	was := u.turn
	u.turn = nil
	if !alike(now, plain) {
		u.turn = make([]float64, len(now))
		for i, l := range now {
			switch {
			case l == usbaudio.Silence:
				u.turn[i] = math.Inf(-1)
			case was != nil && !math.IsInf(was[i], -1) && u.told[i] <= u.floor:
				// The floor held the DAC above where the knob had it.
				u.turn[i] = min(was[i]+l.DB()-u.told[i].DB(), 0)
			default:
				u.turn[i] = min(l.DB()-plain[i].DB(), 0)
			}
		}
	}
	u.asked, u.now, u.told = now, now, now
	return true
}

// giveBack sets u to the levels it was found at, less what its own knob
// turned it down by since, unless it's there.
func (u *dacUnit) giveBack(do usbaudio.Control) error {
	now, err := u.read(do)
	if errors.Is(err, errDeviceGone) || errors.Is(err, usbfs.ETIMEDOUT) {
		return err
	}
	if err == nil {
		u.knob(do, now)
		if back := u.levels(0); slices.Equal(now, back) {
			u.asked, u.now, u.told = back, now, now
			return nil
		}
	}
	u.asked, u.db = nil, 0
	return u.set(do, u.levels(0))
}

// volumeControl makes the request s to a volume of x's DAC, as a
// usbaudio.Control.
func (x *dacHold) volumeControl(s usbaudio.Setup, data []byte) ([]byte, error) {
	b, err := controlWithin(x.ctl, s, data, volumeTimeout)
	return b, usbErr(err)
}

// ownVolume returns the volume of its own that x's DAC plays a stream of c
// at, for open once the stream is ready, or why there's none to use:
// usbaudio.ErrNoVolume where the DAC has none, or one that doesn't move;
// errDACKnown; errDACMuted; or the error of a request that failed, as some
// devices list a volume and refuse what's asked of it. What failed isn't
// tried again until the DAC is plugged in again. The DAC then is at the
// levels it was found at. It is for before the stream changes anything of
// the DAC, as some go back to a level of their own then: those it's found
// at are read here, and on disk.
func (x *dacHold) ownVolume(c dacChoice) (*dacVolume, error) {
	v, err := x.findVolume(c)
	if err != nil {
		if errors.Is(err, errDeviceGone) {
			return nil, err
		}
		// A volume a stream before played at, or a MixMusic that was
		// killed, may have the DAC turned down; or one before didn't go
		// back as the driver let the DAC go.
		for _, vol := range c.fn.Volumes(c.alt) {
			id := dacUnitID{vol.Interface, vol.Unit}
			if found := x.foundBefore(vol); found != nil && x.units[id] == nil {
				x.units[id] = &dacUnit{v: vol, found: found}
			}
		}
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
	if badVolumes[x.model()] {
		return nil, errDACKnown
	}
	v := &dacVolume{x: x, wake: make(chan struct{}, 1), stop: make(chan struct{}), done: make(chan struct{})}
	for _, vol := range vols {
		id := dacUnitID{vol.Interface, vol.Unit}
		if err := x.tried[id]; err != nil {
			return nil, err
		}
		u, err := x.unit(id, vol)
		if err == nil {
			err = u.muted(x.volumeControl)
		}
		if err != nil {
			return nil, x.noVolume(id, err)
		}
		v.units = append(v.units, u)
	}
	x.keepVolumes()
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

// unit returns the volume id, vol, of x's DAC, read once while x holds the
// DAC: its range, and the levels it was found at, which are those on disk
// where a MixMusic that was killed left the DAC at its own. Those it keeps
// even where the rest fails, for volumesBack to give back.
func (x *dacHold) unit(id dacUnitID, vol usbaudio.Volume) (*dacUnit, error) {
	u := x.units[id]
	if u == nil {
		u = &dacUnit{v: vol, found: x.foundBefore(vol)}
		if u.found != nil {
			x.units[id] = u
		}
		now, err := u.read(x.volumeControl)
		if err != nil {
			return nil, err
		}
		u.asked, u.now = now, now
		if u.found == nil {
			u.found = now
		}
		x.units[id] = u
	} else if u.told != nil {
		// Its knob may have turned it since the stream before; one that
		// doesn't tell its level says so to open.
		if now, err := u.read(x.volumeControl); err == nil {
			u.knob(x.volumeControl, now)
		}
	}
	if u.r == nil {
		r, err := vol.Range(x.volumeControl)
		if err != nil {
			return nil, err
		}
		u.r, u.floor = r, floorOf(r, x.model(), leastStep)
		if floor, ok := x.floors[id]; ok {
			u.floor = floor
		}
	}
	return u, nil
}

// muted returns errDACMuted where u is muted, or was found at silence.
func (u *dacUnit) muted(do usbaudio.Control) error {
	if slices.Contains(u.found, usbaudio.Silence) {
		return errDACMuted
	}
	if len(u.v.Mutes) > 0 {
		if muted, err := u.v.Muted(do); err == nil && slices.Contains(muted, true) {
			return errDACMuted
		}
	}
	return nil
}

// model returns the model of x's DAC.
func (x *dacHold) model() usbModel { return usbModel{x.info.vendor, x.info.product} }

// usbRecord returns the record of x's DAC, of no volume yet.
func (x *dacHold) usbRecord() *usbRecord {
	return &usbRecord{Path: x.info.path, Boot: x.boot, Vendor: x.info.vendor, Product: x.info.product, Config: x.config.Value,
		Control: slices.Clone(x.control), Had: slices.Clone(x.had)}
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

// keepVolumes keeps the levels x's volumes go back to on disk, until
// volumesBack gives them back.
func (x *dacHold) keepVolumes() {
	r := x.usbRecord()
	for _, u := range x.sortedUnits() {
		r.Volumes = append(r.Volumes, usbVolumeRecord{Interface: u.v.Interface, Unit: u.v.Unit, Levels: u.levels(0)})
	}
	if had, ok := x.records.record(x.info.id); ok && reflect.DeepEqual(had.USB, r) {
		return
	}
	if err := x.records.put(deviceRecord{Device: x.info.id, USB: r}); err != nil {
		// A kill now leaves the DAC at MixMusic's level: the next start
		// can't give it back.
		dacLog("%s: the levels it had weren't kept: %v", x.info.id, err)
	}
}

// sortedUnits returns x's volumes, by their numbers.
func (x *dacHold) sortedUnits() []*dacUnit {
	return slices.SortedFunc(maps.Values(x.units), func(a, b *dacUnit) int {
		return (a.v.Interface-b.v.Interface)<<8 + a.v.Unit - b.v.Unit
	})
}

// volumesBack gives x's volumes back their levels (giveBack), once: what
// their own knob does after is the user's; those its record holds too, as
// a MixMusic that was killed left them. It forgets them, and takes them out
// of the record once they have them, which stays for the claim until the
// DAC is given back (handBack); it forgets the record once the DAC is
// gone, whose levels went with its power.
func (x *dacHold) volumesBack() error {
	r, ok := x.records.record(x.info.id)
	mine := ok && r.USB.same(x.usbRecord())
	if mine {
		x.recordVolumes(r.USB)
	}
	if len(x.units) == 0 {
		return nil
	}
	gone, err := x.levelsBack()
	switch {
	case err != nil:
		return err
	case gone:
		x.records.drop(x.info.id)
	case mine && len(r.USB.Volumes) > 0:
		// A copy: the keeper's own record is read beside.
		u := *r.USB
		u.Volumes = nil
		r.USB = &u
		_ = x.records.put(r)
	}
	clear(x.units)
	return nil
}

// levelsBack gives x's volumes back their levels, and reports whether the
// DAC is gone, whose levels went with its power: no error then.
func (x *dacHold) levelsBack() (gone bool, err error) {
	var errs []error
	for _, u := range x.sortedUnits() {
		if err := u.giveBack(x.volumeControl); err != nil {
			if errors.Is(err, errDeviceGone) {
				return true, nil
			}
			errs = append(errs, err)
		}
	}
	return false, errors.Join(errs...)
}

// dacVolume is the volume of its own a DAC plays a stream at. A goroutine
// of its own sets it, as each request may wait on the DAC: the stream asks
// for a gain (ask), and turns its samples down by what the DAC doesn't
// (samples).
type dacVolume struct {
	x *dacHold
	// units are the volumes that turn it down, together, for each output,
	// and stream the stream that plays at them.
	units  []*dacUnit
	stream *dacStream
	// want is the gain asked for last, and rest the gain the samples need
	// now, 1 while the DAC does it all: their bits. failing is set once the
	// DAC's volume failed as it played: the samples then play want
	// themselves, but no louder than rest. stuck is set once the DAC
	// didn't take the level it was found at back while it plays: the stream
	// has to open again without v (phoneStream's check).
	want, rest     atomic.Uint64
	failing, stuck atomic.Bool
	// reads counts the periods samples was read for, which quieted waits
	// on.
	reads atomic.Int64
	// wake holds a token once want changed; stop closes to end run, which
	// closes done, where running is set.
	wake       chan struct{}
	stop, done chan struct{}
	running    bool
	// last is the gain the DAC took last, resets how many times it turned
	// itself up, and missed is set while it didn't answer the last look at
	// its levels. They're run's, once it runs.
	last   float64
	resets int
	missed bool
}

// open sets the DAC to gain, before the stream's first samples, and starts
// to follow what ask asks for, until close. It has the stream send silence
// until the DAC told its level as it played it. The first time since the
// DAC was plugged in, it tries whether the volume works, by moving it.
// Where the DAC refuses, the stream has to open again, without v: the DAC
// may refuse only while it plays, and takes its level back once it doesn't
// (ownVolume). An error that wraps errDACStalled is the stream's, not the
// volume's.
func (v *dacVolume) open(gain float64) error {
	v.want.Store(math.Float64bits(gain))
	if err := v.start(gain); err != nil {
		if !errors.Is(err, errDeviceGone) && !errors.Is(err, errDACStalled) {
			v.giveUp(err)
		}
		return err
	}
	v.running = true
	go v.run()
	return nil
}

func (v *dacVolume) start(gain float64) error {
	do := v.x.volumeControl
	for _, u := range v.units {
		id := dacUnitID{u.v.Interface, u.v.Unit}
		if _, ok := v.x.tried[id]; !ok {
			u.asked, u.now, u.told = nil, nil, nil
			if err := u.v.Try(do, u.r); err != nil {
				return err
			}
			if err := u.liftFloor(do, v.x.model()); err != nil {
				return err
			}
			v.x.tried[id], v.x.floors[id] = nil, u.floor
			dacLog("%s has a volume of its own, unit %d, from %.2f to %.2f dB, found at %v, used from %.2f dB", v.x.info.id, id.unit,
				u.r.Min().DB(), u.r.Max().DB(), decibels(u.found), u.floor.DB())
		}
	}
	// Set whatever it was asked last: a DAC may go back to a level of its
	// own as the stream changes its rate or alt setting, and once more as
	// it plays its first packets, when it may tell the level set and not
	// play at it.
	if err := v.set(gain, do); err != nil {
		return err
	}
	v.stream.start()
	if err := v.stream.flowing(); err != nil {
		return err
	}
	if err := v.set(gain, do); err != nil {
		return err
	}
	// The music waits for a look that finds the DAC where it was set.
	for {
		if err := v.stream.flowing(); err != nil {
			return err
		}
		resets := v.resets
		if err := v.check(do); err != nil || v.resets == resets {
			return err
		}
	}
}

// set is move, whatever the DAC was asked last. What it's at now is no
// knob's: the stream may have had it go back to a level of its own.
func (v *dacVolume) set(gain float64, do usbaudio.Control) error {
	for _, u := range v.units {
		u.asked, u.told = nil, nil
	}
	return v.move(gain, do)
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
// DAC plays the whole volume, and none at once for no volume, before the
// DAC did anything. The stream reads it once before each period it writes.
func (v *dacVolume) samples() float64 {
	v.reads.Add(1)
	want := math.Float64frombits(v.want.Load())
	failing := v.failing.Load()
	rest := math.Float64frombits(v.rest.Load())
	switch {
	case want == 0:
		return 0
	case failing:
		return min(rest, want)
	}
	return rest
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
	if v.running {
		close(v.stop)
		<-v.done
	}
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
// asked for meanwhile passed over, and looks at its levels after, for as
// long as the stream plays (levelChecks).
func (v *dacVolume) run() {
	defer close(v.done)
	left := levelChecks
	look := time.NewTimer(left[0])
	defer look.Stop()
	for !v.failing.Load() {
		var err error
		select {
		case <-v.stop:
			return
		case <-v.wake:
			err = v.move(math.Float64frombits(v.want.Load()), v.control)
			left = levelChecks
		case <-look.C:
			resets := v.resets
			if err = v.check(v.control); v.missed || v.resets > resets {
				left = levelChecks
			} else if len(left) > 1 {
				left = left[1:]
			}
		}
		look.Reset(left[0])
		// One that is gone, or stopped, ends the stream, or says so
		// itself.
		if err != nil && !errors.Is(err, errDeviceGone) && !errors.Is(err, errDACStopped) {
			v.fail(err)
		}
	}
}

// fail has the samples play the volume from here on, for err, and gives the
// DAC its level back once the louder ones written before played out: a
// stream that ends before leaves that to letGoHeld, or to the next.
func (v *dacVolume) fail(err error) {
	v.giveUp(err)
	// Turned down as the DAC still is, they don't go above that until the
	// DAC is back up.
	v.rest.Store(math.Float64bits(v.last))
	v.failing.Store(true)
	if !v.quieted() {
		return
	}
	if err := v.x.volumesBack(); err != nil {
		dacLog("%s: its own volume didn't go back as it plays: %v", v.x.info.id, err)
		v.stuck.Store(true)
		return
	}
	v.rest.Store(math.Float64bits(1))
}

// giveUp has the driver use v's volumes no more, for err, until the DAC is
// plugged in again.
func (v *dacVolume) giveUp(err error) {
	for _, u := range v.units {
		_ = v.x.noVolume(dacUnitID{u.v.Interface, u.v.Unit}, err)
	}
}

// move sets the DAC to gain, and then the samples to what it doesn't do:
// in that order, neither step plays louder than the louder of the two
// volumes, as both go the same way. None at all is the samples' alone, as
// not every DAC has a mute, or goes as low as silence.
func (v *dacVolume) move(gain float64, do usbaudio.Control) error {
	db := decibelsOf(gain)
	for _, u := range v.units {
		turned, err := u.move(do, db)
		if turned {
			v.x.keepVolumes()
		}
		if err != nil {
			return fmt.Errorf("output: the USB device's own volume: %w", err)
		}
	}
	v.last = gain
	v.makeUp()
	return nil
}

// makeUp sets the samples to what the DAC, at its levels now, doesn't do of
// the last gain.
func (v *dacVolume) makeUp() {
	rest := 1.0
	for _, u := range v.units {
		rest = min(rest, u.rest(decibelsOf(v.last)))
	}
	v.rest.Store(math.Float64bits(rest))
}

// check reads the DAC's levels. The samples make up for one that is still on
// its way to a level; one that turned itself up, louder than asked, is set
// to what was asked again, the samples turned down first, and fails v after
// maxResets times; one its own knob turned down stays there. A DAC that doesn't answer once, as it plays, is
// looked at again before it fails v.
func (v *dacVolume) check(do usbaudio.Control) error {
	for _, u := range v.units {
		now, err := u.read(do)
		if errors.Is(err, usbfs.ETIMEDOUT) && v.running && !v.missed {
			v.missed = true
			return nil
		}
		if err != nil {
			return fmt.Errorf("output: the USB device's own volume, as it plays: %w", err)
		}
		switch {
		case louder(now, u.now) && louder(now, u.plain(u.db)):
			dacLog("%s went to %v by itself, from %v", v.x.info.id, decibels(now), decibels(u.asked))
			u.now = now
			v.makeUp()
			// To the volume asked, not where its knob had turned it down
			// to: it may be the knob, turned up again and past that.
			turned := u.turn != nil
			u.asked, u.turn = nil, nil
			if err := u.set(do, u.plain(u.db)); err != nil {
				return fmt.Errorf("output: the USB device's own volume, set again: %w", err)
			}
			if turned {
				v.x.keepVolumes()
			}
			if v.resets++; v.resets > maxResets {
				return errDACResets
			}
		case u.knob(do, now):
			dacLog("%s was turned to %v by its own knob", v.x.info.id, decibels(now))
			v.x.keepVolumes()
		default:
			if u.told == nil && !louder(now, u.asked) && (alike(now, u.asked) || slices.Equal(now, u.now)) {
				u.told = now
			}
			u.now = now
		}
		v.makeUp()
	}
	v.missed = false
	return nil
}

// decibelsOf returns gain, from 0 to 1, in dB: at most 0, and -Inf for none.
func decibelsOf(gain float64) float64 { return min(20*math.Log10(gain), 0) }

// decibels are levels in dB, for the log.
func decibels(levels []usbaudio.Level) []float64 {
	out := make([]float64, len(levels))
	for i, l := range levels {
		out[i] = l.DB()
	}
	return out
}
