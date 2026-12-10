package affinity

// Ranking what a radio found (#593): the songs of YouTube Music's radios
// of two seeds, left in its own order, are scored by what the profile
// learned, and the first Limit are picked with a share of new artists that
// Autoplay plays sets and the last 90 minutes of listening move. Only what
// the settings' filters let through is ranked, so that what they leave out
// of radios, as dislikes and hidden explicit content, never comes back.

import (
	"cmp"
	"math"
	"slices"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// Lean is how Autoplay plays leans: toward the familiar, toward the new,
// or between.
type Lean int

// The choices.
const (
	Familiar Lean = iota
	Balanced
	Discover
)

// Limit is how many songs autoplay adds at a time, at most.
const Limit = 25

// MaxPool is how many songs of a pool are ranked, at most: a longer pool
// is cut, which keeps a rank quick however much it is given.
const MaxPool = 600

const (
	// shareWindow is how far back the songs finished or skipped count
	// for the share of new artists, and shareEvents how many of each
	// kind, the new and the familiar, at most.
	shareWindow = 90 * time.Minute
	shareEvents = 4

	// orderWeight is what YouTube Music's own order adds to the score of a
	// song, for the first against the last, and artistWeight how much an
	// artist's score counts against a song's. cooldownWeight is what an
	// artist just played loses, fading over ArtistCooldown.
	orderWeight    = 1.5
	artistWeight   = 0.5
	cooldownWeight = 3.0
)

// shares are the share of new artists each Lean starts from, and the range
// the last 90 minutes of listening move it within.
var shares = [...]struct{ base, low, high float64 }{
	Familiar: {1.0 / 6, 0.12, 0.24},
	Balanced: {1.0 / 3, 0.22, 0.46},
	Discover: {1.0 / 2, 0.40, 0.64},
}

// Share is the share of the songs autoplay adds that are by artists new to
// the user: the Lean's own, moved within its range by how the new and the
// familiar songs finished or skipped in the last 90 minutes went, 4 of each
// kind at most. Where the new ones were finished more than the familiar
// ones, it moves up toward the top of the range; where they were skipped
// more, down. With nothing of either kind, it is the Lean's own.
func (p *Profile) Share(l Lean) float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.shareLocked(l)
}

func (p *Profile) shareLocked(l Lean) float64 {
	r := shares[min(max(int(l), 0), len(shares)-1)]
	from := p.now().Add(-shareWindow).Unix()
	var fresh, known [shareEvents]bool
	nf, nk := 0, 0
	for i := len(p.finished) - 1; i >= 0; i-- {
		f := p.finished[i]
		switch {
		case f.at < from:
		case f.fresh && nf < shareEvents:
			fresh[nf] = f.good
			nf++
		case !f.fresh && nk < shareEvents:
			known[nk] = f.good
			nk++
		}
	}
	if nf == 0 && nk == 0 {
		return r.base
	}
	rate := func(good [shareEvents]bool, n int) float64 {
		if n == 0 {
			return 0.5
		}
		c := 0
		for _, g := range good[:n] {
			if g {
				c++
			}
		}
		return float64(c) / float64(n)
	}
	// From -1, the new ones all skipped and the familiar ones all
	// finished, to 1, the other way round.
	lean := rate(fresh, nf) - rate(known, nk)
	share := r.base
	if lean > 0 {
		share += lean * (r.high - r.base)
	} else {
		share += lean * (r.base - r.low)
	}
	return min(max(share, r.low), r.high)
}

// ArtistCap is how many songs one artist takes of the Limit songs of a
// pool of artists artists: max(2, ceil(limit / artists)).
func ArtistCap(limit, artists int) int {
	if artists <= 0 {
		return max(limit, 2)
	}
	return max(2, (limit+artists-1)/artists)
}

