package app

// Renaming, describing and deleting the playlists of the user's on their
// services (#920): on YouTube Music and Spotify, the playlist's name and
// description; on Spotify too, its deletion, which is unfollowing it, as
// Spotify's apps do.

import (
	"context"
	"errors"
	"log"
	"strings"

	"github.com/fzn0x/mixmusic/internal/media"
)

// errNoDetails is a change of the details of a playlist that isn't a
// service's.
var errNoDetails = errors.New("only a playlist of YouTube Music or Spotify can be renamed here")

// EditPlaylistDetails renames a playlist the user made on YouTube Music or
// Spotify, by its MixMusic ID, when title isn't nil, and sets its
// description, when description isn't nil: "" takes it off. What is nil
// stays as it was. The service refuses it for a playlist of another's.
func (c *Collection) EditPlaylistDetails(ctx context.Context, playlistID string, title, description *string) error {
	source, native, err := media.ParseID(playlistID)
	if err != nil {
		return err
	}
	switch source {
	case media.SourceYouTube:
		if !c.a.youtube.SignedIn() {
			return errSignInToCollaborate
		}
		err = c.a.youtube.EditPlaylistDetails(ctx, native, title, description)
	case media.SourceSpotify:
		if !c.a.spotify.SignedIn() {
			return errSignInToCollaborate
		}
		err = c.a.spotify.ChangePlaylistDetails(ctx, native, title, description)
	default:
		return errNoDetails
	}
	if err == nil && title != nil {
		// The pin, folder and tags that hold its name follow the rename.
		if rerr := c.a.library.Retitle(playlistID, strings.TrimSpace(*title)); rerr != nil {
			log.Printf("mixmusic: naming a renamed playlist in the library: %v", rerr)
		}
	}
	return err
}

// DeleteSpotifyPlaylist deletes a playlist the user made on Spotify, by its
// MixMusic ID, as Spotify's apps do: by unfollowing it, which takes it out
// of their library. Spotify keeps it for a while, to restore from its
// account page.
func (c *Collection) DeleteSpotifyPlaylist(ctx context.Context, playlistID string) error {
	native, err := c.spotifyPlaylistID(playlistID)
	if err != nil {
		return err
	}
	return c.a.spotify.FollowPlaylist(ctx, native, false)
}
