package audio

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

// kicks is kicksAt 120 beats a minute.
func kicks(secs int, volume float64, hits func(beat int) float64) []float32 {
	return kicksAt(120, secs, volume, hits)
}

// kicksAt is secs of a song at tempo beats a minute, mono at Rate: a kick drum
// on each beat as loud as hits says, over a pad and a hat between the beats.
func kicksAt(tempo, secs int, volume float64, hits func(beat int) float64) []float32 {
	out := make([]float32, secs*Rate)
	beat := 60 * Rate / tempo
	for i := range out {
		t := float64(i%beat) / Rate
		// A drum's: from 160 Hz down to 50, gone in a fifth of a second.
		v := hits(i/beat) * math.Exp(-t/0.06) * math.Sin(2*math.Pi*(50*t+110*0.03*(1-math.Exp(-t/0.03))))
		at := float64(i) / Rate
		v += 0.1 * (math.Sin(2*math.Pi*330*at) + math.Sin(2*math.Pi*440*at))
		if h := (i + beat/2) % beat; h < Rate/50 {
			v += 0.2 * math.Sin(2*math.Pi*8000*at)
		}
		out[i] = float32(volume * v)
	}
	return out
}

// beatsOf are the times of the beats Beats finds in song, in seconds, read
// every step samples from an analyser that plays it.
func beatsOf(song []float32, step int) (at []float64) {
	a, b := newAnalyser(), &Beats{}
	stereo := make([]float32, 2*step)
	for i := 0; i+step <= len(song); i += step {
		for j, v := range song[i : i+step] {
			stereo[2*j], stereo[2*j+1] = v, v
		}
		a.writeInput(stereo, 2)
		if a.beats(b) {
			at = append(at, float64(i+step)/Rate)
		}
	}
	return at
}

// TestBeats finds each beat of a song as it hits, whatever its volume and how
// often a picture asks, and only the strong ones.
func TestBeats(t *testing.T) {
	even := func(int) float64 { return 0.6 }
	// 200 beats a minute.
	faster := kicksAt(200, 6, 1, even)
	for _, c := range []struct {
		name   string
		song   []float32
		step   int
		every  float64
		within int
	}{
		{"at 60 frames a second", kicks(8, 1, even), Rate / 60, 0.5, 16},
		{"at 15 frames a second", kicks(8, 1, even), Rate / 15, 0.5, 16},
		{"quiet", kicks(8, 0.001, even), Rate / 20, 0.5, 16},
		{"too fast for each", faster, Rate / 20, 0.6, 10},
		{"every other one strong", kicks(8, 1, func(b int) float64 { return []float64{0.6, 0.4}[b%2] }), Rate / 20, 1, 8},
	} {
		at := beatsOf(c.song, c.step)
		if len(at) != c.within {
			t.Errorf("%s: %d beats, not %d: %.2f", c.name, len(at), c.within, at)
			continue
		}
		for i, v := range at {
			// As a frame's worth of the song came, and a few blocks of it.
			if late := v - float64(i)*c.every; late < 0 || late > float64(c.step)/Rate+0.03 {
				t.Errorf("%s: beat %d was heard %.3f s after it hit", c.name, i, late)
			}
		}
	}
}

// TestBeatsTurnedDown finds the beats again soon after the volume went down,
// and at once after it went up.
func TestBeatsTurnedDown(t *testing.T) {
	even := func(int) float64 { return 0.6 }
	for _, c := range []struct {
		name         string
		first, then  float64
		soonest, end float64
	}{
		{"by 12 dB", 1, 0.25, 4, 7},
		{"by 20 dB", 1, 0.1, 4, 7.6},
		{"up by 12 dB", 0.25, 1, 4, 4.6},
	} {
		at := beatsOf(append(kicks(4, c.first, even), kicks(8, c.then, even)...), Rate/20)
		i := slices.IndexFunc(at, func(v float64) bool { return v >= c.soonest })
		if i < 0 || at[i] > c.end {
			t.Errorf("%s, 4 seconds in: the beats are %.2f", c.name, at)
			continue
		}
		for j := i + 1; j < len(at); j++ {
			if gap := at[j] - at[j-1]; gap < 0.44 || gap > 0.56 {
				t.Errorf("%s: %.2f s between the beats at %.2f and %.2f", c.name, gap, at[j-1], at[j])
			}
		}
	}
}

// TestBeatsOfAFastSong counts every other beat of a song about as fast as beats
// count, from its second one on, rather than now each and now every other; and
// each beat of a song a little slower.
func TestBeatsOfAFastSong(t *testing.T) {
	for _, c := range []struct {
		bpm   int
		every float64
	}{{172, 2 * 60.0 / 172}, {166, 60.0 / 166}} {
		at := beatsOf(kicksAt(c.bpm, 12, 1, func(int) float64 { return 0.6 }), Rate/60)
		if want := int(12 / c.every); len(at) < want-1 {
			t.Errorf("at %v a minute: %d beats, not about %d", c.bpm, len(at), want)
		}
		for i := 2; i < len(at); i++ {
			if gap := at[i] - at[i-1]; gap < c.every-0.05 || gap > c.every+0.05 {
				t.Errorf("at %v a minute: %.2f s between the beats at %.2f and %.2f, not %.2f", c.bpm, gap, at[i-1], at[i], c.every)
			}
		}
	}
}

