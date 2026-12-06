package youtube

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/fzn0x/mixmusic/internal/media"
)

// newPlaylistPrivacy keeps a playlist made in MixMusic to the account that
// made it: the user shares it from YouTube Music when they want to.
const newPlaylistPrivacy = media.Private

// CreatePlaylist makes a playlist on YouTube Music named title, private to
// the account, holding the videos given, and returns its playlist ID.
func (c *Client) CreatePlaylist(ctx context.Context, title string, videoIDs []string) (string, error) {
	return c.CreatePlaylistAs(ctx, title, videoIDs, newPlaylistPrivacy)
}

// CreatePlaylistAs is CreatePlaylist of a playlist that privacy says who
// may open: Unlisted, anyone with its link, to share it. The videos go in
// playlistBatch at a time, as CreatePlaylistOf tells.
func (c *Client) CreatePlaylistAs(ctx context.Context, title string, videoIDs []string, privacy media.Privacy) (string, error) {
	id, _, err := c.CreatePlaylistOf(ctx, title, videoIDs, privacy)
	return id, err
}

// createPlaylist makes the playlist of CreatePlaylistAs, holding the
// videos given, at most playlistBatch of them.
func (c *Client) createPlaylist(ctx context.Context, title string, videoIDs []string, privacy media.Privacy) (string, error) {
	status, ok := privacyStatuses[privacy]
	if !ok {
		return "", errors.New("no such privacy of a playlist: " + string(privacy))
	}
	if err := c.session(); err != nil {
		return "", err
	}
	title = strings.TrimSpace(title)
	switch {
	case title == "":
		return "", errors.New("a playlist needs a name")
	case strings.ContainsAny(title, "<>"):
		return "", errors.New("a playlist's name cannot hold < or >")
	}
	body := map[string]any{"title": title, "description": "", "privacyStatus": status}
	// The first tracks go with the playlist itself: YouTube turns down
	// edits of a playlist made a moment ago.
	if len(videoIDs) > 0 {
		body["videoIds"] = videoIDs
	}
	n, err := c.call(ctx, "playlist/create", body, nil)
	if err != nil {
		return "", err
	}
	id := n.get("playlistId").str()
	if id == "" {
		return "", errRefused
	}
	return id, nil
}

// DeletePlaylist deletes a playlist the user made on YouTube Music, by its
// playlist ID, as YouTube Music's website does: it goes from YouTube too,
// and can't come back. Only playlists of the user's, PL…, can go: never
// the liked songs, nor the playlists YouTube makes, which this refuses
// without asking YouTube. A refusal of YouTube's leaves the session as it
// was, unless YouTube ended it.
func (c *Client) DeletePlaylist(ctx context.Context, playlistID string) error {
	_, err := c.deletePlaylist(ctx, playlistID)
	return err
}

// deletePlaylist is DeletePlaylist, which returns YouTube's answer too: the
// website shows "Playlist deleted" for its handlePlaylistDeletionCommand.
func (c *Client) deletePlaylist(ctx context.Context, playlistID string) (node, error) {
	if err := c.session(); err != nil {
		return node{}, err
	}
	id := strings.TrimPrefix(playlistID, "VL")
	if len(id) <= 2 || !strings.HasPrefix(id, "PL") {
		return node{}, errNotDeletable
	}
	// The website sends a deletePlaylistContext too when the endpoint it
	// was given has one; none has been seen.
	n, err := c.call(ctx, "playlist/delete", map[string]any{"playlistId": id}, nil)
	var api *APIError
	switch {
	case err == nil:
		return n, nil
	case errors.As(err, &api) && (api.Status == http.StatusBadRequest || api.Status == http.StatusNotFound):
		return node{}, errDeleteRefused
	}
	return node{}, c.refusedOrEnded(ctx, err, errDeleteRefused)
}

// errNotDeletable is a delete of what isn't a playlist the user made.
var errNotDeletable = errors.New("only a playlist you made on YouTube Music can be deleted")

// errDeleteRefused is a delete YouTube refused, while the session still
// works.
var errDeleteRefused = errors.New("YouTube Music refused: it may be gone already, or another account's")

// AddToPlaylist adds a video to a playlist of the user. One the playlist
// holds already YouTube refuses, which is ErrAlreadyInPlaylist:
// AddToPlaylistAnyway adds it a second time.
func (c *Client) AddToPlaylist(ctx context.Context, playlistID, videoID string) error {
	return c.editPlaylist(ctx, playlistID, map[string]any{"action": "ACTION_ADD_VIDEO", "addedVideoId": videoID},
		errors.New("YouTube Music did not add it"))
}

// RemoveFromPlaylist takes a video out of a playlist of the user. entryID
// names its place in the playlist, so that of a track there twice, one
// goes.
func (c *Client) RemoveFromPlaylist(ctx context.Context, playlistID, entryID, videoID string) error {
	if entryID == "" {
		return errors.New("YouTube Music gave no place in the playlist for this track: open the playlist again")
	}
	return c.editPlaylist(ctx, playlistID, map[string]any{"action": "ACTION_REMOVE_VIDEO", "setVideoId": entryID, "removedVideoId": videoID},
		errors.New("YouTube Music did not take it out of the playlist"))
}

// editPlaylist applies one action to a playlist. YouTube answers a refused
// edit with a status that does not say it succeeded, which refusedEdit
// tells the reason of, refused when it can't; an edit of a playlist that
// isn't the account's, with 401 or 403, which leaves the session as it
// was.
func (c *Client) editPlaylist(ctx context.Context, playlistID string, action map[string]any, refused error) error {
	_, err := c.editPlaylistAnswer(ctx, playlistID, action, refused, errNotYours)
	return err
}

// editPlaylistAnswer is editPlaylist, which returns YouTube's answer too,
// and refuses with denied an edit that YouTube answers with 401 or 403.
func (c *Client) editPlaylistAnswer(ctx context.Context, playlistID string, action map[string]any, refused, denied error) (node, error) {
	return c.editActions(ctx, playlistID, []any{action}, refused, denied)
}

// editActions is editPlaylistAnswer of several actions in one edit, as
// the adds of a batch (batch.go).
func (c *Client) editActions(ctx context.Context, playlistID string, actions []any, refused, denied error) (node, error) {
	if err := c.session(); err != nil {
		return node{}, err
	}
	playlistID = strings.TrimPrefix(playlistID, "VL")
	if playlistID == "" {
		return node{}, errors.New("no playlist given")
	}
	n, err := c.call(ctx, "browse/edit_playlist", map[string]any{"playlistId": playlistID, "actions": actions}, nil)
	if err != nil {
		return node{}, c.refusedOrEnded(ctx, err, denied)
	}
	if !strings.Contains(n.get("status").str(), "SUCCEEDED") {
		return n, refusedEdit(n, refused)
	}
	return n, nil
}

// errRefused is a write YouTube answered without making it, as it does for
// an account that must first set up a channel.
var errRefused = errors.New("YouTube Music refused: the account may need a channel first, on youtube.com")

// errNotYours is an edit of a playlist YouTube refused, while the session
// still works.
var errNotYours = errors.New("YouTube Music refused: the playlist may be another account's")

// uniqueIDs returns ids without the empty ones and the repeats.
func uniqueIDs(ids []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, id := range ids {
		if id = strings.TrimSpace(id); id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}
