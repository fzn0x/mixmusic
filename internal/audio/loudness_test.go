package audio

import (
	"context"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestLoudnessTrim brings tracks to -14 LKFS: loud ones down, and quiet
// ones up by 6 dB at most (#656).
func TestLoudnessTrim(t *testing.T) {
	for lkfs, want := range map[float64]float64{
		-7.93:  -6.07,
		-11.93: -2.07,
		-14:    0,
		-17:    3,
		-20:    6,
		-22:    6, // turned up by 6 dB at most: it plays at -16
		-24.39: 6,
		-70:    6,
		0:      -14,
		3:      0, // out of range: no measure a track can have
		-90:    0,
	} {
		if got := loudnessTrim(lkfs, -14); math.Abs(got-want) > 1e-9 {
			t.Errorf("loudnessTrim(%v, -14) = %v, want %v", lkfs, got, want)
		}
	}
	if got := loudnessTrim(math.NaN(), -14); got != 0 {
		t.Errorf("loudnessTrim(NaN) = %v", got)
	}
}

// TestLoudnessLevels brings tracks to the level chosen: a lower level
// turns more tracks down and further, a higher one more tracks up, each by
// 6 dB at most (#655, #656).
func TestLoudnessLevels(t *testing.T) {
	for _, c := range []struct {
		lkfs float64
		want map[float64]float64 // the trim at each level
	}{
		{-6, map[float64]float64{-20: -14, -14: -8, -11: -5, -7: -1}},
		{-9.5, map[float64]float64{-20: -10.5, -14: -4.5, -11: -1.5, -7: 2.5}},
		{-13, map[float64]float64{-20: -7, -14: -1, -11: 2, -7: 6}},
		{-24, map[float64]float64{-20: 4, -14: 6, -11: 6, -7: 6}},
	} {
		for level, want := range c.want {
			if got := loudnessTrim(c.lkfs, level); math.Abs(got-want) > 1e-9 {
				t.Errorf("loudnessTrim(%v, %v) = %v, want %v", c.lkfs, level, got, want)
			}
		}
	}
}

// measuredSource is a memSource whose track's loudness is known.
type measuredSource struct {
	memSource
	lkfs float64
}

func (m measuredSource) Loudness() (float64, bool) { return m.lkfs, true }

// measuredOpener opens files as fileOpener does, with the loudness a URL
// tells after #, as "track.webm#-8".
func measuredOpener(ctx context.Context, url string, interrupted func() bool) (Source, error) {
	path, lkfs, measured := strings.Cut(url, "#")
	src, err := fileOpener(ctx, path, interrupted)
	if err != nil || !measured {
		return src, err
	}
	v, err := strconv.ParseFloat(lkfs, 64)
	if err != nil {
		return nil, err
	}
	return measuredSource{src.(memSource), v}, nil
}

// newMeasuredEngine returns an engine as newTestEngine does, which opens
// tracks with measuredOpener, with Even loudness on.
func newMeasuredEngine(t *testing.T) (*Engine, *fakeDevice) {
	dev := &fakeDevice{}
	e := NewEngine(measuredOpener, dev.start, newRecorder())
	dev.e = e
	e.master = newSmoother(1, glide, Rate)
	unlimited(e)
	e.SetLoudness(true)
	t.Cleanup(e.Close)
	return e, dev
}

func TestEngineLoudness(t *testing.T) {
	want := reference(t, cuesFront)
	for url, db := range map[string]float64{
		cuesFront + "#-8":  -6, // a loud track, turned down from its first frame
		cuesFront + "#-17": 3,  // a quiet one, turned up
		cuesFront + "#-22": 6,  // a quieter one, turned up by 6 dB at most
		cuesFront:          0,  // one of no known loudness, as it is
	} {
		e, dev := newMeasuredEngine(t)
		e.Load(url, Cue{})
		buffered(t, e, 0, ringFrames/2)
		e.Play()
		got := dev.play(t, len(want)/2)
		g := float32(1 * 1 * math.Pow(10, db/20))
		for i := 2 * fadeFrames; i < len(want); i++ {
			if w := want[i] * g; got[i] != w {
				t.Fatalf("%s: frame %d: %v, want %v", url, i/2, got[i], w)
			}
		}
	}
}

// TestEngineLoudnessLevel plays a loud and a quiet track at levels Even
// loudness offers, each brought to the level from its first frame: down,
// or up by 6 dB at most.
func TestEngineLoudnessLevel(t *testing.T) {
	want := reference(t, cuesFront)
	for _, c := range []struct {
		url   string
		level float64
		db    float64
	}{
		{cuesFront + "#-8", -20, -12},
		{cuesFront + "#-8", -14, -6},
		{cuesFront + "#-8", -11, -3},
		{cuesFront + "#-8", -7, 1}, // quieter than the level: turned up
		{cuesFront + "#-20", -7, 6},
		{cuesFront + "#-20", -14, 6},
		{cuesFront + "#-20", -20, 0},
	} {
		e, dev := newMeasuredEngine(t)
		e.SetLoudnessLevel(c.level)
		e.Load(c.url, Cue{})
		buffered(t, e, 0, ringFrames/2)
		if l := loadedOf(t, e); l.Trim != c.db {
			t.Errorf("%s at %v: Loaded trim %v, want %v", c.url, c.level, l.Trim, c.db)
		}
		e.Play()
		got := dev.play(t, len(want)/2)
		g := float32(math.Pow(10, c.db/20))
		for i := 2 * fadeFrames; i < len(want); i++ {
			if w := want[i] * g; got[i] != w {
				t.Fatalf("%s at %v: frame %d: %v, want %v", c.url, c.level, i/2, got[i], w)
			}
		}
	}
}

// TestEngineLoudnessLevelSwitch glides a track that plays to the trim of
// a new level.
func TestEngineLoudnessLevelSwitch(t *testing.T) {
	want := reference(t, cuesFront)
	e, dev := newMeasuredEngine(t)
	e.Load(cuesFront+"#-8", Cue{})
	buffered(t, e, 0, ringFrames/2)
	e.Play()
	at := 4800
	dev.play(t, at)
	e.SetLoudnessLevel(-11)
	got := dev.play(t, int(frames(400*time.Millisecond)))
	g := math.Pow(10, -3.0/20)
	for f := int(frames(350 * time.Millisecond)); f < len(got)/2; f++ {
		if w := float64(want[2*(at+f)]) * g; math.Abs(float64(got[2*f])-w) > 1e-6 {
			t.Fatalf("frame %d, settled: %v, want %v", f, got[2*f], w)
		}
	}
}

func TestEngineLoudnessSwitch(t *testing.T) {
	want := reference(t, cuesFront)
	e, dev := newMeasuredEngine(t)
	e.Load(cuesFront+"#-8", Cue{})
	buffered(t, e, 0, ringFrames/2)
	e.Play()
	at := 4800
	dev.play(t, at)
	e.SetLoudness(false)
	// It glides back, as the volume does: close after 0.1 s, and the track
	// as it is once settled.
	got := dev.play(t, int(frames(400*time.Millisecond)))
	for f := int(frames(100 * time.Millisecond)); f < len(got)/2; f++ {
		for c := range 2 {
			w := want[2*(at+f)+c]
			if math.Abs(float64(got[2*f+c]-w)) > 0.01*math.Abs(float64(w))+1e-7 {
				t.Fatalf("frame %d after turning it off: %v, want %v", f, got[2*f+c], w)
			}
		}
	}
	for f := int(frames(350 * time.Millisecond)); f < len(got)/2; f++ {
		if got[2*f] != want[2*(at+f)] || got[2*f+1] != want[2*(at+f)+1] {
			t.Fatalf("frame %d, settled: %v, want %v", f, got[2*f:2*f+2], want[2*(at+f):2*(at+f)+2])
		}
	}
}

func TestEngineLoudnessCrossfade(t *testing.T) {
	a, b := reference(t, cuesFront), reference(t, speech)
	e, dev := newMeasuredEngine(t)
	e.Load(cuesFront+"#-8", Cue{})
	buffered(t, e, 0, ringFrames/2)
	e.Play()
	at := 188 * quantum
	dev.play(t, at)
	e.Preload(speech+"#-11", Cue{})
	buffered(t, e, 1, ringFrames/2)
	const fade = 300 * time.Millisecond
	if err := e.Crossfade(speech+"#-11", fade, Cue{}); err != nil {
		t.Fatal(err)
	}
	n := int(frames(fade)) + 4800
	got := dev.play(t, n)
	// Each track fades at its own level.
	ta, tb := math.Pow(10, -6.0/20), math.Pow(10, -3.0/20)
	gains := newEvenFade(frames(fade))
	for f := range n {
		ga, gb := gains.next()
		wa, wb := float32(ga*ta), float32(gb*tb)
		for c := range 2 {
			want := float32(0) + a[2*(at+f)+c]*wa
			want += b[2*f+c] * wb
			if got[2*f+c] != want {
				t.Fatalf("frame %d of the fade: %v, want %v", f, got[2*f+c], want)
			}
		}
	}
}
