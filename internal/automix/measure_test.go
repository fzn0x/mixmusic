package automix

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"
)

const testRate = 48000

// song is a synthetic song: mono samples at testRate.
type song []float32

func silence(d time.Duration) song { return make(song, samples(d)) }

func samples(d time.Duration) int { return int(d.Seconds() * testRate) }

// clicks returns a click track of d at bpm: a short 2 kHz click on each
// beat, and a 60 Hz thump under each fourth, from the accent-th, as a
// kick on the downbeats; none when accent is negative.
func clicks(bpm float64, d time.Duration, accent int) song {
	s := make(song, samples(d))
	period := 60 / bpm * testRate
	for k := 0; ; k++ {
		at := int(math.Round(float64(k) * period))
		if at >= len(s) {
			break
		}
		for i := 0; i < testRate/20 && at+i < len(s); i++ {
			t := float64(i) / testRate
			v := 0.5 * math.Exp(-t/0.004) * math.Sin(2*math.Pi*2000*t)
			if accent >= 0 && k%4 == accent {
				v += 0.8 * math.Exp(-t/0.03) * math.Sin(2*math.Pi*60*t)
			}
			s[at+i] += float32(v)
		}
	}
	return s
}

// tones returns d of the pitch classes given sounding together, each in
// three octaves, at weights.
func tones(d time.Duration, weights map[int]float64) song {
	s := make(song, samples(d))
	for pc, w := range weights {
		for _, octave := range []float64{-1, 0, 1} {
			hz := 261.63 * math.Pow(2, float64(pc)/12+octave)
			for i := range s {
				s[i] += float32(0.05 * w * math.Sin(2*math.Pi*hz*float64(i)/testRate))
			}
		}
	}
	return s
}

func noise(d time.Duration, level float64) song {
	r := rand.New(rand.NewPCG(1, 2))
	s := make(song, samples(d))
	for i := range s {
		s[i] = float32(level * (2*r.Float64() - 1))
	}
	return s
}

func join(parts ...song) song {
	var s song
	for _, p := range parts {
		s = append(s, p...)
	}
	return s
}

// measure has a meter take in s, from time from of its song, a packet at
// a time as a decoder gives them.
func measure(s song, from time.Duration) *Meter {
	m := NewMeter(testRate, from)
	for i := 0; i < len(s); i += 960 {
		m.Write(s[i:min(i+960, len(s))])
	}
	return m
}

func within(got, want, by time.Duration) bool { return (got - want).Abs() <= by }

func TestTempoOfClickTracks(t *testing.T) {
	for _, bpm := range []float64{60, 90, 100, 120, 128, 140, 174, 200} {
		e := measure(clicks(bpm, 30*time.Second, -1), 0).Start()
		g := e.Grid
		if !g.Ok() {
			t.Errorf("%v BPM: no grid", bpm)
			continue
		}
		if math.Abs(g.Tempo()-bpm) > 0.05 {
			t.Errorf("%v BPM: a tempo of %.3f", bpm, g.Tempo())
		}
		if g.Confidence < 0.9 {
			t.Errorf("%v BPM: a confidence of %.2f", bpm, g.Confidence)
		}
		// Every beat of the grid on a click, within 3 ms.
		period := time.Duration(60 / bpm * float64(time.Second))
		for k := range g.Beats {
			at := g.Beat(k)
			click := time.Duration(math.Round(float64(at)/float64(period))) * period
			if !within(at, click, 3*time.Millisecond) {
				t.Errorf("%v BPM: beat %d at %v, the click at %v", bpm, k, at, click)
				break
			}
		}
		if g.First > period || g.Last() < 30*time.Second-2*period {
			t.Errorf("%v BPM: the grid runs from %v to %v of 30s", bpm, g.First, g.Last())
		}
	}
}

func TestDownbeatsOfAccentedClicks(t *testing.T) {
	for accent := range 4 {
		g := measure(clicks(124, 30*time.Second, accent), 0).Start().Grid
		k := 0
		for !g.IsDownbeat(k) {
			k++
		}
		period := 60.0 / 124
		beat := int(math.Round(g.Beat(k).Seconds() / period))
		if beat%4 != accent {
			t.Errorf("accent on %d: the downbeats from beat %d of the song", accent, beat)
		}
		if g.DownbeatConfidence < 0.5 {
			t.Errorf("accent on %d: a downbeat confidence of %.2f", accent, g.DownbeatConfidence)
		}
	}
}

func TestStartPastSilence(t *testing.T) {
	lead := 3200 * time.Millisecond
	e := measure(join(silence(lead), clicks(120, 40*time.Second, 0)), 0).Start()
	if !within(e.Sound, lead, 10*time.Millisecond) {
		t.Errorf("the sound starts at %v, want %v", e.Sound, lead)
	}
	if !e.Grid.Ok() || !within(e.Grid.First, lead, 3*time.Millisecond) {
		t.Errorf("the beats start at %v, want %v", e.Grid.First, lead)
	}
	if e.To != lead+40*time.Second {
		t.Errorf("measured to %v", e.To)
	}
}

