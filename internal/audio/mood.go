package audio

import (
	"math"
	"time"
)

// Sound moods (#547): Slowed + reverb, Nightcore and 8D. A mood belongs to
// a track, as its speed does: a deck plays its track on a tape at the
// mood's shift, after its stretch (tape.go), so that its pitch moves with
// its tempo, and the stages after the mix take the reverb and the orbit of
// the mood of the active deck's track (orbit.go), the reverb in place of
// the room SetReverb set. A track fading out keeps its mood, and the
// stages keep the last mood while no track is loaded, so that its tail
// rings out between tracks.
//
// A pitch set (#652) plays on the same tape, at the track's tempo: the
// tape plays faster by the pitch, and the stretch slower by as much, as
// the ratio the tape took leaves it, so that the two together play the
// track at its speed, a live stream at its own.

// Mood is how a sound mood plays a track, and the pitch set. Its zero
// value is no mood: the track plays as it would without one, sample for
// sample.
type Mood struct {
	// Shift is the speed of the tape the track plays on, after the stretch
	// that plays it at its speed: its tempo and its pitch move together, as
	// a tape played faster or slower moves them. 0.85 plays it 2.81
	// semitones lower, 1.25 3.86 semitones higher; 0 and 1 play it as it
	// is. The tape's rate is a whole number of Hz, Shift·Rate rounded. A
	// live stream plays as it is, as it comes only as fast as it is
	// broadcast; under a shift, the speed slows so that the two together
	// play no faster than MaxSpeed.
	Shift float64
	// Reverb is the room the mood plays while its track is the active
	// deck's, in place of the one SetReverb set; off, that one plays.
	Reverb Reverb
	// Orbit turns the sound around the listener, as 8D does.
	Orbit Orbit
	// Pitch moves the track's pitch at its tempo, as a ratio of its own,
	// from MinPitch to MaxPitch: 2^(2/12) two semitones up, 0 and 1 its
	// own (#652). The tape plays faster by it, on Shift, and the stretch
	// slower by as much, so that the track plays at its speed. A live
	// stream takes it too, at its own speed, though not Shift.
	Pitch float64
}

// MinPitch and MaxPitch bound a Mood's Pitch: two octaves down at
// MinSpeed to one up at MaxSpeed, as a pitch set plays on a speed that
// moves the pitch too.
const (
	MinPitch = MinSpeed / 4
	MaxPitch = 2 * MaxSpeed
)

// The sound moods.
var (
	// Slowed plays a track at 0.85×, 2.81 semitones lower, in the hall,
	// at a wet level of 50% and a dry one of 80%.
	Slowed = Mood{Shift: 0.85, Reverb: Reverb{On: true, Room: RoomHall, Wet: 0.5, Dry: 0.8}}
	// Nightcore plays a track at 1.25×, 3.86 semitones higher, with no
	// reverb.
	Nightcore = Mood{Shift: 1.25}
	// EightD plays a track at 1×, turning around the head every 8 seconds
	// from left to right, in the hall at a wet level of 22% and a dry one
	// of 91%.
	EightD = Mood{Reverb: Reverb{On: true, Room: RoomHall, Wet: 0.22, Dry: 0.91}, Orbit: Orbit{On: true, Period: 8 * time.Second}}
)

// moodState is what the engine keeps of the moods, beside the decks: the
// stages' side of them. On the audio thread, but room, which SetReverb
// sets under the engine's mu.
type moodState struct {
	// room is the reverb SetReverb set, which plays while no mood's does.
	room Reverb
	// heard is the mood whose reverb and orbit the stages play, of the
	// active deck's track; told is set once they took one.
	heard Mood
	told  bool
	orbit orbit
}

// tune is what a deck needs to play in a mood: the mood, and its tape's
// reels, made off the audio thread; with a pitch, how much slower than its
// speed the stretch plays, and the reels of the pitch alone, which a live
// stream plays on.
type tune struct {
	mood  Mood
	reels *reels
	slow  float64
	keyed *reels
}

