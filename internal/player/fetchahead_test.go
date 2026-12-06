package player

import (
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// aheadServices are the fake services, of an app that fetches n tracks
// ahead, which keep what they were told to fetch whole.
type aheadServices struct {
	*fakeServices
	mu   sync.Mutex
	n    int
	told [][]string
}

func (s *aheadServices) Ahead() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.n
}

func (s *aheadServices) FetchAhead(tracks []media.Track) {
	ids := []string{}
	for _, t := range tracks {
		ids = append(ids, strings.TrimPrefix(t.ID, "yt:"))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.told = append(s.told, ids)
}

// last is what the app was told last to fetch whole, and whether it was
// told anything.
func (s *aheadServices) last() ([]string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.told) == 0 {
		return nil, false
	}
	return s.told[len(s.told)-1], true
}

// aheadHarness plays queue from its first track, for an app that fetches
// n tracks ahead.
func aheadHarness(t *testing.T, n int, queue []media.Track) (*harness, *aheadServices) {
	t.Helper()
	var svc *aheadServices
	h := newHarnessWith(t, Saved{}, func(f *fakeServices) Services {
		svc = &aheadServices{fakeServices: f, n: n}
		return svc
	})
	h.p.PlayTracks(queue, 0)
	h.wait("the first track playing", playing("a"))
	return h, svc
}

// toldAhead waits for the app to be told last to fetch want whole.
func (h *harness) toldAhead(svc *aheadServices, want ...string) {
	h.t.Helper()
	h.wait("told to fetch "+strings.Join(want, " "), func(*Player) bool {
		got, ok := svc.last()
		return ok && slices.Equal(got, want)
	})
}

// TestFetchAhead readies the next track on the engine's other deck, and
// tells the app of those after it, up to as many as it asks, once the
// track played prefetchAfter (#550): before, it tells none.
func TestFetchAhead(t *testing.T) {
	h, svc := aheadHarness(t, 4, tracks("a", "b", "c", "d", "e", "f"))
	h.p.Time(time.Second, 200*time.Second)
	h.on(func(*Player) {})
	if got, ok := svc.last(); ok && len(got) > 0 {
		t.Errorf("told to fetch %q before the track played a while", got)
	}
	h.p.Time(prefetchAfter+time.Second, 200*time.Second)
	h.toldAhead(svc, "c", "d", "e")
	h.wait("the next track readied", func(*Player) bool { return h.stream.has("preload url:yt:b") })
}

// TestFetchAheadFollowsTheQueue keeps fetching, as the next track becomes
// current, what the queue still holds after its next one, dropping the
// rest until the track played a while, and drops what's taken out of the
// queue at once.
func TestFetchAheadFollowsTheQueue(t *testing.T) {
	h, svc := aheadHarness(t, 4, tracks("a", "b", "c", "d", "e", "f"))
	h.p.Time(prefetchAfter+time.Second, 200*time.Second)
	h.toldAhead(svc, "c", "d", "e")
	h.next()
	h.toldAhead(svc, "d", "e")
	h.p.Time(prefetchAfter+time.Second, 200*time.Second)
	h.toldAhead(svc, "d", "e", "f")
	h.p.RemoveEntry(h.uid("e"))
	h.toldAhead(svc, "d", "f")
	h.p.SetRepeat(RepeatOne)
	h.toldAhead(svc)
}

// TestFetchAheadNextAlone readies the next track alone when the app asks
// for one, as before, telling it of none to fetch whole.
func TestFetchAheadNextAlone(t *testing.T) {
	h, svc := aheadHarness(t, 1, tracks("a", "b", "c"))
	h.p.Time(prefetchAfter+time.Second, 200*time.Second)
	h.wait("the next track readied", func(*Player) bool { return h.stream.has("preload url:yt:b") })
	if got, ok := svc.last(); ok && len(got) > 0 {
		t.Errorf("told to fetch %q", got)
	}
}

// TestFetchAheadNone readies nothing ahead when the app asks for none, as
// on a metered connection the settings don't fetch ahead on: the next
// track loads at its turn.
func TestFetchAheadNone(t *testing.T) {
	h, svc := aheadHarness(t, 0, tracks("a", "b", "c"))
	h.p.Time(prefetchAfter+time.Second, 200*time.Second)
	h.p.Time(prefetchAfter+2*time.Second, 200*time.Second)
	h.on(func(*Player) {})
	if h.stream.has("preload url:yt:b") {
		t.Error("the next track was readied")
	}
	if got, ok := svc.last(); ok && len(got) > 0 {
		t.Errorf("told to fetch %q", got)
	}
	h.next()
	h.wait("b playing at its turn", playing("b"))
}

// TestFetchAheadPassesOver leaves out the entries the queue passes over,
// and the episodes, which aren't fetched whole.
func TestFetchAheadPassesOver(t *testing.T) {
	queue := tracks("a", "b", "c", "d", "e")
	queue[2].Episode = &media.Episode{}
	h, svc := aheadHarness(t, 10, queue)
	h.p.Time(prefetchAfter+time.Second, 200*time.Second)
	h.toldAhead(svc, "d", "e")
}
