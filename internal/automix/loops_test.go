package automix

import (
	"math"
	"testing"
	"time"
)

// loopable is the automix options of a loop mix.
var loopable = Options{Automix: true, Bars: 8, Fade: 6 * time.Second, Loops: true}

// instrumental marks s as a song whose lyrics tell it sings nowhere.
func instrumental(s Song) Song {
	s.VocalsKnown = true
	return s
}

// TestPlanLoopsFarTempos bridges 95 into 125 BPM on loops: 4 bars of the
// song ending, on a downbeat in its last minute, the next from its first
// downbeat, the tempo gliding 30 BPM over 12 bars.
func TestPlanLoopsFarTempos(t *testing.T) {
	out := instrumental(ending(200*time.Second, 199*time.Second, 95, 0.9))
	next := instrumental(starting(180*time.Second, time.Second, 125, 0.9))
	p := Make(out, next, loopable)
	if p.Kind != Loops || p.Why != Planned {
		t.Fatalf("a plan of %+v", p)
	}
	ga, gb := out.Edge.Grid, next.Edge.Grid
	k := int(math.Round(float64(p.Out-ga.First) / float64(ga.Period)))
	if ga.Beat(k) != p.Out || !ga.IsDownbeat(k) || p.Out < out.Edge.Sound-loopSpan {
		t.Errorf("the loop starts at %v, off the downbeats or the last minute", p.Out)
	}
	if p.Loop.Bars != 4 || p.End != p.Out+16*ga.Period || p.End > out.Edge.Sound+ga.Period/2 {
		t.Errorf("a loop of %d bars from %v to %v, the sound ending at %v", p.Loop.Bars, p.Out, p.End, out.Edge.Sound)
	}
	if p.In != gb.First || p.Loop.NextBars != 4 || p.Loop.NextBeat != gb.Period || p.Loop.Per != 1 {
		t.Errorf("the next song's loop: %+v from %v", p.Loop, p.In)
	}
	if p.Loop.Glide != 12 || p.Beats != 4*(LoopEnter+12+LoopLeave+LoopSettle) || p.Beat != ga.Period {
		t.Errorf("a glide of %d bars, a blend of %d beats", p.Loop.Glide, p.Beats)
	}
	if want := loopHeard(ga.Tempo(), gb.Tempo(), 12); p.Fade != want {
		t.Errorf("a blend of %v heard, want %v", p.Fade, want)
	}
	// The tempo glides 2.5 BPM a bar at most.
	if d := math.Abs(gb.Tempo()-ga.Tempo()) / float64(p.Loop.Glide); d > glideStep {
		t.Errorf("the tempo glides %.2f BPM a bar", d)
	}
	// Without loops, as when the engine can't start the blend at a time,
	// it is on the beat as before.
	if p := Make(out, next, automix); p.Kind != OnBeat || p.Why != TempoApart {
		t.Errorf("without loops, a plan of %+v", p)
	}
}

// TestPlanLoopsOnlySongsWhoseLyricsTell has no loop mix for a song whose
// lyrics don't tell when it sings, nor one that sings through every bar.
func TestPlanLoopsOnlySongsWhoseLyricsTell(t *testing.T) {
	out := ending(200*time.Second, 199*time.Second, 95, 0.9)
	next := instrumental(starting(180*time.Second, time.Second, 125, 0.9))
	if p := Make(out, next, loopable); p.Kind != OnBeat {
		t.Errorf("unknown vocals: a plan of %+v", p)
	}
	out = instrumental(out)
	next.Vocals = []Span{{0, 180 * time.Second}}
	if p := Make(out, next, loopable); p.Kind != OnBeat {
		t.Errorf("the next song sung throughout: a plan of %+v", p)
	}
}

// TestPlanLoopsBarsWithoutSinging loops the latest 4 bars without
// singing, else 2, or 1.
func TestPlanLoopsBarsWithoutSinging(t *testing.T) {
	out := instrumental(ending(200*time.Second, 199*time.Second, 120, 0.9))
	next := instrumental(starting(180*time.Second, 0, 160, 0.9))
	first := Make(out, next, loopable)
	if first.Kind != Loops || first.Loop.Bars != 4 {
		t.Fatalf("a plan of %+v", first)
	}
	bar := 4 * out.Edge.Grid.Period
	// Sung but for 2 bars: those loop.
	out.Vocals = []Span{{0, first.Out}, {first.Out + 2*bar, 200 * time.Second}}
	if p := Make(out, next, loopable); p.Kind != Loops || p.Loop.Bars != 2 || p.Out != first.Out {
		t.Errorf("2 bars without singing: a plan of %+v", p)
	}
	// A breath of 0.15 s, 3% of a bar of 2 s at most, leaves it unsung;
	// one of 0.25 s doesn't.
	out.Vocals = []Span{{first.Out + bar/2, first.Out + bar/2 + 50*time.Millisecond}}
	if p := Make(out, next, loopable); p.Kind != Loops || p.Out != first.Out || p.Loop.Bars != 4 {
		t.Errorf("a breath of 50 ms: a plan of %+v", p)
	}
	out.Vocals = []Span{{first.Out + bar/2, first.Out + bar/2 + 250*time.Millisecond}}
	if p := Make(out, next, loopable); p.Kind == Loops && p.Out <= first.Out && p.End > first.Out+bar/2 {
		t.Errorf("a run of 250 ms looped: a plan of %+v", p)
	}
	if !unsung([]Span{{0, 30 * time.Millisecond}, {time.Second, 1030 * time.Millisecond}}, 0, 2*time.Second) {
		t.Error("3% sung, in runs of 30 ms, counts as sung")
	}
	if unsung([]Span{{0, 40 * time.Millisecond}, {time.Second, 1030 * time.Millisecond}}, 0, 2*time.Second) {
		t.Error("3.5% sung counts as without singing")
	}
	if unsung([]Span{{0, 150 * time.Millisecond}, {100 * time.Millisecond, 210 * time.Millisecond}}, 0, 10*time.Second) {
		t.Error("a run of 210 ms, of two spans, counts as without singing")
	}
}

