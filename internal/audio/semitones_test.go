package audio

import (
	"math"
	"testing"
	"time"
)

// pitchDeck returns a deck of a stereo sine of hz, n frames of it in its
// ring, which ends there when ended, at speed in mood m, its tape made as
// the engine makes it.
func pitchDeck(n int, hz float64, ended bool, speed float64, m Mood) *deck {
	d := surroundDeck(2, n, func(f, c int) float32 {
		return float32(0.5 * math.Sin(2*math.Pi*hz*float64(f)/Rate))
	}, nil)
	d.ring.Load().done.Store(ended)
	d.speed, d.base = speed, speed
	d.take(tuneOf(m))
	return d
}

// TestPitchKeepsTempo plays a tone of 440 Hz two semitones up, five down,
// an octave up and two down, at 1×: at 493.9, 329.6, 880 and 110 Hz, its
// frames heard at the track's own rate, sample for sample of the clock.
func TestPitchKeepsTempo(t *testing.T) {
	const n = Rate
	for _, st := range []float64{2, -5, 12, -24} {
		d := pitchDeck(n, 440, true, 1, Mood{Pitch: semitones(st)})
		got := readDeck(d, 2*n)
		want := 440 * semitones(st)
		if hz := pitch(got[2*Rate/20 : len(got)-2*Rate/20]); math.Abs(hz-want) > want/500 {
			t.Errorf("%+v semitones: 440 Hz plays at %.1f Hz, want %.1f", st, hz, want)
		}
		// The end of the track plays as it is, on the tape.
		if slack := lengthSlack(1/semitones(st)) / semitones(st); math.Abs(float64(len(got)/2-n)) > slack {
			t.Errorf("%+v semitones: %d frames play as %d", st, n, len(got)/2)
		}
		if r := d.rate(); math.Abs(r-1) > 1e-9 {
			t.Errorf("%+v semitones: the deck plays at %v", st, r)
		}
	}
}

// TestPitchAtEverySpeed plays a tone an octave down at 3×, where the
// stretch plays at 6×, and two octaves down, at 12×; an octave up at
// 0.2×, at 0.1×: the tone at its pitch, the track at its speed, as the
// clock tells it.
func TestPitchAtEverySpeed(t *testing.T) {
	for _, c := range []struct{ speed, st float64 }{{3, -12}, {3, -24}, {0.2, 12}, {0.2, -24}, {1.5, 7}} {
		d := pitchDeck(ringFrames, 440, false, c.speed, Mood{Pitch: semitones(c.st)})
		if s := d.tempo(); math.Abs(s-c.speed/semitones(c.st)) > 1e-3 {
			t.Errorf("%v× at %+v semitones: the stretch plays at %v", c.speed, c.st, s)
		}
		heard := 12000
		got := readDeck(d, heard)
		want := 440 * semitones(c.st)
		if hz := pitch(got[2*Rate/50:]); math.Abs(hz-want) > want/200 {
			t.Errorf("%v× at %+v semitones: 440 Hz plays at %.1f Hz, want %.1f", c.speed, c.st, hz, want)
		}
		at, want2 := float64(d.heard()), float64(heard)*c.speed
		if math.Abs(at-want2) > stretchSearch+stretchWindow {
			t.Errorf("%v× at %+v semitones: %d frames heard are frame %.0f, want %.0f", c.speed, c.st, heard, at, want2)
		}
		if r := d.rate(); math.Abs(r-c.speed) > 1e-9 {
			t.Errorf("%v× at %+v semitones: the deck plays at %v", c.speed, c.st, r)
		}
	}
}

// TestPitchUntouched plays a track at 1× and no pitch sample for sample
// as the ring has it, and at a pitch of 1 too.
func TestPitchUntouched(t *testing.T) {
	const n = Rate / 2
	want := make([]float32, 2*n)
	pitchDeck(n, 440, false, 1, Mood{}).ring.Load().readTo(want)
	for _, m := range []Mood{{}, {Pitch: 1}, {Pitch: 1 + 1e-12}} {
		d := pitchDeck(n, 440, false, 1, m)
		if got := readDeck(d, 8*quantum); !equalFloats(got, want[:len(got)]) {
			t.Errorf("%+v changed the samples", m)
		}
	}
}

