package audio

// Exact playback (#658): while the output has its device to itself, as
// Windows' exclusive mode gives it, the engine plays the tracks' samples
// as they are. The effects are set aside, the output opens for the bits
// and the rate of the track that plays (#657), and the volume plays on the
// device where it has a volume of its own, so that the engine's stays at
// full scale.

import (
	"time"
)

// OutputOptions are what the engine asks of an output it starts.
type OutputOptions struct {
	// Channels is what the engine asks for: 6 for 5.1 surround, which
	// the output plays where the device has six channels, else 2.
	Channels int
	// Render is called for each period of the device, with the channels
	// of its frames, interleaved: 2 or 6, which may change as the device
	// does.
	Render func(out []float32, channels int)
	// Failed is called when the output stops of itself.
	Failed func(error)
	// Bits is the bits of a sample of the track the active deck plays, as
	// its file holds them, while SetExact is on: 0 while they aren't
	// known, or for floating-point samples, or a codec's whose samples
	// have none.
	Bits int
	// Rate is the rate of what Render makes, in Hz: Rate, or, while
	// SetExact is on, the rate of the track the active deck plays, as its
	// file tells it, which Played's Rate may tell the output plays at in
	// its place (rate.go).
	Rate int
	// Gain is the gain of the volume now, for an output that plays it on
	// its device (VolumeOnDevice).
	Gain float64
	// Played is told what the output plays, as it starts and each time
	// that changes, from the output's goroutines, before render plays it.
	Played func(Played)
}

// OutputOpener starts an output as OutputOptions ask.
type OutputOpener func(OutputOptions) (Output, error)

// Played is what an output plays, as it tells the engine.
type Played struct {
	// Exclusive is set while the output has its device to itself: what
	// the engine renders reaches the device as it is, in samples of
	// Bits, floating-point while Float.
	Exclusive bool
	Bits      int
	Float     bool
	// Rate is the rate the output plays at, in Hz, which Render then
	// makes: the one OutputOptions asked for, or another the device takes
	// in its place. 0 tells nothing of it.
	Rate int
	// Channels is the channels the device plays: 2 or 6.
	Channels int
	// DeviceVolume is set while the device plays the volume itself, as
	// VolumeOnDevice sets it: the engine's stays at full scale.
	DeviceVolume bool
}

// VolumeOnDevice is an output that plays the volume on its device while
// it tells Played's DeviceVolume.
type VolumeOnDevice interface {
	// SetDeviceVolume sets the gain of the volume, from 0 to 1: at each
	// change, whether the device plays it now or not, as an output may
	// have its device to itself only later, and opens it at that gain.
	// It must not block.
	SetDeviceVolume(gain float64)
}

// SetExact has the engine play the tracks' samples as they are, or not,
// for an output that has its device to itself: the equalizer and the
// stages after it, the levelling, Even loudness and Automix's filters are
// set aside, and the output opens for the bits and the rate of each track,
// again when a track of other bits or another rate plays, after what it
// holds played out (rate.go). The speed, Skip silence, the sound mood and
// the crossfade are the player's to set aside. An output that plays opens
// again with it, at Rate once off. It reports whether it changed, and so
// opened again an output that plays.
func (e *Engine) SetExact(on bool) (changed bool) {
	e.mu.Lock()
	changed = e.exact != on
	e.exact = on
	if changed {
		// The decks decode for the rate the output will play at.
		e.retune()
	}
	e.mu.Unlock()
	if changed {
		e.restartOutput(true)
	}
	return changed
}

// outputOptions are what the engine asks of the output it starts now.
// Under mu.
func (e *Engine) outputOptions() OutputOptions {
	o := OutputOptions{
		Channels: e.outputChannels(),
		Render:   e.render,
		Failed:   e.outputFailed,
		Gain:     e.curve.Gain(e.vol),
		Played:   e.outputPlays,
		Rate:     Rate,
	}
	if d := e.decks[e.active]; e.exact && d != nil {
		if f, ready := d.format(); ready {
			o.Bits = bitsOf(f)
			if f.SampleRate > 0 {
				o.Rate = f.SampleRate
			}
		}
	}
	return o
}

