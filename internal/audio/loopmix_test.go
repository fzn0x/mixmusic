package audio

import (
	"context"
	"math"
	"path/filepath"
	"testing"
	"time"
)

// loopMixing has e, playing a from its start at speed in mood, bridge
// into b on loops: a at 120 BPM loops a bar from 4 s, b at 150 BPM a bar
// from 1 s, the tempo gliding over 2 bars.
func loopMixing(t *testing.T, e *Engine, a, b string, speed float64, mood Mood) {
	t.Helper()
	if err := e.Load(a, Cue{Speed: speed, Mood: mood}); err != nil {
		t.Fatal(err)
	}
	buffered(t, e, 0, ringFrames/2)
	e.Preload(b, Cue{Speed: speed, Mood: mood})
	buffered(t, e, 1, ringFrames/2)
	if err := e.Play(); err != nil {
		t.Fatal(err)
	}
	lp := &Loops{
		Out: Loop{Bars: 1, Beat: 500 * time.Millisecond}, In: Loop{Bars: 1, Beat: 400 * time.Millisecond},
		Enter: 1, Glide: 2, Leave: 1, Settle: 1,
	}
	cue := Cue{At: 4 * time.Second, Start: time.Second, Speed: speed, Mood: mood, Blend: &Blend{Loops: lp}}
	if err := e.Crossfade(b, 10*time.Second, cue); err != nil {
		t.Fatal(err)
	}
	// The track to fade in holds its loop's start by the time the other
	// reaches its own, as a device that plays in real time leaves it time
	// to: the test renders faster.
	buffered(t, e, 1-e.active, ringFrames/2)
}

// loopState is what the test reads of a loop mix between quanta.
type loopState struct {
	on, entered, fading bool
	beatOut, beatIn     float64 // each deck's beat of the blend, as it plays
	speedOut, speedIn   float64
	gainOut, gainIn     float64
	drain, cut          float64
	tempo, entry        float64
}

func readLoops(e *Engine) loopState {
	e.mu.Lock()
	defer e.mu.Unlock()
	m := &e.blend.loops
	s := loopState{on: e.looping(), entered: m.entered, fading: e.fading, tempo: m.tempo, entry: m.entry}
	in, out := e.decks[e.active], e.decks[1-e.active]
	if in != nil {
		s.speedIn, s.gainIn, s.cut = in.speed, in.gain.value, in.fx.shelfDB
		s.beatIn = m.entry + (float64(in.playsAt())-m.inStart)/m.inBeat
	}
	if out != nil {
		s.speedOut, s.gainOut, s.drain = out.speed, out.gain.value, out.fx.highHz
		s.beatOut = (float64(out.playsAt()) - m.outStart) / m.outBeat
	}
	return s
}

