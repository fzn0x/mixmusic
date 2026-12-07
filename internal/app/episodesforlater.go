package app

// Episodes for later (#647): signed in to YouTube Music, the account's
// list of episodes saved for later, its playlist SE, which Library ›
// Podcasts shows, and which an episode's menu saves to and takes out of,
// as YouTube Music's own Save for later does. YouTube Music's New episodes
// is its playlist RDPN, which a card opens. YouTube doesn't document
// either: they are playlists of its own API, read and written as others
// are.

import (
	"context"
	"errors"
	"fmt"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/youtube"
)

const (
	// EpisodesForLaterID is YouTube Music's playlist of the episodes saved
	// for later, and YouTubeNewEpisodesID that of the new episodes of the
	// shows saved there.
	EpisodesForLaterID   = "SE"
	YouTubeNewEpisodesID = "RDPN"
	// laterPages is how many pages of the episodes for later are read at
	// most, about a hundred each.
	laterPages = 10
)

// EpisodesForLater returns the episodes the user saved for later on
// YouTube Music, as it lists them, each with its place in the list.
func (c *Collection) EpisodesForLater(ctx context.Context) ([]media.Track, error) {
	if !c.a.youtube.SignedIn() {
		return nil, youtube.ErrSignedOut
	}
	p, err := c.a.youtube.Playlist(ctx, EpisodesForLaterID)
	if err != nil {
		return nil, err
	}
	out := episodesOf(p.Tracks)
	for page, more := 1, p.More; page < laterPages && more != ""; page++ {
		next, token, err := c.a.youtube.PlaylistPage(ctx, more)
		if err != nil {
			return out, &media.ShortList{Got: len(out), Err: err}
		}
		out, more = append(out, episodesOf(next)...), token
	}
	return out, nil
}

// episodesOf returns the episodes among tracks.
func episodesOf(tracks []media.Track) []media.Track {
	out := []media.Track{}
	for _, t := range tracks {
		if t.IsEpisode() {
			out = append(out, t)
		}
	}
	return out
}

// SetSavedForLater saves an episode of YouTube Music for later on the
// user's account, or takes it out of those saved, wherever it is in the
// list.
func (c *Collection) SetSavedForLater(ctx context.Context, t media.Track, on bool) error {
	source, videoID, err := media.ParseID(t.ID)
	if err != nil {
		return err
	}
	if source != media.SourceYouTube || !t.IsEpisode() {
		return fmt.Errorf("only YouTube Music's episodes save for later")
	}
	if on {
		err := c.a.youtube.AddToPlaylist(ctx, EpisodesForLaterID, videoID)
		if errors.Is(err, youtube.ErrAlreadyInPlaylist) {
			return nil
		}
		return err
	}
	saved, err := c.EpisodesForLater(ctx)
	if err != nil && len(saved) == 0 {
		return err
	}
	for _, s := range saved {
		if s.ID == t.ID {
			if err := c.a.youtube.RemoveFromPlaylist(ctx, EpisodesForLaterID, s.EntryID, videoID); err != nil {
				return err
			}
		}
	}
	return nil
}