// TestBeatsAfterAnExtraKick goes on with each beat of songs a little slower
// than beats count at, after one kick between two of them.
func TestBeatsAfterAnExtraKick(t *testing.T) {
	for _, bpm := range []int{143, 150, 160, 168} {
		even := func(int) float64 { return 0.6 }
		song := kicksAt(bpm, 12, 1, even)
		beat := 60 * Rate / bpm
		for i, v := range kicksAt(bpm, 1, 1, even)[:beat/2] {
			song[8*beat+beat/2+i] += v
		}
		at := beatsOf(song, Rate/60)
		if want := 12 * bpm / 60; len(at) < want-2 {
			t.Errorf("at %d a minute: %d beats, not about %d: %.2f", bpm, len(at), want, at)
		}
	}
}

// TestBeatsAsNotesRingOut finds a beat as each low note is struck, and none as
// it rings out, for seconds.
func TestBeatsAsNotesRingOut(t *testing.T) {
	for _, hz := range []float64{41, 55, 82} {
		for _, c := range []struct{ lasts, every float64 }{{0.5, 10}, {1.5, 10}, {4, 10}, {1.2, 4}} {
			song := make([]float32, 10*Rate)
			for i := range song {
				at := float64(i) / Rate
				since := math.Mod(at, c.every)
				song[i] = float32(0.6*math.Exp(-since/c.lasts)*math.Sin(2*math.Pi*hz*since) + 0.05*math.Sin(2*math.Pi*330*at))
			}
			if at, want := beatsOf(song, Rate/20), int(math.Ceil(10/c.every)); len(at) != want {
				t.Errorf("notes of %v Hz, one each %v s, that ring for %v: %d beats, not %d: %.2f", hz, c.every, c.lasts, len(at), want, at)
			}
		}
	}
}

// TestBeatsOfABreak finds one at most in what rumbles under a break without a
// bass.
func TestBeatsOfABreak(t *testing.T) {
	rest := make([]float32, 10*Rate)
	noise := rand.New(rand.NewPCG(1, 2))
	for i := range rest {
		rest[i] = float32(noise.Float64()*2 - 1)
	}
	var low biquad
	low.set(lowPass, 150, math.Sqrt2/2, 0, Rate)
	low.process(rest, 1)
	by := 0.3 / 30 / math.Sqrt(squares(rest)/float64(len(rest)))
	for i := range rest {
		rest[i] = float32(float64(rest[i])*by + 0.3*math.Sqrt2*math.Sin(2*math.Pi*330*float64(i)/Rate))
	}
	at := beatsOf(append(kicks(4, 1, func(int) float64 { return 0.6 }), rest...), Rate/20)
	if n := len(at); n > 9 {
		t.Errorf("%d beats, not the 8 before the break and one: %.2f", n, at)
	}
}

// TestBeatsOfNone finds no beats in silence, in a song without a bass, and
// but the first of a bass that goes on.
func TestBeatsOfNone(t *testing.T) {
	tone := func(hz, v float64) []float32 {
		out := make([]float32, 6*Rate)
		for i := range out {
			// It fades in, as a tone cut off at its start clicks.
			out[i] = float32(v * min(float64(i)/(Rate/20), 1) * math.Sin(2*math.Pi*hz*float64(i)/Rate))
		}
		return out
	}
	for _, c := range []struct {
		name string
		song []float32
		want int
	}{
		{"silence", make([]float32, 6*Rate), 0},
		{"a cymbal", tone(9000, 0.5), 0},
		{"a low note held", tone(55, 0.5), 1},
	} {
		if at := beatsOf(c.song, Rate/20); len(at) != c.want {
			t.Errorf("%s: %d beats, not %d: %.2f", c.name, len(at), c.want, at)
		}
	}
}

// TestBeatsAfterAWhile goes on from the last samples kept, once a picture
// asks again, and from another analyser's.
func TestBeatsAfterAWhile(t *testing.T) {
	a, b := newAnalyser(), &Beats{}
	a.writeInput(make([]float32, 2*3*heardFrames), 2)
	if a.beats(b) || b.read != 3*heardFrames {
		t.Errorf("read %d of %d samples", b.read, 3*heardFrames)
	}
	fresh := newAnalyser()
	fresh.writeInput(make([]float32, 2*FFTSize), 2)
	if fresh.beats(b) || b.read != FFTSize {
		t.Errorf("of another analyser, read %d of %d samples", b.read, FFTSize)
	}
}
