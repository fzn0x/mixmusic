package youtube

// Naming a playlist of the user's and describing it (#920), by the actions
// of browse/edit_playlist that YouTube Music's website sends: one edit,
// whichever of the two is given.

import (
	"context"
	"errors"
	"strings"
)

// EditPlaylistDetails renames a playlist of the user's, by its playlist
// ID, when title isn't nil, and sets its description, when description
// isn't nil: "" takes it off. Both go in one edit, so one that YouTube
// refuses changes neither. A refusal of YouTube's, with 401 or 403, leaves
// the session as it was.
func (c *Client) EditPlaylistDetails(ctx context.Context, playlistID string, title, description *string) error {
	var changes []PlaylistChange
	if title != nil {
		t := strings.TrimSpace(*title)
		switch {
		case t == "":
			return errors.New("a playlist needs a name")
		case strings.ContainsAny(t, "<>"):
			return errors.New("a playlist's name cannot hold < or >")
		}
		changes = append(changes, PlaylistChange{Kind: ChangeRename, Title: t})
	}
	if description != nil {
		d := strings.TrimSpace(*description)
		if strings.ContainsAny(d, "<>") {
			return errors.New("a playlist's description cannot hold < or >")
		}
		changes = append(changes, PlaylistChange{Kind: ChangeDescribe, Description: d})
	}
	if len(changes) == 0 {
		return nil
	}
	_, _, err := c.ChangePlaylist(ctx, playlistID, changes, ChangeOptions{})
	return err
}
