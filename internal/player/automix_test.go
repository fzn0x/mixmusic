package player

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/automix"
	"github.com/fzn0x/mixmusic/internal/media"
)

// mixServices are the fake services, which measure the ends of songs as
// ends tells, by URL and part, and fail for the others, as for audio not
// downloaded yet.
type mixServices struct {
	*fakeServices
	mu   sync.Mutex
	ends map[mixKey]automix.Edge
}

func (s *mixServices) Measure(_ context.Context, _ Source, url string, part automix.Part) (automix.Edge, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e, ok := s.ends[mixKey{url, part}]; ok {
		return e, nil
	}
	return automix.Edge{}, errors.New("not downloaded yet")
}

func (s *mixServices) Measured(Source, string, automix.Part) (automix.Edge, bool) {
	return automix.Edge{}, false
}

// cueStream is the fake stream, which keeps the cues of its crossfades,
// and starts them at their time when it schedules.
type cueStream struct {
	*fakeStream
	schedules bool
	mu        sync.Mutex
	cues      []audio.Cue
}

func (s *cueStream) Crossfade(url string, d time.Duration, cue audio.Cue) error {
	s.mu.Lock()
	s.cues = append(s.cues, cue)
	s.mu.Unlock()
	return s.fakeStream.Crossfade(url, d, cue)
}

func (s *cueStream) SchedulesMixes() bool { return s.schedules }

func (s *cueStream) lastCue() (audio.Cue, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.cues) == 0 {
		return audio.Cue{}, false
	}
	return s.cues[len(s.cues)-1], true
}

// newMixHarness is newHarness of a player whose services measure the ends
// of songs as ends tells, and whose stream schedules crossfades when
// schedules is set.
func newMixHarness(t *testing.T, schedules bool, ends map[mixKey]automix.Edge, setup ...func(*fakeServices)) (*harness, *cueStream) {
	t.Helper()
	h := &harness{t: t, svc: newServices(), stream: &fakeStream{}, device: &fakeDevice{}}
	for _, fn := range setup {
		fn(h.svc)
	}
	s := &cueStream{fakeStream: h.stream, schedules: schedules}
	h.p = New(&mixServices{fakeServices: h.svc, ends: ends}, s, h.device, Saved{})
	h.stream.p = h.p
	t.Cleanup(h.p.Close)
	return h, s
}

// gridEdge is the edge of a song's end or start, from from to to, its
// sound ending or starting at sound, of beats at bpm from first to last.
func gridEdge(from, to, sound, first, last time.Duration, bpm float64) automix.Edge {
	period := time.Duration(float64(time.Minute) / bpm)
	return automix.Edge{From: from, To: to, Sound: sound, Grid: automix.Grid{
		First: first, Period: period, Beats: int((last-first)/period) + 1, Confidence: 0.9, DownbeatConfidence: 1,
	}}
}

// measured plays a and b, and those of ids after them, and has the player
// measure a's end and b's start, b preloaded.
func measured(t *testing.T, h *harness, ids ...string) {
	t.Helper()
	h.p.PlayTracks(tracks(append([]string{"a", "b"}, ids...)...), 0)
	h.wait("a playing", playing("a"))
	h.p.Time(11*time.Second, 200*time.Second)
	h.wait("b preloaded", func(*Player) bool { return h.stream.has("preload url:yt:b") })
	h.p.Time(12*time.Second, 200*time.Second)
	h.wait("both measured", func(p *Player) bool {
		_, a := p.mix.edges[mixKey{"url:yt:a", automix.End}]
		_, b := p.mix.edges[mixKey{"url:yt:b", automix.Start}]
		return a && b
	})
}

