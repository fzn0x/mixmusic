package spotify

// Changing what a playlist of the user's is called and says about itself
// (#920): Change Playlist Details, PUT /playlists/{id}, which SetCollaborative
// calls too. Only its owner changes these; Spotify answers 403 to anyone else.

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"
)

// MaxDescription is how many characters a playlist's description holds on
// Spotify, at most.
const MaxDescription = 300

// ChangePlaylistDetails renames a playlist the user owns, when name isn't
// nil, and sets its description, when description isn't nil: "" takes the
// description off. What is nil stays as it was, as Spotify takes a partial
// body. A name must not be empty.
func (c *Client) ChangePlaylistDetails(ctx context.Context, playlistID string, name, description *string) error {
	body := map[string]any{}
	if name != nil {
		n := strings.TrimSpace(*name)
		if n == "" {
			return errors.New("spotify: a playlist needs a name")
		}
		body["name"] = n
	}
	if description != nil {
		d := strings.TrimSpace(*description)
		if utf8.RuneCountInString(d) > MaxDescription {
			return errors.New("spotify: a description holds up to 300 characters")
		}
		body["description"] = d
	}
	if len(body) == 0 {
		return nil
	}
	return refusedChange(c.do(ctx, http.MethodPut, "/playlists/"+url.PathEscape(playlistID), nil, body, nil))
}
