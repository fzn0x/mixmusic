package spotify

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
)

// TestChangePlaylistDetails sends only what changes, trimmed, to Change
// Playlist Details, and no request when nothing does or a name is empty.
func TestChangePlaylistDetails(t *testing.T) {
	status, body := http.StatusOK, ""
	c, got := changes(t, &status, &body)
	ctx := context.Background()
	str := func(s string) *string { return &s }

	if err := c.ChangePlaylistDetails(ctx, "p1", str("  Night walk "), nil); err != nil {
		t.Fatal(err)
	}
	if err := c.ChangePlaylistDetails(ctx, "p1", nil, str("")); err != nil {
		t.Fatal(err)
	}
	if err := c.ChangePlaylistDetails(ctx, "p1", str("Both"), str("For the road")); err != nil {
		t.Fatal(err)
	}
	if err := c.ChangePlaylistDetails(ctx, "p1", nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := c.ChangePlaylistDetails(ctx, "p1", str("  "), nil); err == nil || !strings.Contains(err.Error(), "needs a name") {
		t.Errorf("an empty name: %v", err)
	}
	asked := got()
	if len(asked) != 3 {
		t.Fatalf("asked %+v", asked)
	}
	for _, a := range asked {
		if a.method != http.MethodPut || a.path != "/playlists/p1" {
			t.Errorf("asked %s %s", a.method, a.path)
		}
	}
	if b := asked[0].body; len(b) != 1 || b["name"] != "Night walk" {
		t.Errorf("a rename sent %v", b)
	}
	if b := asked[1].body; len(b) != 1 || b["description"] != "" {
		t.Errorf("clearing the description sent %v", b)
	}
	if b := asked[2].body; len(b) != 2 || b["name"] != "Both" || b["description"] != "For the road" {
		t.Errorf("both sent %v", b)
	}
}

// TestChangePlaylistDetailsRefused tells a playlist of another's, which
// Spotify answers 403, from the refusals of an app in development mode.
func TestChangePlaylistDetailsRefused(t *testing.T) {
	status, body := http.StatusForbidden, `{"error":{"status":403,"message":"You cannot change this playlist"}}`
	c, _ := changes(t, &status, &body)
	name := "x"
	err := c.ChangePlaylistDetails(context.Background(), "p1", &name, nil)
	if !errors.Is(err, ErrPlaylistRefused) {
		t.Errorf("a 403 = %v, want ErrPlaylistRefused", err)
	}
}

// TestChangePlaylistDetailsLength takes a description of 300 characters,
// the most Spotify holds, and sends none longer.
func TestChangePlaylistDetailsLength(t *testing.T) {
	status, body := http.StatusOK, ""
	c, got := changes(t, &status, &body)
	long := strings.Repeat("é", MaxDescription)
	if err := c.ChangePlaylistDetails(context.Background(), "p1", nil, &long); err != nil {
		t.Fatal(err)
	}
	over := long + "x"
	if err := c.ChangePlaylistDetails(context.Background(), "p1", nil, &over); err == nil {
		t.Error("a description of 301 characters was sent")
	}
	if n := len(got()); n != 1 {
		t.Errorf("asked Spotify %d times", n)
	}
}