// TestCrossfadeSkipsSilence ends the fade where the song ending falls
// silent, and starts the next past its silence, with Automix off.
func TestCrossfadeSkipsSilence(t *testing.T) {
	ends := map[mixKey]automix.Edge{
		{"url:yt:a", automix.End}:   {From: 130 * time.Second, To: 200 * time.Second, Sound: 190 * time.Second},
		{"url:yt:b", automix.Start}: {To: 45 * time.Second, Sound: 2 * time.Second},
	}
	h, s := newMixHarness(t, false, ends, func(f *fakeServices) { f.settings.Crossfade = 5 })
	measured(t, h)
	h.p.Time(184500*time.Millisecond, 200*time.Second)
	h.on(func(*Player) {})
	if n := h.stream.count("crossfade"); n != 0 {
		t.Fatalf("crossfaded before the fade's start: %q", h.stream.copy())
	}
	h.p.Time(185*time.Second, 200*time.Second)
	h.wait("b crossfading in", playing("b"))
	cue, _ := s.lastCue()
	if got := h.stream.with("crossfade"); len(got) != 1 || got[0] != "crossfade url:yt:b 5s" || cue.Start != 2*time.Second || cue.Blend != nil {
		t.Errorf("crossfaded %q, from %v, blended %+v", got, cue.Start, cue.Blend)
	}
	h.on(func(p *Player) {
		if p.s.Mix != nil && p.s.Mix.UID == p.s.Queue[p.s.Index].UID {
			t.Errorf("a plan of the track before shows: %+v", p.s.Mix)
		}
	})
}

// TestCrossfadeAsBeforeUnmeasured fades as before while neither song is
// measured.
func TestCrossfadeAsBeforeUnmeasured(t *testing.T) {
	h, s := newMixHarness(t, true, nil, func(f *fakeServices) { f.settings.Crossfade = 5 })
	h.p.PlayTracks(tracks("a", "b"), 0)
	h.wait("a playing", playing("a"))
	h.p.Time(11*time.Second, 200*time.Second)
	h.wait("b preloaded", func(*Player) bool { return h.stream.has("preload url:yt:b") })
	h.p.Time(196*time.Second, 200*time.Second)
	h.wait("b crossfading in", playing("b"))
	if cue, _ := s.lastCue(); cue.At != 0 || cue.Start != 0 {
		t.Errorf("crossfaded at %v from %v", cue.At, cue.Start)
	}
}

// automixEnds are a's end and b's start, both at 124 BPM, a's sound
// ending at 199 s, b's starting at 0.5 s.
func automixEnds() map[mixKey]automix.Edge {
	return map[mixKey]automix.Edge{
		{"url:yt:a", automix.End}:   gridEdge(130*time.Second, 200*time.Second, 199*time.Second, 131*time.Second, 199*time.Second, 124),
		{"url:yt:b", automix.Start}: gridEdge(0, 45*time.Second, 500*time.Millisecond, 500*time.Millisecond, 45*time.Second, 124),
	}
}

// TestAutomixSchedulesTheBlend tells the engine, a few seconds ahead, the
// time of the song ending the blend starts at, and takes the next song as
// current once the engine tells it started.
func TestAutomixSchedulesTheBlend(t *testing.T) {
	h, s := newMixHarness(t, true, automixEnds(), func(f *fakeServices) { f.settings.Automix = true })
	measured(t, h)
	var plan Mix
	h.wait("a plan", func(p *Player) bool {
		p.onProgress()
		if p.s.Mix != nil {
			plan = *p.s.Mix
		}
		return p.s.Mix != nil && p.s.Mix.Measured
	})
	if plan.Kind != automix.Matched || plan.Tempo < 123.99 || plan.Tempo > 124.01 || plan.Plan.Tempo != plan.Tempo {
		t.Errorf("a plan of %+v", plan)
	}
	// Further off than mixLead: not yet.
	h.p.Time(plan.Out-mixLead-time.Second, 200*time.Second)
	h.on(func(*Player) {})
	if n := h.stream.count("crossfade"); n != 0 {
		t.Fatalf("told before its lead: %q", h.stream.copy())
	}
	h.p.Time(plan.Out-2*time.Second, 200*time.Second)
	h.wait("the blend told", func(*Player) bool { return h.stream.count("crossfade") == 1 })
	cue, _ := s.lastCue()
	if cue.At != plan.Out || cue.Start != plan.In || cue.Blend == nil || cue.Blend.Speed != plan.Speed || cue.Blend.Swap != plan.Swap {
		t.Errorf("a cue of %+v, %+v, for a plan of %+v", cue, cue.Blend, plan.Plan)
	}
	h.on(func(p *Player) {
		if cur, _ := p.s.Current(); cur.Track.ID != "yt:a" {
			t.Errorf("%s is current before the blend started", cur.Track.ID)
		}
	})
	h.p.Mixed("url:yt:b")
	h.wait("b blending in", playing("b"))
}

