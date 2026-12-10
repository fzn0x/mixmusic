package player

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// tasting is services that hear what the player tells of the user's taste
// (#593).
type tasting struct {
	*fakeServices
	mu    *sync.Mutex
	calls *[]string
}

func (s tasting) TasteFinished(t media.Track) { s.note("finished " + t.ID) }
func (s tasting) TasteSkipped(t media.Track)  { s.note("skipped " + t.ID) }

func (s tasting) note(what string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	*s.calls = append(*s.calls, what)
}

// autoServices are tasting services that answer for autoplay's songs too.
type autoServices struct {
	tasting
	auto func(seed media.Track, queued []media.Track) ([]media.Track, error)
}

func (s autoServices) AutoRadio(_ context.Context, seed media.Track, queued []media.Track) ([]media.Track, error) {
	s.note("auto " + seed.ID)
	return s.auto(seed, queued)
}

// tasteHarness is a harness whose player hears on a clock the test moves.
type tasteHarness struct {
	*harness
	mu    sync.Mutex
	calls []string
	now   time.Time
}

func newTasteHarness(t *testing.T, auto func(media.Track, []media.Track) ([]media.Track, error), setup ...func(*fakeServices)) *tasteHarness {
	t.Helper()
	th := &tasteHarness{now: time.Date(2026, 12, 9, 20, 0, 0, 0, time.UTC)}
	th.harness = newHarnessWith(t, Saved{}, func(f *fakeServices) Services {
		s := tasting{fakeServices: f, mu: &th.mu, calls: &th.calls}
		if auto == nil {
			return s
		}
		return autoServices{s, auto}
	}, setup...)
	th.on(func(p *Player) {
		p.clock = func() time.Time {
			th.mu.Lock()
			defer th.mu.Unlock()
			return th.now
		}
	})
	return th
}

// tick moves the clock on by d, and has the stream tell the position at,
// of a track 200 seconds long.
func (th *tasteHarness) tick(d, at time.Duration) {
	th.mu.Lock()
	th.now = th.now.Add(d)
	th.mu.Unlock()
	th.p.Time(at, 200*time.Second)
	th.on(func(*Player) {})
}

// told returns what the player told so far, once n things.
func (th *tasteHarness) told(n int) []string {
	th.t.Helper()
	th.wait("the app told", func(*Player) bool {
		th.mu.Lock()
		defer th.mu.Unlock()
		return len(th.calls) >= n
	})
	return th.copy()
}

func (th *tasteHarness) copy() []string {
	th.mu.Lock()
	defer th.mu.Unlock()
	return slices.Clone(th.calls)
}

// listen plays for d, in steps of 5 seconds.
func (th *tasteHarness) listen(d time.Duration) {
	at := time.Duration(0)
	th.tick(0, at)
	for at < d {
		step := min(5*time.Second, d-at)
		at += step
		th.tick(step, at)
	}
}

// TestTasteSkips tells the app of a track skipped early, by Next or by a
// click on another entry, and of nothing that isn't the user's choice.
func TestTasteSkips(t *testing.T) {
	th := newTasteHarness(t, nil)
	th.p.PlayTracks(tracks("a", "b", "c", "d"), 0)
	th.wait("a playing", playing("a"))
	th.listen(10 * time.Second)
	th.next()
	th.wait("b playing", playing("b"))
	if got := th.told(1); !slices.Equal(got, []string{"skipped yt:a"}) {
		t.Fatalf("told %v", got)
	}
	// Before 20 seconds is early, past it is not.
	th.listen(25 * time.Second)
	th.p.PlayAt(2)
	th.wait("c playing", playing("c"))
	th.listen(3 * time.Second)
	th.p.PlayAt(3)
	th.wait("d playing", playing("d"))
	if got := th.told(2); !slices.Equal(got, []string{"skipped yt:a", "skipped yt:c"}) {
		t.Errorf("told %v", got)
	}
}

