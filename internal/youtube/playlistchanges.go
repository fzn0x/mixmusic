package youtube

// The changes that keep a playlist of the user's in step with a mix
// (#642): adds, removals and moves of its videos, and its name. They go
// as the writes of many videos do (batch.go): edits of up to
// playlistBatch actions each, an edit that fails tried up to batchTries
// times, and the first edit of a playlist made a moment ago waiting for
// YouTube to take the playlist in.

import (
	"context"
	"errors"
)

// ChangeKind is what a PlaylistChange does.
type ChangeKind int

const (
	// ChangeAdd adds VideoID at the playlist's end, also when the playlist
	// holds it already: what a send adds, the mix holds that many times.
	ChangeAdd ChangeKind = iota
	// ChangeRemove takes the entry Entry, of VideoID, out of the playlist.
	ChangeRemove
	// ChangeMove moves the entry Entry to just before the entry Before, or
	// to the playlist's end when Before is "".
	ChangeMove
	// ChangeRename names the playlist Title.
	ChangeRename
	// ChangeDescribe sets the playlist's description to Description, or
	// takes it off when that is "" (#920).
	ChangeDescribe
)

// PlaylistChange is one change of a playlist of the user's.
type PlaylistChange struct {
	Kind ChangeKind
	// VideoID is the video added, taken out or moved.
	VideoID string
	// Entry names the entry taken out or moved, by its place in the
	// playlist (Track.EntryID), and Before the entry it goes before.
	Entry, Before string
	// Title is the playlist's new name.
	Title string
	// Description is the playlist's new description.
	Description string
}

// ChangeOptions say how ChangePlaylist changes a playlist. Its zero value
// changes one that was there before.
type ChangeOptions struct {
	// Fresh is set for a playlist made a moment ago: its first edit waits
	// for YouTube to take the playlist in, as AddOptions.Fresh does.
	Fresh bool
}

// errChangeRefused is an edit YouTube answered without making it.
var errChangeRefused = errors.New("YouTube Music did not change the playlist")

// ChangePlaylist makes changes to a playlist of the user's, by its
// playlist ID, in their order, playlistBatch to an edit, each edit tried
// up to batchTries times. It returns the entries YouTube gave the videos
// added, in the order of their changes, "" for one its answer doesn't
// name, and how many changes were made before an edit failed for good,
// with its error.
func (c *Client) ChangePlaylist(ctx context.Context, playlistID string, changes []PlaylistChange, o ChangeOptions) (entries []string, done int, err error) {
	for i := 0; i < len(changes); i += playlistBatch {
		batch := changes[i:min(i+playlistBatch, len(changes))]
		if o.Fresh && i == 0 {
			if err := pause(ctx, freshWait); err != nil {
				return entries, done, err
			}
		}
		n, err := c.changeBatch(ctx, playlistID, batch)
		if err != nil {
			return entries, done, err
		}
		entries = append(entries, addedEntries(n, batch)...)
		done += len(batch)
	}
	return entries, done, nil
}

// changeBatch makes the changes of batch in one edit, tried up to
// batchTries times, as addBatch adds videos.
func (c *Client) changeBatch(ctx context.Context, playlistID string, batch []PlaylistChange) (node, error) {
	actions := make([]any, len(batch))
	for i, ch := range batch {
		actions[i] = changeAction(ch)
	}
	for try := 1; ; try++ {
		n, err := c.editActions(ctx, playlistID, actions, errChangeRefused, errNotYours)
		if err == nil || try >= batchTries || !tryAgain(ctx, err) {
			return n, err
		}
		if err := pause(ctx, batchWaits[min(try, len(batchWaits))-1]); err != nil {
			return n, err
		}
	}
}

// changeAction is the action of browse/edit_playlist that makes ch. An add
// skips YouTube's check for a video the playlist holds already, as Add
// anyway does.
func changeAction(ch PlaylistChange) map[string]any {
	switch ch.Kind {
	case ChangeRemove:
		return map[string]any{"action": "ACTION_REMOVE_VIDEO", "setVideoId": ch.Entry, "removedVideoId": ch.VideoID}
	case ChangeMove:
		action := map[string]any{"action": "ACTION_MOVE_VIDEO_BEFORE", "setVideoId": ch.Entry}
		if ch.Before != "" {
			action["movedSetVideoIdSuccessor"] = ch.Before
		}
		return action
	case ChangeRename:
		return map[string]any{"action": "ACTION_SET_PLAYLIST_NAME", "playlistName": ch.Title}
	case ChangeDescribe:
		return map[string]any{"action": "ACTION_SET_PLAYLIST_DESCRIPTION", "playlistDescription": ch.Description}
	}
	return map[string]any{"action": "ACTION_ADD_VIDEO", "addedVideoId": ch.VideoID, "dedupeOption": dedupeSkip}
}

// addedEntries returns the entries YouTube's answer n gives the videos the
// adds of batch added, in their order, as playlistEditResults holds them:
// "" for one it doesn't name.
func addedEntries(n node, batch []PlaylistChange) []string {
	given := map[string][]string{}
	for _, r := range n.get("playlistEditResults").list() {
		added := r.get("playlistEditVideoAddedResultData")
		if video := added.get("videoId").str(); video != "" {
			given[video] = append(given[video], added.get("setVideoId").str())
		}
	}
	var out []string
	for _, ch := range batch {
		if ch.Kind != ChangeAdd {
			continue
		}
		entry := ""
		if list := given[ch.VideoID]; len(list) > 0 {
			entry, given[ch.VideoID] = list[0], list[1:]
		}
		out = append(out, entry)
	}
	return out
}
