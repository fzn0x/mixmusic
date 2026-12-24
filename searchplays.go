package main

import (
	"context"
	"slices"
	"strings"

	"github.com/fzn0x/mixmusic/internal/media"
)

// spotifyPlaysFor reads how many times Spotify's tracks played; tests
// replace it.
var spotifyPlaysFor = func(s *shell, ctx context.Context, tracks []media.Track) map[string]int64 {
	return s.svc.Catalog.SpotifyPlays(ctx, tracks)
}

// withSpotifyPlays is tracks, of a search, with how many times Spotify's
// played, once it says: its search tells none, and only the sign-in with
// the website's session does, a track at a time (#1579). So it's asked of
// the tracks a page shows alone.
func (s *shell) withSpotifyPlays(tracks []media.Track) []media.Track {
	if !s.accounts().Spotify.WebSession {
		return tracks
	}
	var asked []media.Track
	key := "plays"
	for _, t := range tracks {
		if t.Source == media.SourceSpotify && t.Plays == 0 && !strings.Contains(key, " "+t.ID+" ") {
			asked = append(asked, t)
			key += " " + t.ID + " "
		}
	}
	if len(asked) == 0 {
		return tracks
	}
	plays := fetch(s, key, func(ctx context.Context) (map[string]int64, error) { return spotifyPlaysFor(s, ctx, asked), nil }).value
	out := slices.Clone(tracks)
	for i := range out {
		if n := plays[out[i].ID]; n > 0 {
			out[i].Plays = n
		}
	}
	return out
}