// TestPitchLive plays a live stream at its pitch, at its own speed, as it
// is broadcast: but no sound mood's shift, which would move its tempo.
func TestPitchLive(t *testing.T) {
	for _, m := range []Mood{{Pitch: semitones(-3)}, {Pitch: semitones(4), Shift: 1.25}} {
		d := pitchDeck(ringFrames, 440, false, 1.5, m)
		d.live.Store(true)
		got := readDeck(d, Rate/2)
		want := 440 * keyOf(m.Pitch)
		if hz := pitch(got[2*Rate/50:]); math.Abs(hz-want) > want/200 {
			t.Errorf("%+v: a live stream of 440 Hz plays at %.1f Hz, want %.1f", m, hz, want)
		}
		if r := d.rate(); math.Abs(r-1) > 1e-9 {
			t.Errorf("%+v: a live stream plays at %v", m, r)
		}
	}
}

// TestPitchFollowsTheSpeed plays a track at 0.5× with its pitch on its
// speed, as a record does: on the tape alone, the stretch untouched, an
// octave down; and 3 semitones up on that, at the stretch's 1/2^(3/12).
func TestPitchFollowsTheSpeed(t *testing.T) {
	d := pitchDeck(ringFrames, 440, false, 0.5, Mood{Pitch: 0.5})
	if s := d.tempo(); s != 1 {
		t.Errorf("at 0.5× on the tape, the stretch plays at %v", s)
	}
	got := readDeck(d, Rate/2)
	if hz := pitch(got[2*Rate/50:]); math.Abs(hz-220) > 1 {
		t.Errorf("at 0.5× on the tape, 440 Hz plays at %.1f Hz", hz)
	}
	d = pitchDeck(ringFrames, 440, false, 0.5, Mood{Pitch: 0.5 * semitones(3)})
	if s := d.tempo(); math.Abs(s-1/semitones(3)) > 1e-3 {
		t.Errorf("3 semitones up on 0.5×, the stretch plays at %v", s)
	}
}

// TestPitchInAMood plays the pitch of a mood with its shift, its tempo
// moving by the shift alone, as an engine asks of none, but keeps on.
func TestPitchInAMood(t *testing.T) {
	d := pitchDeck(ringFrames, 440, false, 1, Mood{Shift: 0.85, Pitch: semitones(2)})
	if r := d.rate(); math.Abs(r-0.85) > 1e-9 {
		t.Errorf("Slowed's shift 2 semitones up plays at %v", r)
	}
	// A shift and a pitch that cancel play on no tape, the stretch at the
	// shift.
	d = pitchDeck(ringFrames, 440, false, 1, Mood{Shift: 0.8, Pitch: 1.25})
	if d.reels != nil || math.Abs(d.tempo()-0.8) > 1e-12 {
		t.Errorf("0.8 and 1.25 play on %+v, the stretch at %v", d.reels, d.tempo())
	}
}

// TestEnginePitchClock plays a second of a track 7 semitones down: its
// clock moves on a second, as at its own pitch, and a pitch set while it
// plays changes nothing of it.
func TestEnginePitchClock(t *testing.T) {
	e, dev, _ := newTestEngine(t)
	if err := e.Load(cuesFront, Cue{Autoplay: true, Mood: Mood{Pitch: semitones(-7)}}); err != nil {
		t.Fatal(err)
	}
	buffered(t, e, 0, ringFrames/2)
	dev.play(t, 4800)
	p0 := e.Position()
	dev.play(t, Rate/2)
	e.SetMood(Mood{Pitch: semitones(5)})
	dev.play(t, Rate/2)
	if p := e.Position() - p0; p < 950*time.Millisecond || p > 1050*time.Millisecond {
		t.Errorf("a second played moved the clock %v on", p)
	}
}

// TestMatchKeysOnThePitch plays a blend's pitch (#653) on the pitch set:
// a song two octaves down that Match keys moves a semitone up plays 23
// semitones down, within a tenth of a cent, at its tempo.
func TestMatchKeysOnThePitch(t *testing.T) {
	d := pitchDeck(ringFrames, 440, false, 1.5, Mood{Pitch: semitones(-24)})
	d.pitched = pitchReels(d.moodShift() * semitones(1))
	if d.pitched == nil {
		t.Fatal("no reels for the blend's pitch")
	}
	if c := 1200 * math.Log2(d.pitched.shift/semitones(-23)); math.Abs(c) > 0.1 {
		t.Errorf("the blend's tape plays %.3f cents off", c)
	}
	if r := d.rate(); math.Abs(r-1.5) > 1e-9 {
		t.Errorf("the blend plays the song at %v, want 1.5", r)
	}
	got := readDeck(d, Rate/2)
	if hz, want := pitch(got[2*Rate/50:]), 440*semitones(-23); math.Abs(hz-want) > want/200 {
		t.Errorf("440 Hz plays at %.1f Hz, want %.1f", hz, want)
	}
}
