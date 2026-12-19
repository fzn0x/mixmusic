package app

// What MixMusic learns of the user's taste on this computer (#593), and
// what autoplay and Home make of it. The profile (internal/affinity) is a
// file of its own in the data folder, taste.json: it is seeded once from
// the play log, learns from the plays that count, the songs heard in full,
// the early skips and the likes, goes with Clear history, and is sent to
// no service. A private session (#662) teaches it nothing. A backup's
// Library part carries it (internal/backup).
//
// Autoplay's radios come from YouTube Music as before, with the filters of
// the settings applied (Catalog.Radio): the profile only re-ranks what
// they let through, so that whatever the filters leave out, as dislikes,
// explicit songs and, later, blocked artists, never comes back by it.

import (
	"context"
	"log"
	"math/rand/v2"
	"path/filepath"

	"github.com/fzn0x/mixmusic/internal/affinity"
	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// openTaste opens the profile of the data folder, and seeds it from the
// play log, once. A file that doesn't read leaves an empty profile, which
// is seeded in its turn.
func (a *App) openTaste() {
	path := filepath.Join(a.opts.DataDir, affinity.Name)
	p, err := affinity.Open(path)
	if err != nil {
		log.Printf("mixmusic: opening the taste profile: %v", err)
		p = affinity.Empty(path)
	}
	a.taste = p
	if !p.Seeded() {
		p.Seed(func(yield func(affinity.Play) bool) {
			a.library.EachPlay(func(lp library.LoggedPlay) bool {
				return yield(affinity.Play{At: lp.At, Track: lp.Track, Heard: lp.Heard})
			})
		})
	}
	a.OnFlush(func() {
		if err := p.Flush(); err != nil {
			log.Printf("mixmusic: keeping the taste profile: %v", err)
		}
	})
}

// learns reports whether what the user does teaches the profile: not while
// a private session is on, whatever it covers (#662).
func (a *App) learns() bool { return !a.privateSession().On }

// teach has the profile learn what fn tells it, unless a private session
// is on.
func (a *App) teach(fn func(p *affinity.Profile)) {
	if a.taste != nil && a.learns() {
		fn(a.taste)
	}
}

// leanOf is the lean of Autoplay plays in the settings s.
func leanOf(s settings.Settings) affinity.Lean {
	switch s.AutoplayPlays {
	case settings.AutoplayFamiliar:
		return affinity.Familiar
	case settings.AutoplayDiscover:
		return affinity.Discover
	}
	return affinity.Balanced
}

var (
	_ player.Tasting     = playerServices{}
	_ player.Autoplaying = playerServices{}
)

// TasteFinished tells the profile that the user heard t in full.
func (s playerServices) TasteFinished(t media.Track) {
	s.a.teach(func(p *affinity.Profile) { p.Finished(s.a.asSong(t)) })
}

// TasteSkipped tells the profile that the user skipped t early.
func (s playerServices) TasteSkipped(t media.Track) {
	s.a.teach(func(p *affinity.Profile) { p.Skipped(s.a.asSong(t)) })
}

// AutoRadio is the songs autoplay adds after seed: its radio's, ranked by
// the profile, or after a track of the user's own, songs of theirs.
func (s playerServices) AutoRadio(ctx context.Context, seed media.Track, queued []media.Track) ([]media.Track, error) {
	if seed.Source == media.SourceRadio {
		return nil, nil // a station plays on: no songs follow it (#924)
	}
	if media.Owned(seed.Source) {
		return (&Catalog{s.a}).ownSongs(seed, queued), nil
	}
	tracks, err := (&Catalog{s.a}).autoRadio(ctx, seed, queued)
	return tracks, s.a.offlineErr(ctx, err)
}

// autoRadio is the radio of seed, the track that ended, with that of one
// song of the profile, re-ranked by the profile once it counted enough
// plays (affinity.MinPlays): until then it is the radio of seed as YouTube
// Music makes it. A second radio that fails leaves the first.
func (c *Catalog) autoRadio(ctx context.Context, seed media.Track, queued []media.Track) ([]media.Track, error) {
	a := c.a
	if !a.taste.Ready() {
		tracks, err := c.Radio(ctx, seed)
		if err != nil {
			return tracks, err
		}
		return c.withDiscovered(seed, tracks), nil
	}
	disliked := a.dislikedSongs()
	var second []media.Track
	done := make(chan struct{})
	go func() {
		defer close(done)
		key := media.SongKey(seed)
		for _, t := range a.taste.Seeds(1, func(t media.Track) bool { return media.SongKey(t) == key || disliked(t) }) {
			if found, err := c.Radio(ctx, t); err == nil {
				second = found
			}
		}
	}()
	first, err := c.Radio(ctx, seed)
	<-done
	if err != nil {
		return first, err
	}
	// The songs found through ListenBrainz, while it is on and Autoplay
	// plays leans to new artists, are candidates of the first radio (#669).
	first = c.withDiscovered(seed, first)
	ranked := a.taste.Rank(affinity.Request{
		Pool:     inTurn(first, second),
		Queued:   queued,
		Disliked: disliked,
		Followed: a.followedKeys(),
		Lean:     leanOf(a.settings.Get()),
	})
	if len(ranked) == 0 {
		return first, nil
	}
	return ranked, nil
}

// ownSongs is the songs autoplay adds after a track on this computer or
// on the user's server, which has no radio: the user's own songs, the
// liked ones, those of the history, the downloads and the music on this
// computer, ranked as a radio's are.
func (c *Catalog) ownSongs(seed media.Track, queued []media.Track) []media.Track {
	a := c.a
	pool := a.library.Liked()
	pool = append(pool, a.library.RecentTracks(300)...)
	pool = append(pool, a.downloads.Snapshot().Tracks()...)
	if a.localFiles != nil {
		pool = append(pool, a.localFiles.Tracks()...)
	}
	seen := map[string]bool{seed.ID: true}
	kept := pool[:0:0]
	for _, t := range a.hidden().Tracks(pool) {
		if !seen[t.ID] && !t.IsEpisode() {
			seen[t.ID] = true
			kept = append(kept, t)
		}
	}
	rand.Shuffle(len(kept), func(i, j int) { kept[i], kept[j] = kept[j], kept[i] })
	return a.taste.Rank(affinity.Request{
		Pool:     kept[:min(len(kept), affinity.MaxPool)],
		Queued:   append(queued[:len(queued):len(queued)], seed),
		Disliked: a.dislikedSongs(),
		Followed: a.followedKeys(),
		Lean:     leanOf(a.settings.Get()),
		Ungated:  true,
	})
}

// inTurn takes one song of each list in turn, each in its own order.
func inTurn(lists ...[]media.Track) []media.Track {
	var out []media.Track
	for i := 0; ; i++ {
		more := false
		for _, l := range lists {
			if i < len(l) {
				out = append(out, l[i])
				more = true
			}
		}
		if !more {
			return out
		}
	}
}

// dislikedSongs returns what tells a song the user disliked, by its ID or
// as another upload of the same song: autoplay never picks one, whether
// the settings skip those or not.
func (a *App) dislikedSongs() func(t media.Track) bool {
	disliked := a.library.Disliked()
	ids := make(map[string]bool, len(disliked))
	songs := make(map[string]bool, len(disliked))
	for _, t := range disliked {
		ids[t.ID] = true
		songs[media.SongKey(t)] = true
	}
	return func(t media.Track) bool { return ids[t.ID] || songs[media.SongKey(t)] }
}

// followedKeys holds the artists the user follows in MixMusic, by
// affinity.ArtistKey.
func (a *App) followedKeys() map[string]bool {
	keys := map[string]bool{}
	for _, ar := range a.library.Artists() {
		keys[affinity.ArtistKey(media.Ref{Name: ar.Name})] = true
	}
	return keys
}
