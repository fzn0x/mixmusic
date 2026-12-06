package automix

import (
	"math"
	"testing"
	"time"
)

// gridOf returns a grid of bpm from first to last, its downbeats from the
// first beat, of confidence c.
func gridOf(bpm float64, first, last time.Duration, c float64) Grid {
	period := time.Duration(float64(time.Minute) / bpm)
	return Grid{First: first, Period: period, Beats: int((last-first)/period) + 1, Confidence: c, DownbeatConfidence: 1}
}

// ending is a song of length ending at sound, measured over its last 70
// s, at bpm.
func ending(length, sound time.Duration, bpm, c float64) Song {
	from := length - EndSpan
	return Song{Length: length, Speed: 1, Edge: &Edge{From: from, To: length, Sound: sound, Grid: gridOf(bpm, from+time.Second, sound, c)}}
}

// starting is a song of length whose sound starts at sound, measured
// over its first 45 s, at bpm.
func starting(length, sound time.Duration, bpm, c float64) Song {
	return Song{Length: length, Speed: 1, Edge: &Edge{To: StartSpan, Sound: sound, Grid: gridOf(bpm, sound, StartSpan, c)}}
}

var automix = Options{Automix: true, Bars: 8, Fade: 6 * time.Second}

func TestPlanFadesPastSilence(t *testing.T) {
	out := ending(200*time.Second, 190*time.Second, 120, 0.9)
	next := starting(180*time.Second, 2*time.Second, 120, 0.9)
	p := Make(out, next, Options{Fade: 6 * time.Second})
	if p.Kind != Fade || p.Why != AutomixOff || p.Out != 184*time.Second || p.End != 190*time.Second ||
		p.In != 2*time.Second || p.Fade != 6*time.Second {
		t.Errorf("a plan of %+v", p)
	}
	// At twice the speed, the fade's seconds are those heard.
	out.Speed = 2
	if p := Make(out, next, Options{Fade: 6 * time.Second}); p.Out != 178*time.Second || p.Fade != 6*time.Second {
		t.Errorf("at 2×, a plan of %+v", p)
	}
	// The next song starts a quarter of it in at most.
	next = starting(60*time.Second, 20*time.Second, 120, 0.9)
	if p := Make(out, next, Options{Fade: 6 * time.Second}); p.In != 15*time.Second {
		t.Errorf("the next song starts at %v", p.In)
	}
}

func TestPlanFadesUnmeasured(t *testing.T) {
	out := Song{Length: 200 * time.Second, Speed: 1}
	next := starting(180*time.Second, 2*time.Second, 120, 0.9)
	p := Make(out, next, automix)
	if p.Kind != Fade || p.Why != Unmeasured || p.Out != 194*time.Second || p.End != 200*time.Second || p.In != 2*time.Second {
		t.Errorf("a plan of %+v", p)
	}
	next.Edge = nil
	if p := Make(ending(200*time.Second, 190*time.Second, 120, 0.9), next, automix); p.Why != Unmeasured || p.In != 0 || p.End != 190*time.Second {
		t.Errorf("a plan of %+v", p)
	}
}

func TestPlanFadesShortSongs(t *testing.T) {
	out := ending(200*time.Second, 199*time.Second, 120, 0.9)
	next := starting(40*time.Second, 0, 120, 0.9)
	if p := Make(out, next, automix); p.Kind != Fade || p.Why != Short {
		t.Errorf("a plan of %+v", p)
	}
}

func TestPlanMatchesTheTempo(t *testing.T) {
	out := ending(200*time.Second, 199*time.Second, 124, 0.9)
	next := starting(180*time.Second, 500*time.Millisecond, 128, 0.9)
	p := Make(out, next, automix)
	if p.Kind != Matched || p.Why != Planned {
		t.Fatalf("a plan of %+v", p)
	}
	if want := 124.0 / 128; math.Abs(p.Speed-want) > 1e-6 {
		t.Errorf("the next song at %v, want %v", p.Speed, want)
	}
	ga, gb := out.Edge.Grid, next.Edge.Grid
	if p.Beats != 32 || p.Beat != ga.Period || p.End-p.Out != 32*ga.Period {
		t.Errorf("a blend of %d beats from %v to %v", p.Beats, p.Out, p.End)
	}
	k := int(math.Round(float64(p.Out-ga.First) / float64(ga.Period)))
	if ga.Beat(k) != p.Out || !ga.IsDownbeat(k) {
		t.Errorf("the blend starts at %v, off the downbeats", p.Out)
	}
	if p.End > out.Edge.Sound+ga.Period/2 || out.Edge.Sound-p.End > MaxCut {
		t.Errorf("the blend ends at %v, the sound at %v", p.End, out.Edge.Sound)
	}
	if p.In != gb.First {
		t.Errorf("the next song starts at %v, its first downbeat at %v", p.In, gb.First)
	}
	// Each of the next song's beats falls on one of the song ending's, as
	// heard: within a microsecond, from the grids alone.
	for j := range p.Beats {
		a := ga.Beat(k + j)
		b := gb.Beat(j)
		ua := float64(a - p.Out)
		ub := float64(b-p.In) / p.Speed
		if math.Abs(ua-ub) > float64(time.Microsecond) {
			t.Fatalf("beat %d: %v heard against %v", j, time.Duration(ua), time.Duration(ub))
		}
	}
	if p.Swap <= 0 || p.Swap > swapBy || p.Swap > time.Duration(swapLatest*float64(p.Fade)) || p.SwapFor != ga.Period/2 {
		t.Errorf("the bass hands over at %v of %v, over %v", p.Swap, p.Fade, p.SwapFor)
	}
	if p.Tempo != ga.Tempo() || p.NextTempo != gb.Tempo() {
		t.Errorf("tempos %v and %v", p.Tempo, p.NextTempo)
	}
}