func TestEndAtSilence(t *testing.T) {
	from := 2 * time.Minute
	e := measure(join(clicks(120, 50*time.Second, 0), silence(8*time.Second)), from).End()
	// The last click rings 20 ms past its beat.
	if want := from + 49*time.Second + 520*time.Millisecond; !within(e.Sound, want, 30*time.Millisecond) {
		t.Errorf("the sound ends at %v, want %v", e.Sound, want)
	}
	if !e.Grid.Ok() || math.Abs(e.Grid.Tempo()-120) > 0.05 {
		t.Errorf("a grid of %+v", e.Grid)
	}
	if e.Grid.Last() > e.Sound {
		t.Errorf("the beats run on to %v, past the sound's end at %v", e.Grid.Last(), e.Sound)
	}
}

func TestEndAtASilenceInside(t *testing.T) {
	// 40 s of music, 3 s of silence, and 6 s more: the song ends at the
	// silence, passing over 6 s of music.
	e := measure(join(noise(40*time.Second, 0.3), silence(3*time.Second), noise(6*time.Second, 0.3)), 0).End()
	if !within(e.Sound, 40*time.Second, 10*time.Millisecond) {
		t.Errorf("the sound ends at %v, want 40s", e.Sound)
	}
	// With 20 s after the silence, 12 s at most are passed over.
	e = measure(join(noise(40*time.Second, 0.3), silence(3*time.Second), noise(20*time.Second, 0.3)), 0).End()
	if want := 51 * time.Second; !within(e.Sound, want, 10*time.Millisecond) {
		t.Errorf("the sound ends at %v, want %v", e.Sound, want)
	}
}

func TestEndAtAFadeOut(t *testing.T) {
	// 30 s at full level, then down 60 dB over 15 s, and then silence:
	// faded out 30 dB under it, 7.5 s into the fade.
	loud := noise(30*time.Second, 0.5)
	fade := noise(15*time.Second, 0.5)
	for i := range fade {
		fade[i] *= float32(math.Pow(10, -60*float64(i)/float64(len(fade))/20))
	}
	e := measure(join(loud, fade, silence(5*time.Second)), 0).End()
	if want := 37500 * time.Millisecond; !within(e.Sound, want, 300*time.Millisecond) {
		t.Errorf("the sound ends at %v, want %v", e.Sound, want)
	}
}

func TestSilentThroughout(t *testing.T) {
	e := measure(silence(45*time.Second), 0).Start()
	if e.Sound != 0 || e.Grid.Ok() || e.Key != 0 {
		t.Errorf("silence measured as %+v", e)
	}
	e = measure(silence(70*time.Second), 0).End()
	if e.Sound != 0 {
		t.Errorf("silence ends at %v", e.Sound)
	}
}

func TestNoBeatsInNoise(t *testing.T) {
	g := measure(noise(30*time.Second, 0.3), 0).Start().Grid
	if g.Confidence >= 0.2 {
		t.Errorf("noise has beats of a confidence of %.2f", g.Confidence)
	}
}

func TestKeys(t *testing.T) {
	// The scale of each key, its tonic triad louder.
	major := map[int]float64{0: 3, 2: 1, 4: 2, 5: 1, 7: 2.5, 9: 1, 11: 1}
	minor := map[int]float64{0: 3, 2: 1, 3: 2, 5: 1, 7: 2.5, 8: 1, 10: 1}
	shift := func(m map[int]float64, by int) map[int]float64 {
		out := map[int]float64{}
		for pc, w := range m {
			out[(pc+by)%12] = w
		}
		return out
	}
	for _, c := range []struct {
		weights map[int]float64
		want    Key
	}{
		{major, 1},             // C major
		{shift(major, 7), 8},   // G major
		{shift(minor, 9), 22},  // A minor
		{shift(minor, 4), 17},  // E minor
		{shift(major, 10), 11}, // B♭ major
	} {
		e := measure(tones(10*time.Second, c.weights), 0).Start()
		k, conf := e.Key, e.KeyConfidence
		if k != c.want || conf < MinKeyConfidence {
			t.Errorf("key %d of confidence %.2f, want %d", k, conf, c.want)
		}
	}
}

func TestKeysClash(t *testing.T) {
	const (
		cMajor = Key(1)
		gMajor = Key(8)
		fMajor = Key(6)
		dMajor = Key(3)
		aMinor = Key(22)
		eMinor = Key(17)
		cMinor = Key(13)
	)
	for _, c := range []struct {
		a, b  Key
		clash bool
	}{
		{cMajor, cMajor, false},
		{cMajor, gMajor, false},
		{cMajor, fMajor, false},
		{cMajor, aMinor, false},
		{aMinor, eMinor, false},
		{cMajor, dMajor, true},
		{cMajor, cMinor, true},
		{cMajor, eMinor, true},
		{cMajor, 0, false},
	} {
		if got := c.a.Clashes(c.b); got != c.clash {
			t.Errorf("%d and %d clash: %v", c.a, c.b, got)
		}
	}
}

func BenchmarkMeasure(b *testing.B) {
	s := join(clicks(124, 70*time.Second, 0))
	for b.Loop() {
		measure(s, 0).End()
	}
}