// TestTasteAutoplayMovesAreNoSkips tells nothing of a track that ended, or
// that never sounded, as one that failed to load.
func TestTasteAutoplayMovesAreNoSkips(t *testing.T) {
	th := newTasteHarness(t, nil)
	th.p.PlayTracks(tracks("a", "b", "c"), 0)
	th.wait("a playing", playing("a"))
	th.listen(5 * time.Second)
	// It ended short, as autoplay moves on by itself.
	th.p.Ended()
	th.wait("b playing", playing("b"))
	// Next while b never sounded.
	th.next()
	th.wait("c playing", playing("c"))
	th.on(func(*Player) {})
	if got := th.copy(); len(got) != 0 {
		t.Errorf("told %v", got)
	}
}

// TestTasteFinished tells the app of a track heard in full, as it ends and
// as the user leaves it late, and not of one heard to 75%.
func TestTasteFinished(t *testing.T) {
	th := newTasteHarness(t, nil)
	th.p.PlayTracks(tracks("a", "b", "c"), 0)
	th.wait("a playing", playing("a"))
	th.listen(200 * time.Second)
	th.p.Ended()
	th.wait("b playing", playing("b"))
	if got := th.told(1); !slices.Equal(got, []string{"finished yt:a"}) {
		t.Fatalf("told %v", got)
	}
	th.listen(150 * time.Second)
	th.next()
	th.wait("c playing", playing("c"))
	th.listen(170 * time.Second)
	th.p.Ended()
	if got := th.told(2); !slices.Equal(got, []string{"finished yt:a", "finished yt:c"}) {
		t.Errorf("told %v", got)
	}
}

// TestTastePlayerWithoutTaste plays as before with services that have no
// taste.
func TestTastePlayerWithoutTaste(t *testing.T) {
	h := newHarness(t, Saved{})
	h.p.PlayTracks(tracks("a", "b"), 0)
	h.wait("a playing", playing("a"))
	h.next()
	h.wait("b playing", playing("b"))
}

// TestAutoplayAsksTheApp has autoplay add what the app gives, in the order
// it gives it, for the track that ended, with the queue the app ranks
// against; the radio of its service is not asked.
func TestAutoplayAsksTheApp(t *testing.T) {
	var asked []string
	th := newTasteHarness(t, func(seed media.Track, queued []media.Track) ([]media.Track, error) {
		asked = append(asked, seed.ID)
		if len(queued) != 1 || queued[0].ID != "yt:a" {
			t.Errorf("queued %v", queued)
		}
		return []media.Track{track("z"), track("y")}, nil
	}, func(f *fakeServices) {
		f.settings.Autoplay = true
		f.radio = []media.Track{track("plain")}
	})
	th.p.PlayTracks(tracks("a"), 0)
	th.wait("a playing", playing("a"))
	th.p.Ended()
	th.wait("z playing", playing("z"))
	var ids []string
	for _, it := range th.p.State().Queue {
		ids = append(ids, it.Track.ID)
	}
	if !slices.Equal(ids, []string{"yt:a", "yt:z", "yt:y"}) {
		t.Errorf("queue %v", ids)
	}
	if !slices.Contains(asked, "yt:a") {
		t.Errorf("asked %v", asked)
	}
}

// TestAutoplayAfterALocalTrack carries on from the app's own songs after a
// track on this computer, which has no radio, where the services give
// them.
func TestAutoplayAfterALocalTrack(t *testing.T) {
	th := newTasteHarness(t, func(seed media.Track, _ []media.Track) ([]media.Track, error) {
		return []media.Track{track("own")}, nil
	}, func(f *fakeServices) { f.settings.Autoplay = true })
	local := track("memo")
	local.ID, local.Source = "file:L3NvbmdzL21lbW8ud2F2", media.SourceFile
	th.p.PlayTracks([]media.Track{local}, 0)
	th.wait("memo playing", func(p *Player) bool {
		cur, ok := p.s.Current()
		return ok && cur.Track.ID == local.ID && p.s.Playing && !p.s.Buffering
	})
	th.p.Ended()
	th.wait("own playing", playing("own"))
}