func TestPlanMatchesAtTheSongSpeed(t *testing.T) {
	out := ending(200*time.Second, 199*time.Second, 124, 0.9)
	next := starting(180*time.Second, 0, 128, 0.9)
	out.Speed, next.Speed = 1.5, 1.5
	p := Make(out, next, automix)
	if want := 124 * 1.5 / 128; p.Kind != Matched || math.Abs(p.Speed-want) > 1e-6 {
		t.Errorf("at 1.5×, a plan of %+v, want a speed of %v", p, want)
	}
	if want := 32 * time.Duration(float64(out.Edge.Grid.Period)/1.5); (p.Fade - want).Abs() > time.Microsecond {
		t.Errorf("a blend of %v heard, want %v", p.Fade, want)
	}
}

func TestPlanHalvesOrDoublesTheTempo(t *testing.T) {
	out := ending(200*time.Second, 199*time.Second, 172, 0.9)
	next := starting(180*time.Second, 0, 87, 0.9)
	p := Make(out, next, automix)
	if want := 172.0 / 174; p.Kind != Matched || math.Abs(p.Speed-want) > 1e-6 {
		t.Errorf("a plan of %+v, want a speed of %v", p, want)
	}
}

func TestPlanOnTheBeat(t *testing.T) {
	// Too far apart to stretch: 100 against 140, which halved or doubled
	// is no nearer.
	out := ending(200*time.Second, 199*time.Second, 100, 0.9)
	next := starting(180*time.Second, time.Second, 140, 0.9)
	p := Make(out, next, automix)
	if p.Kind != OnBeat || p.Why != TempoApart || p.Speed != 0 || p.Beat != out.Edge.Grid.Period {
		t.Fatalf("a plan of %+v", p)
	}
	if p.In != time.Second || p.Fade < minBlend || p.Beats%4 != 0 {
		t.Errorf("a plan of %+v", p)
	}
	// Beats too unclear to match: on the beat still.
	next = starting(180*time.Second, time.Second, 100, 0.3)
	if p := Make(out, next, automix); p.Kind != OnBeat || p.Why != UnclearBeats {
		t.Errorf("a plan of %+v", p)
	}
	// Only the next song's beats clear: the song ending fades as long,
	// the next comes in on its downbeat.
	out = ending(200*time.Second, 199*time.Second, 100, 0.1)
	next = starting(180*time.Second, time.Second, 100, 0.9)
	if p := Make(out, next, automix); p.Kind != OnBeat || p.End != 199*time.Second || p.In != time.Second || p.Beats != 0 {
		t.Errorf("a plan of %+v", p)
	}
	// Neither: the fade.
	next = starting(180*time.Second, time.Second, 100, 0.1)
	if p := Make(out, next, automix); p.Kind != Fade || p.Why != NoBeats {
		t.Errorf("a plan of %+v", p)
	}
}

func TestPlanShortensClashingKeys(t *testing.T) {
	out := ending(200*time.Second, 199*time.Second, 120, 0.9)
	next := starting(180*time.Second, 0, 120, 0.9)
	out.Edge.Key, out.Edge.KeyConfidence = 1, 0.6   // C major
	next.Edge.Key, next.Edge.KeyConfidence = 3, 0.6 // D major
	p := Make(out, next, automix)
	if p.Kind != Matched || !p.Clash || p.Beats != clashBeats {
		t.Errorf("a plan of %+v", p)
	}
	// Unclear keys clash with none.
	next.Edge.KeyConfidence = 0.1
	if p := Make(out, next, automix); p.Clash || p.Beats != 32 {
		t.Errorf("a plan of %+v", p)
	}
}

func TestPlanBlendsWholeBarsOfFourSeconds(t *testing.T) {
	out := ending(200*time.Second, 199*time.Second, 200, 0.9)
	next := starting(180*time.Second, 0, 200, 0.9)
	for _, bars := range []int{4, 8, 16, 32} {
		o := automix
		o.Bars = bars
		p := Make(out, next, o)
		if p.Kind != Matched || p.Bars() > bars || p.Beats%4 != 0 || p.Fade < minBlend {
			t.Errorf("at most %d bars: a plan of %+v", bars, p)
		}
	}
}

func TestPlanTakesAnExitSungLess(t *testing.T) {
	out := ending(200*time.Second, 199*time.Second, 120, 0.9)
	next := starting(180*time.Second, 0, 120, 0.9)
	o := automix
	o.Bars = 4
	first := Make(out, next, o)
	// Both sing through the first exit's blend; the song ending is
	// silent a bar earlier.
	out.Vocals = []Span{{first.Out - 2*time.Second + time.Millisecond, first.End}}
	next.Vocals = []Span{{0, time.Minute}}
	p := Make(out, next, o)
	if p.Out >= first.Out || p.End-p.Out != first.End-first.Out {
		t.Errorf("the blend from %v to %v, the first from %v to %v", p.Out, p.End, first.Out, first.End)
	}
	// Sung through everywhere, it stays.
	out.Vocals = []Span{{0, 200 * time.Second}}
	if p := Make(out, next, o); p.Out != first.Out {
		t.Errorf("the blend from %v, want %v", p.Out, first.Out)
	}
}
