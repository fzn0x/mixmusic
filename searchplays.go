package main

import (
	"cmp"
	"context"
	"maps"

	"github.com/fzn0x/mixmusic/internal/media"
)

// spotifyPlaysFor reads how many times Spotify's tracks played; tests
// replace it.
var spotifyPlaysFor = func(s *shell, ctx context.Context, tracks []media.Track) map[string]int64 {
	return s.svc.Catalog.SpotifyPlays(ctx, tracks)
}

// withSpotifyPlays is tracks, of the search for q, with how many times
// Spotify's played, once it says: its search tells none, and only the
// sign-in with the website's session does, a track at a time (#1579). So
// it's asked of the tracks a page shows alone, and once for each: the
// counts that came are kept for the search's other pivots and orders. One
// Spotify didn't tell is asked for again as the user refreshes the page,
// which keeps the counts it had where Spotify tells none then.
//
// asked is false until Spotify answered, so that a page can tell counts
// that are still to come from none.
func (s *shell) withSpotifyPlays(q string, tracks []media.Track) (out []media.Track, asked bool) {
	if !s.accounts().Spotify.WebSession {
		return tracks, true
	}
	key := "plays:" + q
	l, _ := s.loads[key].(*loaded[map[string]int64])
	var held map[string]int64
	if l != nil {
		held = l.value
	}
	var ask []media.Track
	asking := map[string]bool{}
	for _, t := range tracks {
		if t.Source != media.SourceSpotify || t.Plays > 0 || asking[t.ID] {
			continue
		}
		if _, ok := held[t.ID]; !ok || l.again {
			ask, asking[t.ID] = append(ask, t), true
		}
	}
	if l == nil && len(ask) == 0 {
		return tracks, true
	}
	// Those of another pivot wait for the ones asked for.
	if l != nil && l.done && !l.asking && len(ask) > 0 {
		l.again = true
	}
	l = fetch(s, key, func(ctx context.Context) (map[string]int64, error) {
		counts := map[string]int64{}
		maps.Copy(counts, held)
		told := spotifyPlaysFor(s, ctx, ask)
		for _, t := range ask {
			// 0 is kept too: Spotify was asked.
			counts[t.ID] = cmp.Or(told[t.ID], counts[t.ID])
		}
		return counts, nil
	})
	out = make([]media.Track, len(tracks))
	asked = true
	for i, t := range tracks {
		if t.Source == media.SourceSpotify && t.Plays == 0 {
			n, ok := l.value[t.ID]
			t.Plays, asked = n, asked && ok
		}
		out[i] = t
	}
	return out, asked
}
