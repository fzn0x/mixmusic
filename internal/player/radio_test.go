package player

import (
	"slices"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// TestNothingFollowsAStation has autoplay add no songs after a radio
// station, which plays on: its own songs would queue and be prepared as it
// plays (#924).
func TestNothingFollowsAStation(t *testing.T) {
	auto := func(media.Track, []media.Track) ([]media.Track, error) {
		return []media.Track{track("x"), track("y")}, nil
	}
	h := newTasteHarness(t, auto, func(f *fakeServices) { f.settings.Autoplay = true })
	station := media.Station{ID: media.StationID("960e57c5-0601-11e8-ae97-52543be04c81"), Name: "Jazz FM"}.Track()
	h.p.PlayTracks([]media.Track{station}, 0)
	h.wait("the station playing", func(p *Player) bool {
		cur, ok := p.s.Current()
		return ok && cur.Track.ID == station.ID && p.s.Playing
	})
	for _, at := range []time.Duration{time.Second, 2 * time.Second, 30 * time.Second} {
		h.p.Time(at, 200*time.Second)
	}
	h.wait("the player settled", func(p *Player) bool { return p.s.Playing })
	time.Sleep(100 * time.Millisecond)
	if got := queueIDs(h.p.State()); !slices.Equal(got, []string{station.ID}) {
		t.Errorf("the queue is %v: songs follow a station", got)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, c := range h.calls {
		if c == "auto "+station.ID {
			t.Errorf("autoplay's songs were asked for after the station: %v", h.calls)
		}
	}
}