// bitsOf is the bits of a sample a file holds, as an output takes them: 0
// for floating-point samples, and for a codec's whose samples have none.
func bitsOf(f Format) int {
	if f.Float {
		return 0
	}
	return f.BitDepth
}

// formatWait is how long a play waits for the file of the track to tell
// its bits and its rate before the output opens, while exact: a file on
// the computer tells them at once, a stream as its headers come.
const formatWait = 500 * time.Millisecond

// awaitFormat waits, while exact, until the active deck read the headers
// of its file, for formatWait at most, so that the output opens for its
// bits and its rate rather than open again for them as it starts.
func (e *Engine) awaitFormat() {
	e.mu.Lock()
	d := e.decks[e.active]
	exact := e.exact
	e.mu.Unlock()
	if !exact || d == nil {
		return
	}
	for deadline := time.Now().Add(formatWait); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if _, ready := d.format(); ready || d.failure() != nil {
			return
		}
	}
}

// refits reports whether the output should open again for the track of
// d, the active deck, while exact, once d's file told its format: for its
// rate, other than the one the output was asked for, or, while the output
// has its device to itself, for its bits (misfit). Under mu.
func (e *Engine) refits(d *deck) bool { return e.misfit(d) }

// outputPlays hears what the output plays. The volume moves at once to
// where it then plays: to full scale in the engine as the device takes it,
// and back to the volume's gain as the device leaves it, so that nothing
// jumps to full scale. The engine plays at the rate the output tells, the
// decks decoding for it (rate.go).
func (e *Engine) outputPlays(p Played) {
	e.mu.Lock()
	defer e.mu.Unlock()
	was := e.played.DeviceVolume
	e.played = p
	if p.DeviceVolume != was {
		e.master = newSmoother(e.masterGain(), glide, e.rate)
	}
	if p.Rate > 0 && p.Rate != e.rate {
		e.setRate(p.Rate)
		e.retune()
	}
}

// unplayed forgets what the output that played told, as another starts:
// until it tells, the engine plays the volume. Under mu.
func (e *Engine) unplayed() {
	if e.played.DeviceVolume {
		e.master = newSmoother(e.curve.Gain(e.vol), glide, e.rate)
	}
	e.played = Played{}
}

// masterGain is the gain of the volume the engine plays at: full scale
// while the device plays the volume. Under mu.
func (e *Engine) masterGain() float64 {
	if e.played.DeviceVolume {
		return 1
	}
	return e.curve.Gain(e.vol)
}

// volumeTo has the volume glide to gain, in the engine or on the device
// that plays it. Under mu.
func (e *Engine) volumeTo(gain float64) {
	if !e.played.DeviceVolume {
		e.master.target = gain
	}
	e.toDevice()
}

// toDevice gives the output that can play the volume on its device the
// volume's gain, before the device plays it too: one that gets its device
// to itself while it plays would open it at the gain it was asked with,
// louder than the volume is by then. Under mu.
func (e *Engine) toDevice() {
	if dv, ok := e.out.(VolumeOnDevice); ok {
		dv.SetDeviceVolume(e.curve.Gain(e.vol))
	}
}

// plainly runs a quantum through what the engine does while exact: the
// samples are kept for song recognition, turned down by the volume where
// the engine plays it, or by the sleep timer's fade, and analysed. Under
// mu.
func (e *Engine) plainly(buf []float32, ch int) {
	e.heard.write(buf, ch)
	for i := 0; i < len(buf); i += ch {
		g := e.master.next() * e.away.gain()
		if g == 1 {
			continue
		}
		for c := range ch {
			buf[i+c] *= float32(g)
		}
	}
	e.an.writeInput(buf, ch)
}
