package player

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/automix"
	"github.com/fzn0x/mixmusic/internal/media"
)

// sungServices are mixServices whose songs' lyrics tell when they sing,
// as vocals has it by track ID, once told is closed: a song not in it has
// no lyrics.
type sungServices struct {
	*mixServices
	vocals map[string]automix.Vocals
	told   chan struct{}
}

func (s *sungServices) Vocals(ctx context.Context, t media.Track) (automix.Vocals, error) {
	select {
	case <-s.told:
	case <-ctx.Done():
		return automix.Vocals{}, ctx.Err()
	}
	if v, ok := s.vocals[t.ID]; ok {
		return v, nil
	}
	return automix.Vocals{}, errors.New("no lyrics")
}

// newSungHarness is newMixHarness of services whose songs sing as sung
// tells.
func newSungHarness(t *testing.T, schedules bool, ends map[mixKey]automix.Edge, sung *sungServices, setup ...func(*fakeServices)) (*harness, *cueStream) {
	t.Helper()
	h := &harness{t: t, svc: newServices(), stream: &fakeStream{}, device: &fakeDevice{}}
	for _, fn := range setup {
		fn(h.svc)
	}
	s := &cueStream{fakeStream: h.stream, schedules: schedules}
	sung.mixServices = &mixServices{fakeServices: h.svc, ends: ends}
	h.p = New(sung, s, h.device, Saved{})
	h.stream.p = h.p
	t.Cleanup(h.p.Close)
	return h, s
}

// loopEnds are a's end at 95 BPM, its sound ending at 199 s, and b's start
// at 125 BPM, from 0.5 s: too far apart to match.
func loopEnds() map[mixKey]automix.Edge {
	return map[mixKey]automix.Edge{
		{"url:yt:a", automix.End}:   gridEdge(130*time.Second, 200*time.Second, 199*time.Second, 131*time.Second, 199*time.Second, 95),
		{"url:yt:b", automix.Start}: gridEdge(0, 45*time.Second, 500*time.Millisecond, 500*time.Millisecond, 45*time.Second, 125),
	}
}

// planOf waits for the plan of the current entry's blend that the seek
// bars mark, and returns it.
func planOf(t *testing.T, h *harness) Mix {
	t.Helper()
	var plan Mix
	h.wait("a plan marked", func(p *Player) bool {
		p.onProgress()
		if p.s.Mix != nil {
			plan = *p.s.Mix
		}
		return p.s.Mix != nil && p.s.Mix.Measured
	})
	return plan
}

// TestLoopMix bridges songs far apart in tempo on loops, once both songs'
// lyrics told when they sing: the seek bars mark the blend only then, and
// the engine is told the loops a few seconds ahead.
func TestLoopMix(t *testing.T) {
	instrumental := automix.Vocals{Known: true}
	sung := &sungServices{vocals: map[string]automix.Vocals{"yt:a": instrumental, "yt:b": instrumental}, told: make(chan struct{})}
	h, s := newSungHarness(t, true, loopEnds(), sung, func(f *fakeServices) { f.settings.Automix = true })
	measured(t, h)
	for range 3 {
		h.p.Time(13*time.Second, 200*time.Second)
		h.on(func(p *Player) {
			p.onProgress()
			if p.s.Mix == nil || p.s.Mix.Measured {
				t.Fatalf("marked before the lyrics told: %+v", p.s.Mix)
			}
		})
	}
	close(sung.told)
	plan := planOf(t, h)
	if plan.Kind != automix.Loops || plan.Loop.Bars != 4 || plan.Loop.NextBars != 4 || plan.Loop.Glide != 12 {
		t.Fatalf("a plan of %+v", plan.Plan)
	}
	h.p.Time(plan.Out-2*time.Second, 200*time.Second)
	h.wait("the blend told", func(*Player) bool { return h.stream.count("crossfade") == 1 })
	cue, _ := s.lastCue()
	if cue.At != plan.Out || cue.Start != plan.In || cue.Blend == nil || cue.Blend.Loops == nil {
		t.Fatalf("a cue of %+v, for a plan of %+v", cue, plan.Plan)
	}
	lp := cue.Blend.Loops
	if lp.Out.Bars != 4 || lp.Out.Beat != plan.Beat || lp.In.Bars != 4 || lp.In.Beat != plan.Loop.NextBeat || lp.In.Per != 1 ||
		lp.Enter != automix.LoopEnter || lp.Glide != 12 || lp.Leave != automix.LoopLeave || lp.Settle != automix.LoopSettle {
		t.Errorf("loops of %+v", lp)
	}
	h.p.Mixed("url:yt:b")
	h.wait("b looping in", playing("b"))
}

// TestLoopMixNeedsAScheduler and lyrics that tell: without either, the
// songs blend on the beat, as before.
func TestLoopMixNeedsAScheduler(t *testing.T) {
	instrumental := automix.Vocals{Known: true}
	for _, c := range []struct {
		name      string
		schedules bool
		vocals    map[string]automix.Vocals
	}{
		{"no scheduler", false, map[string]automix.Vocals{"yt:a": instrumental, "yt:b": instrumental}},
		{"no lyrics", true, map[string]automix.Vocals{"yt:a": instrumental}},
	} {
		t.Run(c.name, func(t *testing.T) {
			told := make(chan struct{})
			close(told)
			sung := &sungServices{vocals: c.vocals, told: told}
			h, _ := newSungHarness(t, c.schedules, loopEnds(), sung, func(f *fakeServices) { f.settings.Automix = true })
			measured(t, h)
			if plan := planOf(t, h); plan.Kind != automix.OnBeat || plan.Why != automix.TempoApart {
				t.Errorf("a plan of %+v", plan.Plan)
			}
		})
	}
}

// TestAutomixMatchesKeys moves the pitch of the song ending two semitones
// up, from C major toward the next song's D major, with Match keys on.
func TestAutomixMatchesKeys(t *testing.T) {
	for _, on := range []bool{false, true} {
		ends := automixEnds()
		a, b := ends[mixKey{"url:yt:a", automix.End}], ends[mixKey{"url:yt:b", automix.Start}]
		a.Key, a.KeyConfidence = 1, 0.6
		b.Key, b.KeyConfidence = 3, 0.6
		ends[mixKey{"url:yt:a", automix.End}], ends[mixKey{"url:yt:b", automix.Start}] = a, b
		h, s := newMixHarness(t, true, ends, func(f *fakeServices) { f.settings.Automix, f.settings.AutomixKeys = true, on })
		measured(t, h)
		plan := planOf(t, h)
		h.p.Time(plan.Out-2*time.Second, 200*time.Second)
		h.wait("the blend told", func(*Player) bool { return h.stream.count("crossfade") == 1 })
		cue, _ := s.lastCue()
		want := 0.0
		if on {
			want = math.Pow(2, 2.0/12)
		}
		if plan.Kind != automix.Matched || cue.Blend == nil || cue.Blend.Pitch != want || on != (plan.Shift == 2) {
			t.Errorf("Match keys %v: a plan of %+v, a pitch of %v", on, plan.Plan, cue.Blend)
		}
		h.p.Close()
	}
}
