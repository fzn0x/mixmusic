package youtube

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"testing"
)

// actionsOf returns the actions of a request of browse/edit_playlist.
func actionsOf(t *testing.T, r recorded) []map[string]any {
	t.Helper()
	if r.path != "/youtubei/v1/browse/edit_playlist" {
		t.Fatalf("asked %s", r.path)
	}
	var out []map[string]any
	for _, a := range r.body["actions"].([]any) {
		out = append(out, a.(map[string]any))
	}
	return out
}

// TestChangePlaylist sends the changes of a playlist in edits of 50, each
// change as its action, and takes the entries YouTube gives the videos
// added.
func TestChangePlaylist(t *testing.T) {
	c, requests, _ := fakeYouTube(t, func(string) any {
		return map[string]any{"status": "STATUS_SUCCEEDED", "playlistEditResults": []any{
			map[string]any{"playlistEditVideoAddedResultData": map[string]any{"videoId": "v7", "setVideoId": "set-v7"}},
			map[string]any{"playlistEditVideoAddedResultData": map[string]any{"videoId": "v0", "setVideoId": "set-v0"}},
		}}
	})
	if _, _, err := c.ChangePlaylist(context.Background(), "PLx", []PlaylistChange{{Kind: ChangeAdd, VideoID: "v1"}}, ChangeOptions{}); !errors.Is(err, ErrSignedOut) {
		t.Errorf("signed out: %v", err)
	}
	c.SetCookies(session)
	changes := []PlaylistChange{
		{Kind: ChangeRemove, VideoID: "gone", Entry: "set-gone"},
		{Kind: ChangeMove, VideoID: "m", Entry: "set-m", Before: "set-n"},
		{Kind: ChangeMove, VideoID: "e", Entry: "set-e"},
		{Kind: ChangeRename, Title: "Night walk"},
	}
	for i := range 116 {
		changes = append(changes, PlaylistChange{Kind: ChangeAdd, VideoID: fmt.Sprintf("v%d", i%8)})
	}
	entries, done, err := c.ChangePlaylist(context.Background(), "VLPLx", changes, ChangeOptions{})
	if err != nil || done != len(changes) {
		t.Fatalf("ChangePlaylist = %d done, %v", done, err)
	}
	got := requests()
	if len(got) != 3 {
		t.Fatalf("%d edits, want 3", len(got))
	}
	var sizes []int
	for _, r := range got {
		if r.body["playlistId"] != "PLx" {
			t.Errorf("edited %v", r.body["playlistId"])
		}
		sizes = append(sizes, len(actionsOf(t, r)))
	}
	if !slices.Equal(sizes, []int{50, 50, 20}) {
		t.Errorf("edits of %v actions", sizes)
	}
	first := actionsOf(t, got[0])
	want := []map[string]any{
		{"action": "ACTION_REMOVE_VIDEO", "setVideoId": "set-gone", "removedVideoId": "gone"},
		{"action": "ACTION_MOVE_VIDEO_BEFORE", "setVideoId": "set-m", "movedSetVideoIdSuccessor": "set-n"},
		{"action": "ACTION_MOVE_VIDEO_BEFORE", "setVideoId": "set-e"},
		{"action": "ACTION_SET_PLAYLIST_NAME", "playlistName": "Night walk"},
		{"action": "ACTION_ADD_VIDEO", "addedVideoId": "v0", "dedupeOption": "DEDUPE_OPTION_SKIP"},
	}
	for i, w := range want {
		if fmt.Sprint(first[i]) != fmt.Sprint(w) {
			t.Errorf("action %d = %v, want %v", i, first[i], w)
		}
	}
	// Each answer names v0 and v7: the first add of each, in each edit,
	// takes the entry, and the others take "".
	if len(entries) != 116 {
		t.Fatalf("%d entries, want 116", len(entries))
	}
	if entries[0] != "set-v0" || entries[7] != "set-v7" || entries[1] != "" || entries[8] != "" {
		t.Errorf("entries begin %q", entries[:9])
	}
}

// TestChangePlaylistAgain tries again an edit YouTube turned down, as it
// does those of a playlist made a moment ago, up to three times, and then
// stops, telling how many changes went.
func TestChangePlaylistAgain(t *testing.T) {
	noBatchWaits(t)
	var (
		mu    sync.Mutex
		edits int
	)
	c, requests, _ := statusYouTube(t, func(path string) (int, any) {
		if path == "/youtubei/v1/account/account_menu" {
			return http.StatusOK, accountMenu("1")
		}
		mu.Lock()
		defer mu.Unlock()
		edits++
		switch edits {
		case 1:
			return http.StatusOK, map[string]any{"status": "STATUS_FAILED"}
		case 2:
			return http.StatusConflict, denied(http.StatusConflict)
		case 3:
			return http.StatusOK, map[string]any{"status": "STATUS_SUCCEEDED"}
		}
		return http.StatusForbidden, denied(http.StatusForbidden)
	})
	c.SetCookies(session)
	changes := make([]PlaylistChange, 60)
	for i := range changes {
		changes[i] = PlaylistChange{Kind: ChangeAdd, VideoID: fmt.Sprintf("v%d", i)}
	}
	entries, done, err := c.ChangePlaylist(context.Background(), "PLx", changes, ChangeOptions{Fresh: true})
	if !errors.Is(err, errNotYours) || done != 50 || len(entries) != 50 {
		t.Errorf("ChangePlaylist = %d entries, %d done, %v", len(entries), done, err)
	}
	// Three tries of the first edit, and three of the second, which 403
	// refuses as another account's: the account's menu says the session
	// still works.
	var paths []string
	for _, r := range requests() {
		paths = append(paths, r.path)
	}
	if len(paths) != 9 || paths[8] != "/youtubei/v1/account/account_menu" || c.Rejected() {
		t.Errorf("asked %q", paths)
	}
}