// tuneTo makes what a deck needs to play in m: its tape's reels, and the
// reverb's rooms when its reverb is on and they aren't made yet. Its
// caller doesn't hold mu.
func (e *Engine) tuneTo(m Mood) tune {
	if m.Reverb.On {
		e.readyRooms()
	}
	return tuneOf(m)
}

// tuneOf makes the reels of m's tape, at its shift and its pitch, off the
// audio thread. The stretch plays slower than the speed by the shift of
// the reels made, over the shift of the mood alone, which moves the
// tempo: by the pitch, as near as the reels play it.
func tuneOf(m Mood) tune {
	shift := 1.0
	if m.Shift > 0 && !math.IsInf(m.Shift, 0) {
		shift = m.Shift
	}
	key := keyOf(m.Pitch)
	t := tune{mood: m, reels: newReels(shift * key), slow: 1}
	if key == 1 {
		return t
	}
	heard := 1.0
	if t.reels != nil {
		heard = t.reels.shift
	}
	if t.slow = heard / shift; math.Abs(t.slow-1) < 1e-9 {
		t.slow = 1
	}
	t.keyed = t.reels
	if shift != 1 {
		t.keyed = newReels(key)
	}
	return t
}

// keyOf is a Mood's Pitch within MinPitch and MaxPitch: 1 for 0, or one
// that isn't a number.
func keyOf(p float64) float64 {
	if math.IsNaN(p) || math.IsInf(p, 0) || p <= 0 || math.Abs(p-1) < 1e-9 {
		return 1
	}
	return min(max(p, MinPitch), MaxPitch)
}

// take has the deck play in the mood t is of from now on: its tape fades
// to its reels (tape.go). Its caller holds mu.
func (d *deck) take(t tune) {
	d.mood = t.mood
	// The tape plays on the reels it has at the same shift, without a fade.
	if d.reels == nil || t.reels == nil || d.reels.shift != t.reels.shift {
		d.reels = t.reels
	}
	d.slow = t.slow
	if d.keyed == nil || t.keyed == nil || d.keyed.shift != t.keyed.shift {
		d.keyed = t.keyed
	}
}

// SetMood plays the active deck's track in mood m from now on, as SetSpeed
// changes its speed: its tape fades over to m's shift, and the stages
// after the mix to m's reverb and orbit. A track fading out keeps its
// mood. Its tape's converters and the reverb's rooms are made here, rather
// than on the audio thread.
func (e *Engine) SetMood(m Mood) {
	t := e.tuneTo(m)
	e.mu.Lock()
	if d := e.decks[e.active]; d != nil {
		d.take(t)
	}
	e.mu.Unlock()
}

// moods runs a quantum of frames of ch channels through the orbit, after
// having the stages take the mood of the active deck's track, as one that
// followed the track before brings its own (follow.go): on the audio
// thread, before the reverb. The orbit stands still while the engine is
// paused.
func (e *Engine) moods(buf []float32, ch int) {
	if d := e.decks[e.active]; d != nil && (!e.mood.told || d.mood != e.mood.heard) {
		e.mood.heard, e.mood.told = d.mood, true
		e.playRoom()
		e.mood.orbit.setTo(d.mood.Orbit)
	}
	e.mood.orbit.process(buf, ch, !e.paused)
}

// playRoom has the reverb glide to the room that plays: the mood's, while
// it has one and the rooms are made, else the one SetReverb set. Its
// caller holds mu.
func (e *Engine) playRoom() {
	r := e.mood.room
	if m := e.mood.heard.Reverb; m.On && e.verb.rooms != nil {
		r = m
	}
	e.verb.setTo(r)
}

// readyRooms makes the reverb's rooms, if they aren't made yet, here
// rather than on the audio thread. Its caller doesn't hold mu.
func (e *Engine) readyRooms() {
	e.mu.Lock()
	built, rate := e.verb.rooms != nil, e.verb.rate
	e.mu.Unlock()
	if built {
		return
	}
	rs := newRooms(rate)
	e.mu.Lock()
	if e.verb.rooms == nil && e.verb.rate == rate {
		e.verb.rooms = rs
	}
	e.mu.Unlock()
}