// Request is what Rank picks from, and what it leaves out.
type Request struct {
	// Pool is the songs the radios found, in the order they came, which
	// have been through the settings' filters.
	Pool []media.Track
	// Queued are the tracks the queue holds: the songs of them stay out,
	// and the artist of the last one is not picked first.
	Queued []media.Track
	// Disliked tells a song the user disliked, which is never picked,
	// whether the settings skip those or not.
	Disliked func(t media.Track) bool
	// Followed holds the artists the user follows, by ArtistKey.
	Followed map[string]bool
	// Lean is Autoplay plays.
	Lean Lean
	// Limit is how many songs to pick, Limit when 0.
	Limit int
	// Ungated ranks though the profile counted fewer than MinPlays: for
	// the user's own songs, which have no radio to fall back on.
	Ungated bool
}

// scored is a song of a pool with what ranking it found.
type scored struct {
	t      media.Track
	score  float64
	artist string
	fresh  bool
}

// Rank picks the songs of r.Pool in the order they play, or none while the
// profile is not Ready: the radio then stays as YouTube Music makes it.
func (p *Profile) Rank(r Request) []media.Track {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.plays < MinPlays && !r.Ungated {
		return nil
	}
	limit := r.Limit
	if limit <= 0 {
		limit = Limit
	}
	now := p.now().Unix()
	hidden := make(map[string]bool, len(p.hidden))
	for _, h := range p.hidden {
		hidden[h] = true
	}
	queued := make(map[string]bool, len(r.Queued))
	for _, t := range r.Queued {
		queued[songKey(t)], queued[t.ID] = true, true
	}
	pool := r.Pool[:min(len(r.Pool), MaxPool)]
	var cands []scored
	seen := map[string]bool{}
	for i, t := range pool {
		key := songKey(t)
		if !learns(t) || seen[key] || queued[key] || queued[t.ID] || hidden[key] || r.Disliked != nil && r.Disliked(t) {
			continue
		}
		s := p.songs[key]
		if s != nil && (s.Rest > now || s.Played != 0 && now-s.Played < int64(TrackRest/time.Second)) {
			continue
		}
		seen[key] = true
		ak, _ := artistOf(t)
		c := scored{t: t, artist: ak, fresh: ak != "" && p.artists[ak] == nil && !r.Followed[ak]}
		if s != nil {
			c.score = decay(s.Score, s.At, now)
		}
		if a := p.artists[ak]; a != nil {
			as := decay(a.Score, a.At, now)
			if r.Followed[ak] {
				as += FollowScore
			}
			c.score += artistWeight * as
			if a.Played != 0 {
				if since := time.Duration(now-a.Played) * time.Second; since < ArtistCooldown {
					c.score -= cooldownWeight * (1 - float64(since)/float64(ArtistCooldown))
				}
			}
		} else if r.Followed[ak] {
			c.score += artistWeight * FollowScore
		}
		c.score += orderWeight * float64(len(pool)-i) / float64(len(pool))
		cands = append(cands, c)
	}
	if len(cands) == 0 {
		return nil
	}
	var fresh, known []scored
	artists := map[string]bool{}
	for _, c := range cands {
		artists[c.artist] = true
	}
	for _, c := range cands {
		if c.fresh {
			fresh = append(fresh, c)
		} else {
			known = append(known, c)
		}
	}
	byScore := func(a, b scored) int { return cmp.Compare(b.score, a.score) }
	slices.SortStableFunc(fresh, byScore)
	slices.SortStableFunc(known, byScore)
	return choose(fresh, known, p.shareLocked(r.Lean), ArtistCap(limit, len(artists)), limit, lastArtist(r.Queued))
}

// lastArtist is the key of the artist of the last of tracks, or "".
func lastArtist(tracks []media.Track) string {
	if len(tracks) == 0 {
		return ""
	}
	k, _ := artistOf(tracks[len(tracks)-1])
	return k
}

