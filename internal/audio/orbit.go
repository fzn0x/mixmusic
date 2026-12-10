package audio

import (
	"math"
	"time"
)

// 8D's orbit (#547): the sound turns around the listener. On two channels,
// for headphones, a spherical head after C. P. Brown and R. O. Duda, "A
// structural model for binaural sound synthesis", IEEE Transactions on
// Speech and Audio Processing, 1998, keeps each ear's own channel: the ear
// turned from the sound hears it later, up to about 0.66 ms as the sound
// passes beside the head, as Woodworth's path around a head of 8.75 cm
// has it, and through the head's shadow, which takes some of its highs.
// The ear turned to it hears it as it is. A gain that follows the shadow
// keeps the level of music, whose power spreads evenly over its octaves,
// even around the circle. On 5.1, the left and the right of the sound
// turn around the five speakers, a third of the way between the fronts
// apart, each played on the two speakers beside it at a constant power;
// the bass channel stays. One orbit serves both decks, and goes on from
// track to track and across seeks; it stands still while the engine is
// paused, and fades in and out over orbitFade as a mood turns it on and
// off. It is skipped while off.

// Orbit is how 8D turns the sound around the listener.
type Orbit struct {
	On bool
	// Period is how long a turn takes: 8 s at 0, and from MinOrbit to
	// MaxOrbit.
	Period time.Duration
	// Reverse turns it from right to left across the front; else, from
	// left to right, clockwise seen from above.
	Reverse bool
}

// The periods an orbit turns in.
const (
	MinOrbit = time.Second
	MaxOrbit = time.Minute
)

const (
	// headRadius is the head's, in meters, and soundSpeed the speed of
	// sound, in meters a second: Brown and Duda's.
	headRadius = 0.0875
	soundSpeed = 343
	// headTime is the seconds sound takes to cross the head's radius.
	headTime = headRadius / soundSpeed
	// shadowMin and shadowAngle are the head shadow's least gain of the
	// highs, at shadowAngle from the ear: Brown and Duda's 0.1 at 150°.
	shadowMin   = 0.1
	shadowAngle = 150 * math.Pi / 180
	// shadowCorner is where the shadow's shelf turns, in radians a second:
	// 2c/a, 1.25 kHz.
	shadowCorner = 2 * soundSpeed / headRadius
	// orbitLine is the frames each ear's delay line holds: past the most
	// delay, 0.66 ms, with the frames its interpolation reads around it,
	// at the highest rate an output plays, 768 kHz.
	orbitLine = 1024
	// orbitFade is how long the orbit fades in and out over: 50 ms.
	orbitFade = 50 * time.Millisecond
)

// shadow returns the head shadow's gain of the highs at angle theta, in
// radians, from the ear: Brown and Duda's α(θ), 2 facing the sound, 0.1
// at 150° from it.
func shadow(theta float64) float64 {
	return 1 + shadowMin/2 + (1-shadowMin/2)*math.Cos(theta/shadowAngle*math.Pi)
}

// ear is how an ear hears the orbit's sound at a moment: delay frames
// late, through a shelf of b0, b1 and a1.
type ear struct {
	delay, b0, b1, a1 float32
}

// shelf returns the ear that hears the highs at gain alpha, delay frames
// late, of samples at rate: the bilinear transform of (αs + β)/(s + β),
// whose gain is 1 at 0 Hz and alpha at the highs. At alpha 1 it passes the
// sound as it is.
func shelf(alpha, delay float64, rate int) ear {
	k := 2 * float64(rate)
	a0 := k + shadowCorner
	return ear{
		delay: float32(delay),
		b0:    float32((alpha*k + shadowCorner) / a0),
		b1:    float32((shadowCorner - alpha*k) / a0),
		a1:    float32((shadowCorner - k) / a0),
	}
}

