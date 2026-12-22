package app

// The output device: which of this computer's audio devices MixMusic's own
// player plays on, as Settings › Playback, the player bar and the mini
// player choose it, and what the windows hear when the device chosen goes
// away and comes back.

import (
	"context"
	"errors"
	"sync"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/audio/output"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// OutputDevice is an audio output device of this computer.
type OutputDevice struct {
	// ID is the system's ID of the device, which the settings keep.
	ID string
	// Name is what the system calls it.
	Name string
	// Default is set on the device the system plays on by default, where
	// the system tells which it is.
	Default bool
}

// outputState is the output device the engine plays on.
type outputState struct {
	mu sync.Mutex
	// chosen is the device the settings chose, as the engine opens it next;
	// fallback is set while the engine plays on the system's default device
	// as chosen isn't there, or can't play.
	chosen   settings.OutputDevice
	fallback bool
	watchers []*func(note string)
	// excl is what the app keeps of exclusive mode (exclusive.go).
	excl exclusiveState
	// work opens the engine's output again as the device changes, beside
	// the settings (outputwork.go); opened is the device it last had the
	// engine open, under mu.
	work   outputWork
	opened settings.OutputDevice
}

// errNoOutputs is why no output device can be listed: the system has no
// audio output MixMusic can play on.
func errNoOutputs() error { return errors.New(locales.OutputNoOutputs()) }

// OutputDevices lists this computer's audio output devices, sorted by
// name, the default one marked, and, while Exclusive mode is on, those
// only a stream to itself plays on: each of Linux's cards' raw devices.
func (p *Player) OutputDevices(ctx context.Context) ([]OutputDevice, error) {
	if list := p.a.opts.OutputDevices; list != nil {
		return list()
	}
	return systemOutputs(p.a.exclusiveAsked())
}

// systemOutputs lists the system's audio output devices, and, for
// exclusive, those only a stream to itself plays on.
func systemOutputs(exclusive bool) ([]OutputDevice, error) {
	found, err := output.DevicesFor(exclusive)
	switch {
	case errors.Is(err, output.ErrNoDevice):
		return nil, nil
	case errors.Is(err, output.ErrUnsupported):
		return nil, errNoOutputs()
	case err != nil:
		return nil, err
	}
	devices := make([]OutputDevice, len(found))
	for i, d := range found {
		devices[i] = OutputDevice{ID: d.ID, Name: d.Name, Default: d.Default}
	}
	return devices, nil
}

// OnOutputDevices has fn told, on the main thread, each time an audio
// output device is plugged in or out, where the system tells it: on
// Android, as a USB DAC, which Android 14 and later play to bit-perfect
// (#1198), or MixMusic's own driver (#1209), for the windows to list the
// devices again. It returns how to stop.
func (a *App) OnOutputDevices(fn func()) (cancel func()) { return output.WatchDevices(fn) }

// OutputFallback reports whether MixMusic plays on the system's default
// device in place of the one chosen, which isn't there or can't play, as
// the engine found when it last played.
func (p *Player) OutputFallback() bool {
	o := &p.a.output
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.fallback
}

// OnOutputDevice has fn told, from any goroutine, a note for the user when
// the engine stops playing on the device chosen, as it went away, and when
// it plays there again. It returns how to stop.
func (a *App) OnOutputDevice(fn func(note string)) (cancel func()) {
	o := &a.output
	o.mu.Lock()
	defer o.mu.Unlock()
	p := &fn
	o.watchers = append(o.watchers, p)
	return func() {
		o.mu.Lock()
		defer o.mu.Unlock()
		for i, w := range o.watchers {
			if w == p {
				o.watchers = append(o.watchers[:i:i], o.watchers[i+1:]...)
				return
			}
		}
	}
}

// applyOutput has the engine play on the device of the settings s, on the
// outputs of an ASIO driver it names, and to itself while s plays
// exclusively (exclusive.go): an output that plays opens again so, from
// where the track was, once, beside the caller, which doesn't wait for the
// device (outputwork.go). The device and whether it plays alone change
// together, so that no output opens on the new device as the old one
// played, as an ASIO driver given up for a device with Exclusive mode off
// would, to itself (#928). The windows hear the change as it's asked for,
// and again once the output opened.
func (a *App) applyOutput(e *audio.Engine, s settings.Settings) {
	d, on := s.OutputDevice, s.PlaysExclusive()
	o := &a.output
	o.mu.Lock()
	moved := !sameOutput(o.chosen, d)
	o.chosen = d
	if moved {
		o.fallback = false
	}
	changed := o.excl.on != on
	o.excl.on = on
	o.excl.asked = settings.ExclusiveModes && s.ExclusiveMode
	if changed || o.excl.key.device != d.ID || o.excl.key.first != d.FirstOutput {
		o.excl.told = nil
	}
	fns := o.excl.watchers
	o.mu.Unlock()
	if changed {
		tell(fns)
	}
	if !changed && !moved {
		return
	}
	o.work.do(func() { a.settleOutput(e) })
}

// settleOutput has the engine play on the device chosen, and to itself
// while the app says so, as they are when it runs: on outputWork, after
// choices made since it was asked for, from any goroutine, in any order.
// SetExact opens the output again as it changes; else the output opens
// again when the device differs from the one it last opened on.
func (a *App) settleOutput(e *audio.Engine) {
	o := &a.output
	o.mu.Lock()
	d, on := o.chosen, o.excl.on
	opened := o.opened
	o.opened = d
	o.mu.Unlock()
	if !e.SetExact(on) && !sameOutput(opened, d) {
		e.ReopenOutput()
	}
	o.mu.Lock()
	fns := o.excl.watchers
	o.mu.Unlock()
	tell(fns)
}

// chosenOutput returns the device the engine opens.
func (a *App) chosenOutput() settings.OutputDevice {
	o := &a.output
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.chosen
}

// outputMoved hears from an output that asked for the device chosen
// whether it plays on the default device in its place, and tells the
// windows when that changes, unless the user chose another device since.
func (a *App) outputMoved(chosen settings.OutputDevice, fallback bool) {
	o := &a.output
	o.mu.Lock()
	if !sameOutput(o.chosen, chosen) || o.fallback == fallback {
		o.mu.Unlock()
		return
	}
	o.fallback = fallback
	fns := o.watchers
	o.mu.Unlock()
	note := outputNote(chosen.Name, fallback)
	if fallback && chosen.PlaysASIO() {
		note = asioNote(chosen)
	}
	for _, fn := range fns {
		(*fn)(note)
	}
}

// outputNote tells the user that the device of the name went away, and the
// system's default device plays, or that it plays again.
func outputNote(name string, fallback bool) string {
	switch {
	case fallback && name == "":
		return locales.OutputGoneUnnamed()
	case fallback:
		return locales.OutputGone(name)
	case name == "":
		return locales.OutputBackUnnamed()
	}
	return locales.OutputBack(name)
}
