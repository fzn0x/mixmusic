package library

import (
	"slices"
	"sync"

	"github.com/fzn0x/mixmusic/internal/media"
)

// maxLearned bounds how many lengths the library remembers for tracks it
// doesn't keep yet.
const maxLearned = 512

// lengths are the lengths the library learned of tracks whose list gave
// none, by track ID, for a track liked or added to a mix after its length
// was told.
type lengths struct {
	mu sync.Mutex
	ms map[string]int
}

func (n *lengths) learn(id string, ms int) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if len(n.ms) >= maxLearned {
		clear(n.ms)
	}
	if n.ms == nil {
		n.ms = map[string]int{}
	}
	n.ms[id] = ms
}

// fill gives a track without a length the one learned of it.
func (n *lengths) fill(t media.Track) media.Track {
	if t.DurationMs > 0 {
		return t
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	t.DurationMs = n.ms[t.ID]
	return t
}

// SetLength records the length of the track id, as its stream told it,
// into every liked, disliked and mixed copy of the track that has none: a
// track a shelf or a search listed without its length (#1232). A length
// the library already holds stays.
func (l *Library) SetLength(id string, ms int) error {
	if ms <= 0 {
		return nil
	}
	l.lengths.learn(id, ms)
	fill := func(ts []media.Track) bool {
		changed := false
		for i := range ts {
			if ts[i].ID == id && ts[i].DurationMs <= 0 {
				ts[i].DurationMs, changed = ms, true
			}
		}
		return changed
	}
	missing := func(ts []media.Track) bool {
		return slices.ContainsFunc(ts, func(t media.Track) bool { return t.ID == id && t.DurationMs <= 0 })
	}
	d := l.file.Get()
	need := missing(d.Liked) || missing(d.Disliked)
	for _, p := range d.Playlists {
		need = need || missing(p.Tracks)
	}
	if !need {
		return nil
	}
	return l.file.Update(func(d *Data) error {
		fill(d.Liked)
		fill(d.Disliked)
		for i := range d.Playlists {
			fill(d.Playlists[i].Tracks)
		}
		return nil
	})
}

// filled returns tracks with the lengths learned given to those without.
func (l *Library) filled(tracks []media.Track) []media.Track {
	out := make([]media.Track, len(tracks))
	for i, t := range tracks {
		out[i] = l.lengths.fill(t)
	}
	return out
}
