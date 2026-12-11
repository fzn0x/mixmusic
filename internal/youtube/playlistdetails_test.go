package youtube

import (
	"context"
	"errors"
	"testing"
)

// TestEditPlaylistDetails sends the name and the description of a playlist
// as the two actions of one edit, only those given, and none for
// characters YouTube Music turns down or an empty name.
func TestEditPlaylistDetails(t *testing.T) {
	c, requests, _ := fakeYouTube(t, func(string) any { return map[string]any{"status": "STATUS_SUCCEEDED"} })
	ctx := context.Background()
	str := func(s string) *string { return &s }
	if err := c.EditPlaylistDetails(ctx, "PLx", str("Night walk"), nil); !errors.Is(err, ErrSignedOut) {
		t.Fatalf("signed out: %v", err)
	}
	c.SetCookies(session)
	if err := c.EditPlaylistDetails(ctx, "VLPLx", str(" Night walk "), str(" Slow songs ")); err != nil {
		t.Fatal(err)
	}
	if err := c.EditPlaylistDetails(ctx, "PLx", nil, str("")); err != nil {
		t.Fatal(err)
	}
	if err := c.EditPlaylistDetails(ctx, "PLx", nil, nil); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []*string{str(" "), str("a<b")} {
		if err := c.EditPlaylistDetails(ctx, "PLx", bad, nil); err == nil {
			t.Errorf("name %q was sent", *bad)
		}
	}
	if err := c.EditPlaylistDetails(ctx, "PLx", nil, str("<b>")); err == nil {
		t.Error("a description with < was sent")
	}
	got := requests()
	if len(got) != 2 {
		t.Fatalf("%d edits, want 2", len(got))
	}
	both := actionsOf(t, got[0])
	if got[0].body["playlistId"] != "PLx" || len(both) != 2 ||
		both[0]["action"] != "ACTION_SET_PLAYLIST_NAME" || both[0]["playlistName"] != "Night walk" ||
		both[1]["action"] != "ACTION_SET_PLAYLIST_DESCRIPTION" || both[1]["playlistDescription"] != "Slow songs" {
		t.Errorf("name and description sent %v", both)
	}
	if only := actionsOf(t, got[1]); len(only) != 1 || only[0]["action"] != "ACTION_SET_PLAYLIST_DESCRIPTION" || only[0]["playlistDescription"] != "" {
		t.Errorf("clearing the description sent %v", only)
	}
}

// TestEditPlaylistDetailsRefused says so when YouTube answers without
// making the change, and when the playlist isn't the account's.
func TestEditPlaylistDetailsRefused(t *testing.T) {
	c, _, _ := fakeYouTube(t, func(string) any { return map[string]any{"status": "STATUS_FAILED"} })
	c.SetCookies(session)
	name := "x"
	if err := c.EditPlaylistDetails(context.Background(), "PLx", &name, nil); !errors.Is(err, errChangeRefused) {
		t.Errorf("a refused edit = %v", err)
	}
}
