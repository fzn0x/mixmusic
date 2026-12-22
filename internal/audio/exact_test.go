package audio

import (
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// exactDevice starts outputs as fakeDevice does, through the options the
// engine asks them with, which it keeps: each tells Played it plays as
// played says, and keeps the gains the engine sets on its device.
type exactDevice struct {
	fakeDevice
	xmu    sync.Mutex
	opts   []OutputOptions
	played Played
	gains  []float64
}

func (x *exactDevice) open(o OutputOptions) (Output, error) {
	x.xmu.Lock()
	x.opts = append(x.opts, o)
	p := x.played
	x.xmu.Unlock()
	o.Played(p)
	out, err := x.start(o.Channels, o.Render, o.Failed)
	if err != nil {
		return nil, err
	}
	return exactOutput{out, x}, nil
}

// exactOutput is an output of exactDevice, which plays the volume on it.
type exactOutput struct {
	Output
	x *exactDevice
}

func (o exactOutput) SetDeviceVolume(gain float64) {
	o.x.xmu.Lock()
	o.x.gains = append(o.x.gains, gain)
	o.x.xmu.Unlock()
}

// asked returns the options of the outputs started so far.
func (x *exactDevice) asked() []OutputOptions {
	x.xmu.Lock()
	defer x.xmu.Unlock()
	return append([]OutputOptions(nil), x.opts...)
}

// newExactEngine returns an engine of every effect, Even loudness on, at
// full volume, whose outputs exactDevice starts, telling they play played.
func newExactEngine(t *testing.T, played Played) (*Engine, *exactDevice, *recorder) {
	x := &exactDevice{played: played}
	rec := newRecorder()
	e := NewEngineOf(fileOpener, x.open, rec)
	x.e = e
	t.Cleanup(e.Close)
	e.SetEqualizer(true, [len(Bands)]float64{6, 5, 4, 2, 0, -1, 2, 3, 4, 4}, -7)
	e.SetEcho(Echo{On: true, Delay: 500 * time.Millisecond, Feedback: 0.3, Wet: 0.4, Dry: 0.9})
	e.SetReverb(Reverb{On: true, Room: RoomHall, Wet: 0.4, Dry: 0.9})
	e.SetSound(Sound{Balance: 0.2, Mono: true, Crossfeed: 0.5, Width: 1.4})
	e.SetNormalize(true)
	e.SetLoudness(true)
	e.SetVolume(1)
	e.master = newSmoother(1, glide, Rate)
	return e, x, rec
}

// sixteenBits writes a chirp to a WAV file of 16 bits in dir, and returns
// its path and its samples as a deck decodes them.
func sixteenBits(t *testing.T, dir string) (string, []float32) {
	t.Helper()
	pcm := chirp(100, 5000, 0.5)
	path := filepath.Join(dir, "chirp16.wav")
	if err := writeWAV(path, pcm); err != nil {
		t.Fatal(err)
	}
	want := make([]float32, len(pcm))
	for i, v := range pcm {
		want[i] = float32(int16(max(-1, min(1, v))*32767)) / (1 << 15)
	}
	return path, want
}

// TestExactPlaysTheSamples plays a track of 16 bits while exact, with every
// effect on and Even loudness: it reaches the output sample for sample,
// as the file holds it, once it faded in.
func TestExactPlaysTheSamples(t *testing.T) {
	e, x, _ := newExactEngine(t, Played{Exclusive: true, Bits: 16, Channels: 2})
	e.SetExact(true)
	path, want := sixteenBits(t, t.TempDir())
	if err := e.Load(path, Cue{Autoplay: true}); err != nil {
		t.Fatal(err)
	}
	got := x.play(t, len(want)/2)
	for i := 2 * fadeFrames; i < len(want); i++ {
		if got[i] != want[i] {
			t.Fatalf("frame %d: %v, want %v", i/2, got[i], want[i])
		}
	}
	l, _ := e.Loaded()
	if !l.Exact || l.EvenLoudness || l.Levelling || !l.Played.Exclusive || l.Gain != 1 {
		t.Errorf("loaded %+v", l)
	}
	if o := x.asked(); len(o) != 1 || o[0].Bits != 16 {
		t.Errorf("the outputs were asked for %+v", o)
	}
}

// TestExactVolumeOnDevice plays the volume on a device that has one of its
// own: the engine's stays at full scale, the device gets the volume's gain
// as the output opens and as it moves, and back on an output that plays
// it shared, the engine plays it again at once, not at full scale.
func TestExactVolumeOnDevice(t *testing.T) {
	e, x, _ := newExactEngine(t, Played{Exclusive: true, Bits: 16, Channels: 2, DeviceVolume: true})
	e.SetVolume(0.5)
	e.SetExact(true)
	path, want := sixteenBits(t, t.TempDir())
	if err := e.Load(path, Cue{Autoplay: true}); err != nil {
		t.Fatal(err)
	}
	half := e.curve.Gain(0.5)
	if o := x.asked(); len(o) != 1 || o[0].Gain != half {
		t.Fatalf("the output was asked for %+v", o)
	}
	got := x.play(t, 4800)
	for i := 2 * fadeFrames; i < len(got); i++ {
		if got[i] != want[i] {
			t.Fatalf("frame %d: %v, want %v at full scale", i/2, got[i], want[i])
		}
	}
	e.SetVolume(0.25)
	quarter := e.curve.Gain(0.25)
	x.xmu.Lock()
	gains := append([]float64(nil), x.gains...)
	x.played = Played{}
	x.xmu.Unlock()
	if len(gains) == 0 || gains[len(gains)-1] != quarter {
		t.Errorf("the device's gains: %v, want %v last", gains, quarter)
	}
	e.ReopenOutput()
	e.mu.Lock()
	m := e.master
	e.mu.Unlock()
	if m.value != quarter || m.target != quarter {
		t.Errorf("shared again, the engine plays the volume at %v, toward %v, not %v", m.value, m.target, quarter)
	}
}

// TestExactVolumeBeforeDevice tells an output the volume's gain at each
// change while the engine plays it: an output that gets its device to
// itself only later, as a DAC plugged in again while it plays, opens the
// device's volume at where the volume is then, not where it was as the
// output opened, louder.
func TestExactVolumeBeforeDevice(t *testing.T) {
	e, x, _ := newExactEngine(t, Played{})
	e.SetExact(true)
	path, _ := sixteenBits(t, t.TempDir())
	if err := e.Load(path, Cue{Autoplay: true}); err != nil {
		t.Fatal(err)
	}
	e.SetVolume(0.25)
	quarter := e.curve.Gain(0.25)
	x.xmu.Lock()
	gains := append([]float64(nil), x.gains...)
	x.xmu.Unlock()
	if len(gains) == 0 || gains[len(gains)-1] != quarter {
		t.Errorf("the output's gains before its device plays the volume: %v, want %v last", gains, quarter)
	}
	e.mu.Lock()
	m := e.master
	e.mu.Unlock()
	if m.target != quarter {
		t.Errorf("the engine plays toward %v, want %v: the device doesn't yet", m.target, quarter)
	}
	x.asked()[0].Played(Played{Exclusive: true, Bits: 16, Channels: 2, DeviceVolume: true})
	e.mu.Lock()
	m = e.master
	e.mu.Unlock()
	if m.value != 1 || m.target != 1 {
		t.Errorf("the engine at %v, toward %v, once the device plays the volume; want full scale", m.value, m.target)
	}
}

// TestExactOpensForTheBits opens the output for the bits of the track
// that plays while exact, and again for a track of other bits; not while
// it isn't.
func TestExactOpensForTheBits(t *testing.T) {
	e, x, _ := newExactEngine(t, Played{Exclusive: true, Bits: 16, Channels: 2})
	dir := t.TempDir()
	sixteen, _ := sixteenBits(t, dir)
	floats := filepath.Join(dir, "floats.wav")
	floatWAV(t, floats, chirp(100, 5000, 0.5))

	if err := e.Load(sixteen, Cue{Autoplay: true}); err != nil {
		t.Fatal(err)
	}
	if o := x.asked(); len(o) != 1 || o[0].Bits != 0 {
		t.Fatalf("not exact, the output was asked for %+v", o)
	}
	// Exact, it opens again, for the track's 16 bits once the deck read
	// them.
	e.SetExact(true)
	n := opened(t, x, 16)
	if err := e.Load(floats, Cue{Autoplay: true}); err != nil {
		t.Fatal(err)
	}
	if opened(t, x, 0) != n+1 {
		t.Errorf("for the next track, the outputs were asked for %+v", x.asked())
	}
}

// opened waits for an output to be asked for bits, last, and returns how
// many were.
func opened(t *testing.T, x *exactDevice, bits int) int {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		o := x.asked()
		if o[len(o)-1].Bits == bits {
			return len(o)
		}
		if time.Now().After(deadline) {
			t.Fatalf("no output for %d bits: %+v", bits, o)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
