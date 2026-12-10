package audio

import (
	"math"

	"github.com/fzn0x/mixmusic/resample"
)

// The tape of a sound mood (#547): what a deck's stretch plays, played on
// faster or slower, its pitch moving with its tempo, as a tape's does. It
// is a converter of the resample package from the tape's rate to the
// engine's: at a shift of 0.85, at Rate, the stretch's frames are taken as
// 40,800 a second and played at 48,000. The converters are made off the
// audio thread, one for each count of channels a ring has, and a new
// shift fades the tape out and in over tapeFade, 5 ms at the rate of the
// ring, rather than jump: a mood that comes or goes as the track plays
// doesn't click. With no shift, and none asked, the stretch
// plays straight to the deck, as it did before the moods.
//
// A pitch set plays on the tape too (#652), at any of the 721 a twentieth
// of a semitone apart, at any speed: the rate of the tape is a ratio of
// small numbers to Rate, the nearest one whose converter's coefficients
// stay small, as a rate of a whole Hz, or of a hundred, would play a pitch
// two octaves down off by several cents, or need megabytes. Within
// tapePhases phases, every shift plays within a cent of the one asked,
// and the stretch plays at the rate that leaves (mood.go), so that the
// tempo doesn't move. The ratio is the same at any rate the engine plays
// at (#657): its converter, whose filter is of the ratio, plays the same
// shift as finely at 96 kHz as at 48.

const (
	// tapeBlock is the frames of the stretch the tape takes at a time:
	// two quanta at 1×. A quantum at a shift past 2 takes more, a block
	// after another.
	tapeBlock = 256
	// tapeFade is how long the tape fades out and in over as its shift
	// changes, 5 ms each way, in frames at Rate (rampOf).
	tapeFade = Rate / 200
	// minShift and maxShift bound the shifts of a tape: a song two
	// octaves down at MinSpeed, its pitch following its speed as a
	// record's does, to one an octave up at MaxSpeed so, a sound mood's
	// between them.
	minShift = 1.0 / 32
	maxShift = 8
	// tapePhases bounds the phases of a tape's converters at a shift of 1
	// or less, the denominator of the ratio of its rate to Rate: past 1,
	// as their filters grow longer by the shift, they take fewer by as
	// much, so that a converter's coefficients stay within 270 KB.
	tapePhases = 960
)

// reels are a tape's converters at a shift, for a ring of two channels and
// for one of six: made off the audio thread.
type reels struct {
	// shift is the tape's rate over the engine's, at any rate it plays
	// at: the ratio nearest the shift asked that the converters take
	// (tapeRatio).
	shift    float64
	two, six *resample.Converter
}

// newReels returns the reels of a tape at shift, or nil for none: a shift
// of 1, or so near it that its ratio is 1, or one that isn't a number or
// is out of the shifts a tape plays at, or that the resampler refuses.
func newReels(shift float64) *reels {
	if math.IsNaN(shift) || shift < minShift || shift > maxShift {
		return nil
	}
	from, to := tapeRatio(shift)
	if from == to {
		return nil
	}
	two, err := resample.New(from, to, 2)
	if err != nil {
		return nil
	}
	six, err := resample.New(from, to, maxChannels)
	if err != nil {
		return nil
	}
	return &reels{shift: float64(from) / float64(to), two: two, six: six}
}

// tapeRatio returns the ratio of the tape's rate to Rate nearest shift, a
// shift from minShift to maxShift, as from over to: of all those whose to
// is at most tapePhases over the shift past 1, the nearest, from the
// continued fraction of shift as the float it is. 0.85, Slowed's, is
// 17/20, 40,800 Hz to 48,000.
func tapeRatio(shift float64) (from, to int) {
	most := int64(tapePhases / max(1, shift))
	// shift is n/d exactly: a float of 53 bits, scaled by a power of two.
	frac, exp := math.Frexp(shift)
	n, e := int64(frac*(1<<53)), 53-exp
	for e > 0 && n&1 == 0 {
		n, e = n>>1, e-1
	}
	d := int64(1) << e
	// The convergents p0/q0 and p1/q1, as in Python's
	// Fraction.limit_denominator.
	p0, q0, p1, q1 := int64(0), int64(1), int64(1), int64(0)
	for d != 0 {
		a := n / d
		q2 := q0 + a*q1
		if q2 > most {
			break
		}
		p0, q0, p1, q1 = p1, q1, p0+a*p1, q2
		n, d = d, n-a*d
	}
	if d == 0 {
		return int(p1), int(q1) // shift itself
	}
	// The semiconvergent nearest most, or the last convergent: the nearer.
	k := (most - q0) / q1
	bp, bq := p0+k*p1, q0+k*q1
	if math.Abs(float64(bp)/float64(bq)-shift) < math.Abs(float64(p1)/float64(q1)-shift) {
		return int(bp), int(bq)
	}
	return int(p1), int(q1)
}

// of returns the converter of ch channels.
func (r *reels) of(ch int) *resample.Converter {
	if ch == maxChannels {
		return r.six
	}
	return r.two
}

