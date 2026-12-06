package player

import (
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

// serverTrack is a track of the user's music server.
func serverTrack(id string) media.Track {
	return media.Track{ID: "srv:" + id, Source: media.SourceServer, Title: id, DurationMs: 200000}
}

// downPrepare is the app's Prepare while the music server doesn't answer:
// its tracks can't play, but c, which the offline cache holds.
func downPrepare(t media.Track) (Source, error) {
	down := func(t media.Track) bool { return t.Source == media.SourceServer && t.ID != "srv:c" }
	if down(t) {
		return Source{}, &SourceDown{Message: "Can't reach your music server", Down: down}
	}
	return Source{Mode: ModeStream, URL: "url:" + t.ID, Track: t}, nil
}

// TestSourceDownPassesOver passes over the tracks of a source that doesn't
// answer to the next track that plays, a track of another source or one
// the cache holds, with one notice, rather than an error for each.
func TestSourceDownPassesOver(t *testing.T) {
	h := newHarness(t, Saved{}, func(f *fakeServices) { f.prepare = downPrepare })
	h.p.PlayTracks([]media.Track{serverTrack("a"), serverTrack("b"), track("y"), serverTrack("c")}, 0)
	h.wait("y playing", playing("y"))
	h.on(func(p *Player) {
		if p.failures != 0 || p.s.Error != "" {
			t.Errorf("passing over: %d failures, error %q", p.failures, p.s.Error)
		}
	})
	h.p.Ended()
	h.wait("c playing", func(p *Player) bool {
		cur, ok := p.s.Current()
		return ok && cur.Track.ID == "srv:c" && p.s.Playing
	})
	n := h.notices()
	if len(n) != 1 || !strings.Contains(n[0].Message, "music server") {
		t.Errorf("notices %+v", n)
	}
}

// TestSourceDownNothingElse fails as any track does when nothing after it
// plays either.
func TestSourceDownNothingElse(t *testing.T) {
	h := newHarness(t, Saved{}, func(f *fakeServices) { f.prepare = downPrepare })
	h.p.PlayTracks([]media.Track{serverTrack("a"), serverTrack("b")}, 0)
	h.wait("a failed", func(p *Player) bool { return p.s.Error != "" })
}