// TestEngineLoopMix bridges 120 into 150 BPM on loops, at the song
// speed, in a mood: the track fading in enters on the first bar line of
// the other's loop, its bass cut, both play at one tempo, which glides
// from the one's to the other's, with their beats within 10 ms of each
// other's throughout; the track fading out drains through its high-pass
// and goes, and the one fading in plays its loop's last passes at its own
// speed, then on from the loop's end.
func TestEngineLoopMix(t *testing.T) {
	for _, c := range []struct {
		name  string
		speed float64
		mood  Mood
	}{
		{"1x", 1, Mood{}},
		{"1.25x", 1.25, Mood{}},
		{"slowed", 1, Mood{Shift: 0.85}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			a, b := filepath.Join(dir, "a.wav"), filepath.Join(dir, "b.wav")
			counting(t, a, 20*time.Second)
			counting(t, b, 20*time.Second)
			e, dev, rec := newMixEngine(t)
			loopMixing(t, e, a, b, c.speed, c.mood)
			shift := 1.0
			if c.mood.Shift > 0 {
				shift = float64(int(Rate*c.mood.Shift+0.5)) / Rate
			}
			ta, tb := 120*c.speed*shift, 150*c.speed*shift
			// To the loop's start, as heard, and 10 ms past it: a stretch
			// holds back some of what it read.
			dev.play(t, int(float64(frames(4*time.Second))/(c.speed*shift))+Rate/100)
			e.report()
			rec.waitFor(t, "mixed "+b)
			s := readLoops(e)
			if !s.on || !s.entered || s.entry != 0 {
				t.Fatalf("at the loop's start: %+v", s)
			}
			var worst float64
			sawGlide, sawDrain := false, false
			for range 4000 {
				dev.play(t, quantum)
				s = readLoops(e)
				if !s.on {
					break
				}
				rel := s.beatOut - s.entry
				// The beats, heard, within 10 ms of each other's.
				if off := math.Abs(s.beatIn-s.beatOut) * 60 / s.tempo; s.gainOut > 0 {
					worst = max(worst, off)
				}
				switch {
				case rel > 0.5 && rel < 3.5:
					if s.cut != loopBassCut || s.gainOut != 1 || s.gainIn <= 0 || s.gainIn >= 1 {
						t.Fatalf("entering, at beat %.2f: %+v", rel, s)
					}
				case rel > 4.5 && rel < 11.5:
					sawGlide = true
					want := ta + (tb-ta)*(rel-4)/8
					if math.Abs(s.tempo-want) > 0.5 || s.gainIn < 1-1e-9 || s.gainOut != 1 {
						t.Fatalf("gliding, at beat %.2f: %+v, want a tempo of %.1f", rel, s, want)
					}
					if want := s.tempo / (120 * shift); math.Abs(s.speedOut-want) > 1e-9 {
						t.Fatalf("gliding, the track fading out at %v, want %v", s.speedOut, want)
					}
				case rel > 12.5 && rel < 15.5:
					sawDrain = true
					if math.Abs(s.tempo-tb) > 1e-9 || s.drain <= drainFrom || s.drain >= drainTo || s.cut >= 0 && rel < 15 || s.gainOut >= 1 {
						t.Fatalf("leaving, at beat %.2f: %+v", rel, s)
					}
				}
				if s.gainOut == 0 {
					e.report()
				}
			}
			if !sawGlide || !sawDrain {
				t.Errorf("the blend glided: %v, drained: %v", sawGlide, sawDrain)
			}
			t.Logf("the beats %.2f ms apart at worst", worst*1000)
			if worst > 0.010 {
				t.Errorf("the beats were %.1f ms apart at worst", worst*1000)
			}
			e.report()
			if s := readLoops(e); s.on || s.fading || s.speedIn != c.speed {
				t.Fatalf("past the blend: %+v", s)
			}
			e.mu.Lock()
			narrow := e.decks[e.active].stretch.narrow
			e.mu.Unlock()
			if narrow != 0 {
				t.Errorf("past the blend, the stretch searches %d frames", narrow)
			}
			// The track fading in loops 5 passes in all, of 1.6 s from 1 s,
			// then plays on from 2.6 s: at full level, at its own speed.
			dev.play(t, 4*Rate)
			pos := e.Position()
			if pos < 2600*time.Millisecond {
				t.Errorf("past the loops, the time heard is %v, still in the loop", pos)
			}
			if rec.has("ended") {
				t.Errorf("an end told: %q", rec.events)
			}
			if c.speed != 1 || shift != 1 {
				return
			}
			got := dev.play(t, 4800)
			from := frames(pos)
			for f := 2400; f < 4800; f++ {
				want := countAt(from + int64(f))
				if v := float64(got[2*f]); math.Abs(v-want) > 5e-5 {
					t.Fatalf("past the loops, frame %d plays %v, want %v", f, v, want)
				}
			}
		})
	}
}

