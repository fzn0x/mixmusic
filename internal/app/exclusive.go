package app

// Exclusive mode (#658, #659): MixMusic's own player takes the output
// device chosen to itself, on Windows, macOS and Linux, and a USB DAC on
// Android, bit-perfect, through Android 14 and later (#1198) or MixMusic's
// own driver (#1209), with its effects
// set aside, so that the tracks reach the device as they are, each at its
// own rate where the device takes it (#657). The engine opens its outputs so while the
// settings ask for it (startNativeWith), and the windows hear how the last
// one played: to itself, of which format, or shared, and why, which is
// kept for the device and the format it asked for, until either changes.

import (
	"path/filepath"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/audio/output"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// Exclusive is how MixMusic's own player plays on the output device while
// Exclusive mode is on, or an ASIO driver is chosen (#928).
type Exclusive struct {
	// On is set while the settings take the device chosen to itself:
	// Exclusive mode is on, and a device, not the system's default, is
	// chosen; or an ASIO driver is chosen, which plays so whatever the
	// switch says (settings.PlaysExclusive).
	On bool
	// Device is the device chosen.
	Device settings.OutputDevice
	// Told is set once an output on it told how it plays, as Mode says:
	// to itself, or shared, and why. Asked is the rate that output was
	// asked for, the track's.
	Told  bool
	Mode  output.Mode
	Asked int
	// Outputs is the outputs of the ASIO driver chosen, as an output on it
	// told them last, on any of its outputs, since MixMusic started: 0
	// before, and for other devices (#928).
	Outputs int
	// NotBack is the name of the USB DAC that Android didn't take back
	// once MixMusic's own driver let it go, "" for none (#1209): other
	// apps don't play to it until it's plugged in again. It's told
	// whatever the switch and the device chosen.
	NotBack string
}

// exclusiveState is what the app keeps of exclusive mode, in outputState.
type exclusiveState struct {
	// on is whether the outputs the engine opens take the device to
	// themselves; asked whether the switch is on, whatever the device,
	// which lists the devices only a stream to itself plays on; told the
	// Mode the last one told, of its device and the format it asked for,
	// key.
	on    bool
	asked bool
	told  *output.Mode
	key   exclusiveKey
	// outputs is the outputs of each ASIO driver, by its ID, as an output
	// told them last (asio.go).
	outputs map[string]int
	// watchers are told each time that changes; stopBack stops telling
	// them of a USB DAC Android didn't take back (followGivenBack).
	watchers []*func()
	stopBack func()
}

// exclusiveRecords is the file, in the data folder, that keeps what an
// output that has its device to itself changed on it, as on a Mac its rate
// and its format, while it plays (#659).
const exclusiveRecords = "exclusive-devices.json"

// keepExclusiveRecords has the outputs keep what they change on a device
// they have to themselves in the data folder dir, and gives the devices a
// run before left changed, as by a crash, back what they had.
func keepExclusiveRecords(dir string) {
	if settings.ExclusiveModes {
		output.KeepRecords(filepath.Join(dir, exclusiveRecords))
	}
}

// followGivenBack tells the windows each time Android doesn't take a USB DAC
// back from MixMusic's own driver, or takes it back at last (#1209), as
// Exclusive's NotBack says, until the app closes (stopGivenBack).
func (a *App) followGivenBack() {
	stop := output.WatchGivenBack(func() {
		o := &a.output
		o.mu.Lock()
		fns := o.excl.watchers
		o.mu.Unlock()
		tell(fns)
	})
	o := &a.output
	o.mu.Lock()
	o.excl.stopBack = stop
	o.mu.Unlock()
}

// stopGivenBack stops followGivenBack, as the app closes.
func (a *App) stopGivenBack() {
	o := &a.output
	o.mu.Lock()
	stop := o.excl.stopBack
	o.excl.stopBack = nil
	o.mu.Unlock()
	if stop != nil {
		stop()
	}
}

// exclusiveKey is the device, its outputs of an ASIO driver, and the
// format an output asked for: Mode is kept until any changes.
type exclusiveKey struct {
	device                      string
	first, bits, channels, rate int
}

// Exclusive returns how MixMusic's own player plays on the output device
// while Exclusive mode is on, or an ASIO driver is chosen (#928).
func (p *Player) Exclusive() Exclusive {
	o := &p.a.output
	o.mu.Lock()
	defer o.mu.Unlock()
	x := Exclusive{On: o.excl.on, Device: o.chosen, Outputs: o.excl.outputs[o.chosen.ID], NotBack: output.NotGivenBack()}
	if o.excl.on && o.excl.told != nil {
		x.Told, x.Mode, x.Asked = true, *o.excl.told, o.excl.key.rate
	}
	return x
}

// OnExclusive has fn told, from any goroutine, each time how MixMusic's
// own player plays on the device changes, as Exclusive tells it. It
// returns how to stop.
func (a *App) OnExclusive(fn func()) (cancel func()) {
	o := &a.output
	o.mu.Lock()
	defer o.mu.Unlock()
	p := &fn
	o.excl.watchers = append(o.excl.watchers, p)
	return func() {
		o.mu.Lock()
		defer o.mu.Unlock()
		for i, w := range o.excl.watchers {
			if w == p {
				o.excl.watchers = append(o.excl.watchers[:i:i], o.excl.watchers[i+1:]...)
				return
			}
		}
	}
}

// exclusiveAsked reports whether Exclusive mode's switch is on, whatever
// the device chosen: the devices listed then are those a stream to itself
// plays on too, as Linux's cards' raw devices.
func (a *App) exclusiveAsked() bool {
	o := &a.output
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.excl.asked
}

// exclusiveOutput reports whether the engine's next output takes the
// device chosen to itself.
func (a *App) exclusiveOutput() bool {
	o := &a.output
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.excl.on
}

// outputMode hears how an output of the engine, asked as opts, plays on
// the device chosen: it tells the engine, and keeps it, unless the user
// chose another device, or other outputs of an ASIO driver, since, and
// tells the windows when it changed. It keeps the outputs an ASIO driver
// told it has whatever was chosen since.
func (a *App) outputMode(chosen settings.OutputDevice, opts audio.OutputOptions, m output.Mode) {
	if opts.Played != nil {
		opts.Played(audio.Played{Exclusive: m.Exclusive, Bits: m.Bits, Float: m.Float, Rate: m.Rate, Channels: m.Channels,
			DeviceVolume: m.DeviceVolume})
	}
	o := &a.output
	o.mu.Lock()
	o.keepOutputs(chosen, m)
	if !sameOutput(o.chosen, chosen) || !o.excl.on {
		o.mu.Unlock()
		return
	}
	key := exclusiveKey{device: chosen.ID, first: chosen.FirstOutput, bits: opts.Bits, channels: opts.Channels, rate: opts.Rate}
	same := o.excl.told != nil && o.excl.told.Equal(m) && o.excl.key == key
	o.excl.told, o.excl.key = &m, key
	fns := o.excl.watchers
	o.mu.Unlock()
	if !same {
		tell(fns)
	}
}

// tell calls each of fns.
func tell(fns []*func()) {
	for _, fn := range fns {
		(*fn)()
	}
}