// choose takes limit songs from the new and the familiar ones, each best
// first, so that share of them are new, spread through the picks, with no
// artist more than cap times and none twice in a row after prev. Where a
// kind runs out, the other fills its places; where only the artist just
// before is left, it plays again rather than none.
func choose(fresh, known []scored, share float64, most, limit int, prev string) []media.Track {
	var out []media.Track
	taken := map[string]int{}
	used := map[string]bool{}
	next := func(list []scored, again bool) (scored, bool) {
		for _, c := range list {
			if used[c.t.ID] || c.artist != "" && taken[c.artist] >= most || !again && c.artist != "" && c.artist == prev {
				continue
			}
			return c, true
		}
		return scored{}, false
	}
	acc := 0.0
	for len(out) < limit {
		acc += share
		first, second := known, fresh
		if acc >= 1 {
			acc--
			first, second = fresh, known
		}
		c, ok := next(first, false)
		if !ok {
			c, ok = next(second, false)
		}
		if !ok {
			c, ok = next(first, true)
		}
		if !ok {
			c, ok = next(second, true)
		}
		if !ok {
			break
		}
		used[c.t.ID] = true
		taken[c.artist]++
		prev = c.artist
		out = append(out, c.t)
	}
	return out
}

// Seeds returns up to n songs of the profile to start radios from, picked
// from the 20 it scores highest, the songs skip answers true to left out,
// each by another artist. A song of the user's own music, which has no
// radio, is never one.
func (p *Profile) Seeds(n int, skip func(t media.Track) bool) []media.Track {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now().Unix()
	type top struct {
		t     media.Track
		score float64
	}
	var tops []top
	for key, s := range p.songs {
		sc := decay(s.Score, s.At, now)
		if sc <= 0 || media.Owned(s.Track.Source) || p.hiddenLocked(key) || skip != nil && skip(s.Track) {
			continue
		}
		tops = append(tops, top{s.Track, sc})
	}
	slices.SortFunc(tops, func(a, b top) int {
		if c := cmp.Compare(b.score, a.score); c != 0 {
			return c
		}
		return cmp.Compare(a.t.ID, b.t.ID)
	})
	tops = tops[:min(len(tops), 20)]
	var out []media.Track
	artists := map[string]bool{}
	for len(tops) > 0 && len(out) < n {
		i := p.pick(len(tops))
		t := tops[i].t
		tops = slices.Delete(tops, i, i+1)
		ak, _ := artistOf(t)
		if ak != "" && artists[ak] {
			continue
		}
		artists[ak] = true
		out = append(out, t)
	}
	return out
}

// Top returns the song the profile scores highest, skip answering true for
// those left out, and whether it has one.
func (p *Profile) Top(skip func(t media.Track) bool) (media.Track, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now().Unix()
	best, found, high := media.Track{}, false, 0.0
	for key, s := range p.songs {
		sc := decay(s.Score, s.At, now)
		if sc <= 0 || p.hiddenLocked(key) || skip != nil && skip(s.Track) {
			continue
		}
		if !found || sc > high || sc == high && s.Track.ID < best.ID {
			best, found, high = s.Track, true, sc
		}
	}
	return best, found
}

// Known reports whether the artist a is one the profile keeps a score of:
// one the user played, liked or followed, which stays familiar as its
// score fades.
func (p *Profile) Known(a media.Ref) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.artists[ArtistKey(a)] != nil
}

// Song returns the song of t as the profile last saw it, which has a cover
// where a track of the play log has none, and whether it keeps it.
func (p *Profile) Song(t media.Track) (media.Track, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if s := p.songs[songKey(t)]; s != nil {
		return s.Track, true
	}
	return media.Track{}, false
}

// Played reports whether the user played the song t, as the profile
// remembers: its score of a play, however faded, is kept.
func (p *Profile) Played(t media.Track) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.songs[songKey(t)]
	return s != nil && s.Played != 0
}

// Score is the score of the song t now: 0 for one the profile keeps none
// of.
func (p *Profile) Score(t media.Track) float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	if s := p.songs[songKey(t)]; s != nil {
		return math.Round(decay(s.Score, s.At, p.now().Unix())*1000) / 1000
	}
	return 0
}