// TestEngineLoopMixWaitsForTheNextTrack has the track fading out loop on
// while the audio of the one fading in hasn't come, for loopWait, and fall
// back to a plain fade after: the track fading out plays on past its loop,
// and the one fading in fades in once its audio comes.
func TestEngineLoopMixWaitsForTheNextTrack(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.wav"), filepath.Join(dir, "b.wav")
	counting(t, a, 60*time.Second)
	level(t, b, 20*time.Second, 0.5)
	come := make(chan struct{})
	open := func(ctx context.Context, url string, interrupted func() bool) (Source, error) {
		if url == b {
			select {
			case <-come:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		return fileOpener(ctx, url, interrupted)
	}
	dev := &fakeDevice{}
	rec := newRecorder()
	e := NewEngine(open, dev.start, mixRecorder{rec})
	dev.e = e
	e.master = newSmoother(1, glide, Rate)
	t.Cleanup(e.Close)
	if err := e.Load(a, Cue{}); err != nil {
		t.Fatal(err)
	}
	buffered(t, e, 0, ringFrames/2)
	if err := e.Play(); err != nil {
		t.Fatal(err)
	}
	lp := &Loops{Out: Loop{Bars: 1, Beat: 500 * time.Millisecond}, In: Loop{Bars: 1, Beat: 400 * time.Millisecond}, Enter: 1, Glide: 2, Leave: 1, Settle: 1}
	if err := e.Crossfade(b, time.Second, Cue{At: 4 * time.Second, Start: time.Second, Blend: &Blend{Loops: lp}}); err != nil {
		t.Fatal(err)
	}
	e.mu.Lock()
	out := e.decks[e.active]
	e.mu.Unlock()
	// steady renders n frames as the track fading out keeps up: the one
	// fading in has no audio to wait for.
	buf := make([]float32, 2*480)
	steady := func(n int) {
		for ; n > 0; n -= 480 {
			waitFor(t, func() bool { r := out.ring.Load(); return r.readable() >= 8192 || r.done.Load() })
			dev.render(buf, 2)
		}
	}
	steady(int(frames(4*time.Second)) + quantum)
	e.report()
	rec.waitFor(t, "mixed "+b)
	steady(int(frames(loopWait)) - Rate)
	e.mu.Lock()
	at := out.heard()
	e.mu.Unlock()
	if s := readLoops(e); !s.on || s.entered || at < frames(4*time.Second) || at >= frames(6*time.Second) {
		t.Fatalf("waiting, the track fading out at %v: %+v", duration(at), s)
	}
	steady(2 * Rate)
	if s := readLoops(e); s.on {
		t.Fatalf("past %v, the loop mix waits on: %+v", loopWait, s)
	}
	// The pass under way plays out, 2 s at most.
	steady(4 * Rate)
	e.mu.Lock()
	at = out.heard()
	e.mu.Unlock()
	if at < frames(6*time.Second) {
		t.Errorf("fallen back, the track fading out plays at %v, in its loop", duration(at))
	}
	close(come)
	buffered(t, e, e.active, ringFrames/2)
	got := dev.play(t, 2*Rate)
	if v := got[2*(2*Rate-1)+1]; v <= 0 {
		t.Errorf("the track fading in doesn't fade in: %v", v)
	}
}

// TestEngineSeekEndsTheLoopMix plays the track faded in from where it is
// sought, without its loop.
func TestEngineSeekEndsTheLoopMix(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.wav"), filepath.Join(dir, "b.wav")
	counting(t, a, 20*time.Second)
	counting(t, b, 20*time.Second)
	e, dev, rec := newMixEngine(t)
	loopMixing(t, e, a, b, 1, Mood{})
	dev.play(t, int(frames(5*time.Second)))
	e.report()
	rec.waitFor(t, "mixed "+b)
	e.Seek(10 * time.Second)
	if s := readLoops(e); s.on || s.fading {
		t.Fatalf("past the seek: %+v", s)
	}
	e.mu.Lock()
	d := e.decks[e.active]
	speed, loop := d.speed, d.loop.Load()
	e.mu.Unlock()
	if speed != 1 || loop != nil {
		t.Errorf("past the seek, at %v, looping %v", speed, loop)
	}
	got := dev.play(t, 4800)
	if v, want := float64(got[2*4000]), countAt(frames(10*time.Second)+4000); math.Abs(v-want) > 2e-6 {
		t.Errorf("past the seek, %v plays, want %v", v, want)
	}
}

// TestEnginePauseHoldsTheLoopMix holds the blend's beat and tempo through
// a pause, and goes on from them as it plays again.
func TestEnginePauseHoldsTheLoopMix(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.wav"), filepath.Join(dir, "b.wav")
	counting(t, a, 20*time.Second)
	counting(t, b, 20*time.Second)
	e, dev, rec := newMixEngine(t)
	loopMixing(t, e, a, b, 1, Mood{})
	dev.play(t, int(frames(7*time.Second)))
	e.report()
	rec.waitFor(t, "mixed "+b)
	e.Pause()
	dev.play(t, 2*fadeFrames)
	before := readLoops(e)
	dev.play(t, Rate)
	held := readLoops(e)
	if !held.on || held.beatOut != before.beatOut || held.beatIn != before.beatIn || held.tempo != before.tempo {
		t.Fatalf("paused, the blend moved from %+v to %+v", before, held)
	}
	if err := e.Play(); err != nil {
		t.Fatal(err)
	}
	dev.play(t, Rate/2)
	if s := readLoops(e); !s.on || s.beatOut <= held.beatOut || math.Abs(s.beatIn-s.beatOut)*60/s.tempo > 0.010 {
		t.Errorf("played again: %+v", s)
	}
}

// TestEngineBlendMovesThePitch plays the track fading out two semitones
// up through the blend, at its tempo.
func TestEngineBlendMovesThePitch(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.wav"), filepath.Join(dir, "b.wav")
	floatWAV(t, a, sine(440, 10))
	level(t, b, 10*time.Second, 0)
	e, dev, _ := newTestEngine(t)
	mixing(t, e, a, b)
	dev.play(t, Rate/2)
	pitch := math.Pow(2, 2.0/12)
	if err := e.Crossfade(b, 8*time.Second, Cue{Blend: &Blend{Pitch: pitch}}); err != nil {
		t.Fatal(err)
	}
	got := dev.play(t, Rate/2)
	e.mu.Lock()
	out := e.decks[1-e.active]
	before := out.heard()
	e.mu.Unlock()
	got = append(got, dev.play(t, Rate)...)
	e.mu.Lock()
	rate, heard := out.rate(), out.heard()
	e.mu.Unlock()
	if math.Abs(rate-1) > 1e-9 {
		t.Errorf("the track fading out plays at %v", rate)
	}
	if d := heard - before - Rate; d < -2*stretchSearch || d > 2*stretchSearch {
		t.Errorf("the track fading out moved on %d frames over a second", heard-before)
	}
	// Past the tape's change, its tone is two semitones up.
	if hz := crossings(got[2*Rate/4:], 2); math.Abs(hz-440*pitch) > 3 {
		t.Errorf("a tone of %.1f Hz, want %.1f", hz, 440*pitch)
	}
}

// crossings returns the frequency of the tone of the first channel of
// buf, of ch channels, by its rising zero crossings.
func crossings(buf []float32, ch int) float64 {
	first, last, n := -1.0, -1.0, 0
	for f := 1; f < len(buf)/ch; f++ {
		a, b := buf[ch*(f-1)], buf[ch*f]
		if a < 0 && b >= 0 {
			at := float64(f-1) + float64(-a/(b-a))
			if first < 0 {
				first = at
			} else {
				n++
			}
			last = at
		}
	}
	if n == 0 {
		return 0
	}
	return float64(n) * Rate / (last - first)
}

// TestLoopMixEntersOnTheBeat enters on a bar line the quantum reaches, at
// its frame, or on one passed by a quarter of a beat at most, past as many
// of the loop's frames: the beat measured of a stretched track wavers, and
// no rounding of it may cost a bar.
func TestLoopMixEntersOnTheBeat(t *testing.T) {
	in := &deck{}
	r := newRing(0, 2)
	r.write.Store(Rate)
	in.ring.Store(r)
	perFrame := 120.0 / (60 * Rate)
	for _, c := range []struct {
		beat        float64
		enter       int
		skip        int64
		entry       float64
		waits       bool
		description string
	}{
		{-50 * perFrame, 50, 0, 0, false, "the line 50 frames ahead"},
		{0, 0, 0, 0, false, "on the line"},
		{0.1, 0, 2400, 0, false, "a tenth of a beat past it"},
		{0.25, 0, 6000, 0, false, "a quarter past it"},
		{0.3, 0, 0, 0, true, "further past it"},
		{4 - 200*perFrame, 0, 0, 0, true, "the next line a quantum off"},
		{8.2, 0, 4800, 8, false, "past the third line"},
	} {
		m := loopMix{enter: -1, tempo: 120, beat: c.beat, inBeat: 24000}
		m.enterAt(in, Rate)
		if c.waits {
			if m.enter >= 0 || m.waited != quantum {
				t.Errorf("%s: enters at %d, waited %d", c.description, m.enter, m.waited)
			}
			continue
		}
		if m.enter != c.enter || m.skip != c.skip || m.entry != c.entry {
			t.Errorf("%s: enters at %d past %d frames on beat %v, want %d past %d on %v",
				c.description, m.enter, m.skip, m.entry, c.enter, c.skip, c.entry)
		}
	}
	// Late, the frames to pass over must be there.
	r.write.Store(4000)
	m := loopMix{enter: -1, tempo: 120, beat: 0.2, inBeat: 24000}
	if m.enterAt(in, Rate); m.enter >= 0 {
		t.Errorf("entered past %d frames of %d", m.skip, r.readable())
	}
}