// pinkPower returns the power of the shelf of alpha for sound whose power
// spreads evenly over its octaves, from 20 Hz to 20 kHz, against its own:
// the mean of its power over the thirds of an octave there.
func pinkPower(alpha float64) float64 {
	const bands = 31
	var sum float64
	for b := range bands {
		w := 2 * math.Pi * 20 * math.Exp2(float64(b)/3)
		sum += (alpha*alpha*w*w + shadowCorner*shadowCorner) / (w*w + shadowCorner*shadowCorner)
	}
	return sum / bands
}

// ears is how both ears hear the orbit's sound with it at turn, a share of
// a turn clockwise from the front, and the gain that keeps its level.
type ears struct {
	side [2]ear
	gain float32
}

// earsAt returns how the ears hear the sound at turn, of samples at rate:
// the ear turned from it late and in the head's shadow, as Brown and
// Duda's model has it from the front, the other as it is.
func earsAt(turn float64, rate int) ears {
	s := math.Sin(2 * math.Pi * turn)
	// How far the sound is to the side, from 0 in front or behind to π/2
	// beside the head.
	lateral := math.Asin(min(math.Abs(s), 1))
	e := ears{side: [2]ear{shelf(1, 0, rate), shelf(1, 0, rate)}, gain: 1}
	if lateral == 0 {
		return e
	}
	far := 1 // the right, with the sound on the left
	if s > 0 {
		far = 0
	}
	alpha := shadow(math.Pi/2+lateral) / shadow(math.Pi/2)
	e.side[far] = shelf(alpha, headTime*(lateral+math.Sin(lateral))*float64(rate), rate)
	e.gain = float32(math.Sqrt(2 / (1 + pinkPower(alpha))))
	return e
}

// speakerTurns are the five speakers' places, as shares of a turn
// clockwise from the front, in order around: the centre, the right, the
// right surround, the left surround and the left; speakerChannels are
// their channels in a 5.1 frame.
var (
	speakerTurns    = [5]float64{0, 30.0 / 360, 110.0 / 360, 250.0 / 360, 330.0 / 360}
	speakerChannels = [5]int{2, 1, 5, 4, 0}
)

// pan returns the gains on the five speakers, in the order of
// speakerTurns, of a sound at turn: on the two beside it, at a constant
// power.
func pan(turn float64) [5]float32 {
	turn -= math.Floor(turn)
	var g [5]float32
	for i := range speakerTurns {
		from, to := speakerTurns[i], 1.0
		if i+1 < len(speakerTurns) {
			to = speakerTurns[i+1]
		}
		if turn < from || turn >= to {
			continue
		}
		p := (turn - from) / (to - from) * math.Pi / 2
		g[i] = float32(math.Cos(p))
		g[(i+1)%len(g)] = float32(math.Sin(p))
		break
	}
	return g
}

// sideTurn is how far the left and the right of the sound turn either side
// of where the orbit is: as far as the front speakers are from the centre.
const sideTurn = 30.0 / 360

// orbit is the stage of 8D, on the audio thread.
type orbit struct {
	// turn is where the sound is, a share of a turn clockwise from the
	// front; period and reverse are how it turns, as the last mood that
	// turned it on asked.
	turn    float64
	period  time.Duration
	reverse bool
	// mix is the share of the orbit's sound in what plays, which fades as
	// it turns on and off, and rate the rate of the samples it plays.
	mix  ramp
	rate int
	// rested is set while it is skipped, and ch is the channels it played
	// last: it starts from silence after either changes.
	rested bool
	ch     int
	// Each ear's delay line, written at at, and its shelf's memory.
	line   [2][orbitLine]float32
	at     int
	x1, y1 [2]float32
}

// setTo has the orbit fade in or out as o asks, turning as it asks.
func (o *orbit) setTo(set Orbit) {
	target := 0.0
	if set.On {
		target = 1
		o.period = set.Period
		if o.period == 0 {
			o.period = 8 * time.Second
		}
		o.period = min(max(o.period, MinOrbit), MaxOrbit)
		o.reverse = set.Reverse
	}
	if o.mix.target != target {
		o.mix.to(target, orbitFade, o.hz())
	}
}

// hz is the rate of the samples the orbit plays: Rate but as rated says.
func (o *orbit) hz() int {
	if o.rate == 0 {
		return Rate
	}
	return o.rate
}

