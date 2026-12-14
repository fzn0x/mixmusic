package player

import (
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// lengthServices keep the lengths the player tells.
type lengthServices struct {
	*fakeServices
	mu   *sync.Mutex
	told *[]string
}

func (s lengthServices) Length(t media.Track, length time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	*s.told = append(*s.told, t.ID+" "+length.String())
}

// TestLengthTold: a track its list gave no length has the length its
// stream tells passed to the app, once, so that it keeps the length where
// it keeps the track (#1232). A track with a length passes nothing.
func TestLengthTold(t *testing.T) {
	var (
		mu   sync.Mutex
		told []string
	)
	h := newHarnessWith(t, Saved{}, func(f *fakeServices) Services { return lengthServices{f, &mu, &told} })
	bare, known := track("a", "A"), track("b", "B")
	bare.DurationMs, known.DurationMs = 0, 200000
	h.p.PlayTracks([]media.Track{bare, known}, 0)
	h.wait("a playing", playing("a"))
	h.p.Time(time.Second, 282*time.Second)
	h.p.Time(2*time.Second, 282*time.Second)
	h.wait("the app told", func(*Player) bool {
		mu.Lock()
		defer mu.Unlock()
		return len(told) > 0
	})
	h.next()
	h.wait("b playing", playing("b"))
	h.p.Time(time.Second, 200*time.Second)
	h.on(func(*Player) {})
	mu.Lock()
	defer mu.Unlock()
	if len(told) != 1 || told[0] != "yt:a 4m42s" {
		t.Errorf("told %q, want only yt:a 4m42s", told)
	}
}