// TestAutomixSeekCallsOffTheBlend lets go of a blend that waits for its
// time as the user seeks, and tells it again as the time comes.
func TestAutomixSeekCallsOffTheBlend(t *testing.T) {
	h, _ := newMixHarness(t, true, automixEnds(), func(f *fakeServices) { f.settings.Automix = true })
	measured(t, h)
	var out time.Duration
	h.wait("a plan", func(p *Player) bool {
		p.onProgress()
		if p.s.Mix != nil {
			out = p.s.Mix.Out
		}
		return p.s.Mix != nil && p.s.Mix.Measured
	})
	h.p.Time(out-2*time.Second, 200*time.Second)
	h.wait("the blend told", func(*Player) bool { return h.stream.count("crossfade") == 1 })
	h.p.Seek(100 * time.Second)
	h.wait("the blend let go", func(p *Player) bool { return !p.crossfading && p.mix.waiting == nil })
	h.p.Time(out-2*time.Second, 200*time.Second)
	h.wait("the blend told again", func(*Player) bool { return h.stream.count("crossfade") == 2 })
}

// TestAutomixStartsItselfWithoutAScheduler starts the blend as the time
// the player hears reaches it, when the stream can't start it at a time.
func TestAutomixStartsItselfWithoutAScheduler(t *testing.T) {
	h, s := newMixHarness(t, false, automixEnds(), func(f *fakeServices) { f.settings.Automix = true })
	measured(t, h)
	var out time.Duration
	h.wait("a plan", func(p *Player) bool {
		p.onProgress()
		if p.s.Mix != nil {
			out = p.s.Mix.Out
		}
		return p.s.Mix != nil && p.s.Mix.Measured
	})
	h.p.Time(out-time.Second, 200*time.Second)
	h.on(func(*Player) {})
	if n := h.stream.count("crossfade"); n != 0 {
		t.Fatalf("crossfaded before the blend's start: %q", h.stream.copy())
	}
	h.p.Time(out, 200*time.Second)
	h.wait("b blending in", playing("b"))
	if cue, _ := s.lastCue(); cue.At != 0 || cue.Blend == nil {
		t.Errorf("a cue of %+v", cue)
	}
}

func TestMixCountdown(t *testing.T) {
	m := Mix{Plan: automix.Plan{Kind: automix.Matched, Out: 100 * time.Second, Beat: 500 * time.Millisecond}, Measured: true}
	for _, c := range []struct {
		at   time.Duration
		want int
	}{
		{90 * time.Second, 0},
		{92 * time.Second, 16},
		{99 * time.Second, 2},
		{99600 * time.Millisecond, 1},
		{100 * time.Second, 0},
	} {
		if got := m.Countdown(c.at); got != c.want {
			t.Errorf("at %v: %d beats, want %d", c.at, got, c.want)
		}
	}
	m.Kind = automix.Fade
	if got := m.Countdown(99 * time.Second); got != 0 {
		t.Errorf("a fade counts %d beats down", got)
	}
}

// offlineMixServices are mixServices of a computer that holds the audio
// of the tracks of kept.
type offlineMixServices struct {
	*mixServices
	kept map[string]bool
}

func (s *offlineMixServices) Offline() bool { return false }

func (s *offlineMixServices) PlaysOffline(t media.Track) bool { return s.kept[t.ID] }

// TestMeasuresTheSecondSongAhead measures the start of the song after the
// next one when its audio is on the computer, and not when it isn't.
func TestMeasuresTheSecondSongAhead(t *testing.T) {
	for _, kept := range []bool{true, false} {
		h := &harness{t: t, svc: newServices(), stream: &fakeStream{}, device: &fakeDevice{}}
		h.svc.settings.Crossfade = 5
		ends := automixEnds()
		ends[mixKey{"url:yt:c", automix.Start}] = automix.Edge{To: 45 * time.Second, Sound: time.Second}
		svc := &offlineMixServices{mixServices: &mixServices{fakeServices: h.svc, ends: ends}, kept: map[string]bool{"yt:c": kept}}
		h.p = New(svc, h.stream, h.device, Saved{})
		h.stream.p = h.p
		measured(t, h, "c")
		h.p.Time(13*time.Second, 200*time.Second)
		if kept {
			h.wait("c's start measured", func(p *Player) bool {
				_, ok := p.mix.edges[mixKey{"url:yt:c", automix.Start}]
				return ok
			})
		} else {
			h.on(func(p *Player) {
				if p.mix.second != "" {
					t.Errorf("c, not on the computer, was asked for")
				}
			})
		}
		h.p.Close()
	}
}