// TestPlanLoopsGlideWithinLimits halves or doubles the next song's tempo
// where that is nearer, and has no loop mix where the tempo would glide
// over more than 24 bars.
func TestPlanLoopsGlideWithinLimits(t *testing.T) {
	// 70 into 180: as 90, 20 BPM apart, over 8 bars, whole loops of the
	// next song's 4 bars taken at half its tempo, 2 of the blend's.
	out := instrumental(ending(200*time.Second, 199*time.Second, 70, 0.9))
	next := instrumental(starting(180*time.Second, 0, 180, 0.9))
	p := Make(out, next, loopable)
	if p.Kind != Loops || p.Loop.Per != 0.5 || p.Loop.Glide != 8 {
		t.Errorf("70 into 180: a plan of %+v", p)
	}
	// 100 into 150, taken as 75, the next song's loop 2 bars of the
	// blend: 10 bars of glide are whole loops.
	out = instrumental(ending(200*time.Second, 199*time.Second, 100, 0.9))
	next = instrumental(starting(180*time.Second, 0, 150, 0.9))
	if p := Make(out, next, loopable); p.Kind != Loops || p.Loop.Glide%2 != 0 || p.Loop.Glide < 10 {
		t.Errorf("100 into 150: a plan of %+v", p)
	}
	// 210 into 140: 70 BPM apart, 28 bars.
	out = instrumental(ending(200*time.Second, 199*time.Second, 210, 0.9))
	next = instrumental(starting(180*time.Second, 0, 140, 0.9))
	if p := Make(out, next, loopable); p.Kind != OnBeat {
		t.Errorf("210 into 140: a plan of %+v", p)
	}
	// 70 into 140 matches, halved: no loops.
	out = instrumental(ending(200*time.Second, 199*time.Second, 70, 0.9))
	next = instrumental(starting(180*time.Second, 0, 140, 0.9))
	if p := Make(out, next, loopable); p.Kind != Matched {
		t.Errorf("70 into 140: a plan of %+v", p)
	}
}

// TestPlanMatchesKeys moves the song ending's pitch toward the next one's
// key, rather than shorten the blend, as MatchKeys asks.
func TestPlanMatchesKeys(t *testing.T) {
	out := ending(200*time.Second, 199*time.Second, 120, 0.9)
	next := starting(180*time.Second, 0, 120, 0.9)
	out.Edge.Key, out.Edge.KeyConfidence = 1, 0.6   // C major
	next.Edge.Key, next.Edge.KeyConfidence = 3, 0.6 // D major
	o := automix
	o.MatchKeys = true
	p := Make(out, next, o)
	if p.Kind != Matched || !p.Clash || p.Shift != 2 || p.Beats != 32 {
		t.Errorf("a plan of %+v", p)
	}
	// Keys that don't clash don't move.
	next.Edge.Key = 8 // G major, a fifth up
	if p := Make(out, next, o); p.Clash || p.Shift != 0 {
		t.Errorf("C into G: a plan of %+v", p)
	}
}

func TestKeyShift(t *testing.T) {
	for _, c := range []struct {
		out, next Key
		want      int
	}{
		{1, 3, 2},   // C major into D major: up to it
		{3, 1, -2},  // D major into C major: down to it
		{1, 2, 1},   // C major into C# major: up to it
		{1, 12, -1}, // C major into B major: down to it
		{1, 7, 1},   // C major into F# major: up to C#, a fifth from it
		{1, 4, -2},  // C major into D# major: down to A#, a fifth from it
		{13, 15, 2}, // C minor into D minor
		{1, 13, 0},  // C major into C minor: no shift of 2 or fewer
		{1, 8, 0},   // into G major, a fifth: no clash
		{1, 22, 0},  // into A minor, its relative: no clash
		{1, 0, 0},   // an unknown key
	} {
		if got := keyShift(c.out, c.next); got != c.want {
			t.Errorf("%d into %d: shifted by %d, want %d", c.out, c.next, got, c.want)
		}
	}
	if k := Key(12).Shifted(1); k != 1 {
		t.Errorf("B major up 1 is %d, want C major", k)
	}
	if k := Key(13).Shifted(-1); k != 24 {
		t.Errorf("C minor down 1 is %d, want B minor", k)
	}
}
