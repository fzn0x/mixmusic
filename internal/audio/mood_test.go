package audio

import (
	"math"
	"testing"
	"time"
)

// TestEngineMoodReverb plays a mood's reverb in place of the room
// SetReverb set while the mood's track is the active deck's, and that room
// again once the mood goes; Reverb tells the room set all along.
func TestEngineMoodReverb(t *testing.T) {
	e, dev, _ := newTestEngine(t)
	room := Reverb{On: true, Room: RoomSmall, Wet: 0.3, Dry: 0.9}
	e.SetReverb(room)
	if err := e.Load(cuesFront, Cue{Autoplay: true, Mood: Slowed}); err != nil {
		t.Fatal(err)
	}
	buffered(t, e, 0, ringFrames/2)
	dev.play(t, 4800)
	e.mu.Lock()
	playing := e.verb.set
	e.mu.Unlock()
	if playing != Slowed.Reverb {
		t.Errorf("in Slowed, the reverb plays %+v", playing)
	}
	if got := e.Reverb(); got != room {
		t.Errorf("Reverb() is %+v, want the room set", got)
	}
	// The settings change the room meanwhile: the mood's plays on.
	other := Reverb{On: true, Room: RoomPlate, Wet: 0.4, Dry: 0.8}
	e.SetReverb(other)
	e.mu.Lock()
	playing = e.verb.set
	e.mu.Unlock()
	if playing != Slowed.Reverb {
		t.Errorf("a room set in Slowed plays %+v", playing)
	}
	e.SetMood(Mood{})
	dev.play(t, 480)
	e.mu.Lock()
	playing = e.verb.set
	e.mu.Unlock()
	if playing != other {
		t.Errorf("with the mood gone, the reverb plays %+v, want %+v", playing, other)
	}
}

// TestEngineMoodFollowsTheActiveDeck has the stages take the mood of the
// active deck's track as another takes over, and keep it while none is
// loaded, so that its tail rings out between tracks.
func TestEngineMoodFollowsTheActiveDeck(t *testing.T) {
	e := NewEngine(fileOpener, (&fakeDevice{}).start, newRecorder())
	t.Cleanup(e.Close)
	e.readyRooms()
	a := toneDeck(Rate, 440, false, Slowed)
	b := toneDeck(Rate, 440, false, EightD)
	out := make([]float32, 2*quantum)
	e.mu.Lock()
	e.decks[0], e.levels[0], e.paused = a, ramp{value: 1, target: 1}, false
	e.mu.Unlock()
	e.render(out, 2)
	if e.mood.heard != Slowed || e.verb.set != Slowed.Reverb {
		t.Errorf("the stages play %+v", e.mood.heard)
	}
	e.mu.Lock()
	e.decks[0], e.decks[1], e.active, e.levels[1] = nil, b, 1, ramp{value: 1, target: 1}
	e.mu.Unlock()
	e.render(out, 2)
	if e.mood.heard != EightD || e.verb.set != EightD.Reverb || e.mood.orbit.mix.target != 1 {
		t.Errorf("after the other deck took over, the stages play %+v", e.mood.heard)
	}
	e.mu.Lock()
	e.decks[1] = nil
	e.mu.Unlock()
	e.render(out, 2)
	if e.mood.heard != EightD || e.verb.set != EightD.Reverb {
		t.Errorf("with no track, the stages play %+v", e.mood.heard)
	}
}

// TestEngineOrbitPauses has the orbit stand still while the engine is
// paused, and carry on across a seek and into the next track.
func TestEngineOrbitPauses(t *testing.T) {
	e, dev, _ := newTestEngine(t)
	if err := e.Load(cuesFront, Cue{Autoplay: true, Mood: EightD}); err != nil {
		t.Fatal(err)
	}
	buffered(t, e, 0, ringFrames/2)
	dev.play(t, Rate/4)
	turn := func() float64 {
		e.mu.Lock()
		defer e.mu.Unlock()
		return e.mood.orbit.turn
	}
	moved := turn()
	if want := 0.25 / 8; math.Abs(moved-want) > 0.01 {
		t.Errorf("a quarter of a second in, the orbit is at %v, want about %v", moved, want)
	}
	e.Pause()
	dev.play(t, 4800)
	held := turn()
	dev.play(t, Rate/4)
	if turn() != held {
		t.Error("the orbit moved while paused")
	}
	e.Play()
	e.Seek(time.Second)
	buffered(t, e, 0, ringFrames/2)
	dev.play(t, 4800)
	if at := turn(); at <= held || at > held+0.02 {
		t.Errorf("after the seek, the orbit is at %v, was %v", at, held)
	}
	held = turn()
	if err := e.Load(speech, Cue{Autoplay: true, Mood: EightD}); err != nil {
		t.Fatal(err)
	}
	buffered(t, e, 0, ringFrames/2)
	dev.play(t, 4800)
	if at := turn(); at <= held || at > held+0.02 {
		t.Errorf("into the next track, the orbit is at %v, was %v", at, held)
	}
}

// TestEngineSlowedTime moves the track's time on at the rate heard: 0.85
// of a second for each second of Slowed.
func TestEngineSlowedTime(t *testing.T) {
	e, dev, _ := newTestEngine(t)
	if err := e.Load(cuesFront, Cue{Autoplay: true, Mood: Slowed}); err != nil {
		t.Fatal(err)
	}
	buffered(t, e, 0, ringFrames/2)
	dev.play(t, Rate/2)
	e.mu.Lock()
	pending := len(e.pending) / 2
	e.mu.Unlock()
	want := duration(int64(math.Round(float64(Rate/2+pending) * Slowed.Shift)))
	if p := e.Position(); p < want-2*time.Millisecond || p > want+2*time.Millisecond {
		t.Errorf("half a second of Slowed is %v of the track, want %v", p, want)
	}
}

// TestEngineSetMood has the active deck play in the mood set, at the
// speed it had: the rate heard is that speed on the mood's tape, and
// capped at MaxSpeed.
func TestEngineSetMood(t *testing.T) {
	e, _, _ := newTestEngine(t)
	if err := e.Load(cuesFront, Cue{Speed: 3}); err != nil {
		t.Fatal(err)
	}
	e.SetMood(Nightcore)
	e.mu.Lock()
	d := e.decks[e.active]
	mood, tempo, rate := d.mood, d.tempo(), d.rate()
	e.mu.Unlock()
	if mood != Nightcore || tempo != 2.4 || math.Abs(rate-MaxSpeed) > 1e-12 {
		t.Errorf("3× in Nightcore: mood %+v, at %v on the tape, heard at %v", mood, tempo, rate)
	}
}