// tape is a deck's tape, on the audio thread: it allocates nothing.
type tape struct {
	// play is the reels it plays on, nil for none, and src the ring whose
	// frames they had.
	play *reels
	src  *ring
	// in holds have frames of the stretch, of the ring's channels, which
	// the converter is yet to take.
	in   [maxChannels * tapeBlock]float32
	have int
	// fed is the frames of the stretch the converter took since it
	// started, and made the frames it made of them: it holds back what
	// fed has beyond made·shift.
	fed, made int64
	// drained is set once the converter gave the last of what it held, at
	// the end of the track.
	drained bool
	// fadeOut is the frames left of a fade out, before the tape changes
	// its reels, and fadeIn of the fade in after, each of span frames, 5
	// ms of its ring's.
	fadeOut, fadeIn, span int
}

// idle reports whether the tape plays no reels and asks none, nor fades:
// the stretch plays straight through.
func (t *tape) idle(want *reels) bool {
	return t.play == nil && want == nil && t.fadeOut == 0 && t.fadeIn == 0
}

// restart starts the tape over on r, on want, with no fade: what it held
// was of another ring, whose frames are gone.
func (t *tape) restart(r *ring, want *reels) {
	t.src, t.fadeOut, t.fadeIn, t.span = r, 0, 0, rampOf(r.rate)
	t.change(want)
}

// change has the tape play on want from its next frame, from silence.
func (t *tape) change(want *reels) {
	t.play, t.have, t.fed, t.made, t.drained = want, 0, 0, 0, false
	if want != nil {
		want.two.Reset()
		want.six.Reset()
	}
}

// read moves up to len(out)/r.channels frames of what the stretch s plays
// of r at speed, on the tape, into out, and returns how many: fewer when
// the ring has nothing to play, and at the end of the track. want is the
// reels the deck asks for, to which the tape fades.
func (t *tape) read(s *stretcher, r *ring, out []float32, speed float64, want *reels) int {
	if r != t.src {
		t.restart(r, want)
	}
	if t.idle(want) {
		return s.read(r, out, speed)
	}
	ch := r.channels
	n, got := len(out)/ch, 0
	for got < n {
		if t.fadeOut == 0 && t.fadeIn == 0 && t.play != want {
			t.fadeOut = t.span
		}
		k := n - got
		fading := t.fadeOut > 0
		if fading {
			k = min(k, t.fadeOut)
		}
		k = t.roll(s, r, out[ch*got:ch*(got+k)], speed)
		t.fade(out[ch*got:ch*(got+k)], ch)
		got += k
		if fading && t.fadeOut == 0 {
			// Faded out: the tape plays on the reels asked for, fading in.
			if t.play != want {
				t.change(want)
			}
			t.fadeIn = t.span
			continue
		}
		if k == 0 {
			break
		}
	}
	return got
}

// fade has the frames of buf, of ch channels, fade out or in, as the tape
// changes its reels.
func (t *tape) fade(buf []float32, ch int) {
	for f := 0; f < len(buf)/ch && (t.fadeOut > 0 || t.fadeIn > 0); f++ {
		var g float32
		if t.fadeOut > 0 {
			t.fadeOut--
			g = float32(t.fadeOut) / float32(t.span)
		} else {
			t.fadeIn--
			g = 1 - float32(t.fadeIn)/float32(t.span)
		}
		for c := range ch {
			buf[ch*f+c] *= g
		}
	}
}

// roll moves up to len(out)/r.channels frames of the stretch, through the
// reels the tape plays on, into out, and returns how many.
func (t *tape) roll(s *stretcher, r *ring, out []float32, speed float64) int {
	if t.play == nil {
		return s.read(r, out, speed)
	}
	ch := r.channels
	c := t.play.of(ch)
	n, got := len(out)/ch, 0
	for {
		read, wrote := c.Process(t.in[:ch*t.have], out[ch*got:ch*n])
		copy(t.in[:], t.in[ch*read:ch*t.have])
		t.have -= read
		t.fed += int64(read)
		t.made += int64(wrote)
		got += wrote
		if got == n || t.drained {
			return got
		}
		// The converter took all it held: the stretch gives more.
		k := s.read(r, t.in[:ch*tapeBlock], speed)
		if k > 0 {
			t.have = k
			continue
		}
		if r.done.Load() && r.readable() == 0 && !s.pending(r) {
			// The end of the track: the converter gives what it held back.
			k := c.Flush(out[ch*got : ch*n])
			t.made += int64(k)
			got += k
			t.drained = got < n
		}
		return got
	}
}

// held returns the frames of the stretch's output the tape holds and is
// yet to play, of r: what waits for the converter, and what it took and
// holds back.
func (t *tape) held(r *ring) float64 {
	if t.play == nil || r != t.src || t.drained {
		return 0
	}
	return max(0, float64(t.have)+float64(t.fed)-float64(t.made)*t.play.shift)
}

// pending reports whether the tape has more of r to play than the
// stretch has.
func (t *tape) pending(r *ring) bool {
	return t.play != nil && r == t.src && !t.drained
}
