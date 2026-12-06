package player

// Fetching ahead (#550): as the current track plays, the player readies
// the next one on the engine's other deck (preload), and, when the app
// asks for more tracks ahead, tells it of those after the next one, up to
// as many as it asks, for it to fetch whole into the offline cache, one at
// a time. It tells them once the track played prefetchAfter, as it does
// the next one, so that skipping through a queue fetches nothing: before
// that, the tracks it told stay told while the queue still holds them
// ahead, and those it no longer holds there are dropped, which stops
// their fetches. Entries the queue passes over aren't told, nor episodes,
// nor tracks a Spotify device plays, nor those the player knows to be
// labeled as made with AI while it passes those over. On a metered
// connection the app may ask for none: then the next track isn't readied
// either, and loads at its turn.

import (
	"slices"

	"github.com/fzn0x/mixmusic/internal/media"
)

// FetchesAhead is what the player asks of the app of fetching tracks ahead, when
// its Services have it: without, it readies the next track alone.
type FetchesAhead interface {
	// Ahead is how many of the entries after the current one are fetched
	// ahead: 0 for none, 1 for the next one alone, which is readied on the
	// engine's other deck, and more for those after it, which the app
	// fetches whole.
	Ahead() int
	// FetchAhead tells the app of the tracks after the next one to fetch
	// whole, in the order they play: a fetch of a track no longer among
	// them stops, and none stops them all.
	FetchAhead(tracks []media.Track)
}

// aheadOf returns the app's FetchesAhead, if its services have it.
func (p *Player) aheadOf() (FetchesAhead, bool) {
	a, ok := p.svc.(FetchesAhead)
	return a, ok
}

// readiesNext reports whether the next track is readied ahead: the app
// fetches some ahead, or doesn't tell.
func (p *Player) readiesNext() bool {
	a, ok := p.aheadOf()
	return !ok || a.Ahead() > 0
}

// tellAhead tells the app of the tracks to fetch whole after the next one,
// after each task, when they changed: those of aheadEntries once the
// current track played prefetchAfter, else those told before that are
// still among them.
func (p *Player) tellAhead() {
	a, ok := p.aheadOf()
	if !ok {
		return
	}
	n := 0
	if _, has := p.s.Current(); has {
		n = a.Ahead() - 1
	}
	want := p.aheadEntries(n)
	if p.s.Position <= prefetchAfter {
		want = slices.DeleteFunc(want, func(t media.Track) bool {
			return !slices.ContainsFunc(p.toldAhead, func(u media.Track) bool { return u.ID == t.ID })
		})
	}
	if slices.EqualFunc(want, p.toldAhead, func(x, y media.Track) bool { return x.ID == y.ID }) {
		return
	}
	p.toldAhead = want
	a.FetchAhead(slices.Clone(want))
}

// aheadEntries are the tracks of up to n entries after the next one, in
// the order the queue plays them: around to its start when it repeats it,
// never the current one, nor those it passes over, nor those not fetched
// whole (fetchesWhole).
func (p *Player) aheadEntries(n int) []media.Track {
	q := p.s.Queue
	if n <= 0 || p.s.Repeat == RepeatOne || p.s.Index < 0 || p.s.Index >= len(q) {
		return nil
	}
	var out []media.Track
	seen := 0 // the entries the queue plays after the current one
	for step := 1; step < len(q) && len(out) < n; step++ {
		j := p.s.Index + step
		if j >= len(q) {
			if p.s.Repeat != RepeatAll {
				break
			}
			j -= len(q)
		}
		it := q[j]
		if it.Skip != "" {
			continue
		}
		seen++
		if seen == 1 || !p.fetchesWhole(it.Track) ||
			slices.ContainsFunc(out, func(t media.Track) bool { return t.ID == it.Track.ID }) {
			continue // the next one, readied on the engine's other deck
		}
		out = append(out, it.Track)
	}
	return out
}

// fetchesWhole reports whether t may be fetched whole ahead: a track of
// YouTube Music, or a Spotify track MixMusic plays from its recording
// there, which isn't an episode, nor one the player knows is labeled as
// made with AI while it passes those over.
func (p *Player) fetchesWhole(t media.Track) bool {
	return streams(t, p.spotifyMode, p.here) && !spoken(t) && p.labelSkip(t) == ""
}