// process runs a quantum of frames of ch channels interleaved, 2 or 6,
// through the orbit, which moves on as it plays when moving.
func (o *orbit) process(buf []float32, ch int, moving bool) {
	if o.mix.value == 0 && o.mix.target == 0 {
		o.rested = true
		return
	}
	if o.rested || o.ch != ch {
		o.line, o.at, o.x1, o.y1 = [2][orbitLine]float32{}, 0, [2]float32{}, [2]float32{}
		o.rested, o.ch = false, ch
	}
	n := len(buf) / ch
	from := o.turn
	if moving {
		step := float64(n) / (o.period.Seconds() * float64(o.hz()))
		if o.reverse {
			step = -step
		}
		o.turn += step
	}
	to := o.turn
	o.turn -= math.Floor(o.turn)
	if ch == 2 {
		o.hear(buf, from, to)
	} else {
		o.spread(buf, ch, from, to)
	}
}

// hear plays the frames of buf, stereo, as the ears hear them while the
// sound moves from turn from to turn to over them.
func (o *orbit) hear(buf []float32, from, to float64) {
	a, b := earsAt(from, o.hz()), earsAt(to, o.hz())
	n := len(buf) / 2
	for f := range n {
		t := float32(f) / float32(n)
		m := float32(o.mix.next())
		g := a.gain + t*(b.gain-a.gain)
		for side := range 2 {
			p, q := a.side[side], b.side[side]
			x := buf[2*f+side]
			line := &o.line[side]
			line[o.at] = x
			y := tap(line, o.at, p.delay+t*(q.delay-p.delay))
			v := (p.b0+t*(q.b0-p.b0))*y + (p.b1+t*(q.b1-p.b1))*o.x1[side] - (p.a1+t*(q.a1-p.a1))*o.y1[side]
			if v > -tiny && v < tiny {
				v = 0
			}
			o.x1[side], o.y1[side] = y, v
			buf[2*f+side] = x + m*(g*v-x)
		}
		o.at = (o.at + 1) % orbitLine
	}
}

// tap returns the sound of line, written last at at, delay frames ago:
// between frames, by Lagrange's cubic through the four around it, or a
// straight line within a frame of the newest, which has none after it.
func tap(line *[orbitLine]float32, at int, delay float32) float32 {
	i := int(delay)
	fr := delay - float32(i)
	s := func(k int) float32 { return line[(at-k+orbitLine)%orbitLine] }
	if i == 0 {
		return s(0) + fr*(s(1)-s(0))
	}
	// The nodes are the frames i-1 to i+2 ago, and the delay 1+fr of them.
	u := 1 + fr
	h0 := -(u - 1) * (u - 2) * (u - 3) / 6
	h1 := u * (u - 2) * (u - 3) / 2
	h2 := -u * (u - 1) * (u - 3) / 2
	h3 := u * (u - 1) * (u - 2) / 6
	return h0*s(i-1) + h1*s(i) + h2*s(i+1) + h3*s(i+2)
}

// spread plays the frames of buf, of 5.1's six channels, around the five
// speakers while the sound moves from turn from to turn to over them: its
// left, the left with the left surround and half the centre's power, and
// its right likewise, a third of the way between the fronts either side of
// where it is.
func (o *orbit) spread(buf []float32, ch int, from, to float64) {
	la, ra := pan(from-sideTurn), pan(from+sideTurn)
	lb, rb := pan(to-sideTurn), pan(to+sideTurn)
	const half = 0.70710677
	n := len(buf) / ch
	for f := range n {
		t := float32(f) / float32(n)
		m := float32(o.mix.next())
		fr := buf[f*ch : f*ch+ch]
		l := fr[0] + half*fr[2] + fr[4]
		r := fr[1] + half*fr[2] + fr[5]
		for i, c := range speakerChannels {
			wet := (la[i]+t*(lb[i]-la[i]))*l + (ra[i]+t*(rb[i]-ra[i]))*r
			fr[c] += m * (wet - fr[c])
		}
	}
}
