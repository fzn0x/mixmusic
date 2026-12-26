package youtube

import (
	"context"
	"errors"
	"testing"
	"time"
)

// TestPrivateSearchesSignedOut asks the searches and the suggestions
// signed out while a private session keeps the searches (#662): through
// the anonymous call, with no cookie, no authorization and no visitor ID,
// and signed in again once it ends.
func TestPrivateSearchesSignedOut(t *testing.T) {
	c, requests, _ := fakeYouTube(t, func(string) any {
		return map[string]any{"responseContext": map[string]any{"visitorData": "VISITOR"}}
	})
	c.SetCookies(session)
	ctx := context.Background()
	// A visitor ID, which a signed in request sends, and an anonymous one
	// doesn't.
	if _, err := c.Search(ctx, "moss", FilterSongs); err != nil {
		t.Fatal(err)
	}
	c.SetPrivate(Private{Searches: true})
	if _, err := c.Search(ctx, "moss", FilterSongs); err != nil {
		t.Fatal(err)
	}
	if _, err := c.SearchAll(ctx, "moss"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Suggestions(ctx, "mo"); err != nil {
		t.Fatal(err)
	}
	if _, err := (Here{c}).Search(ctx, "moss", FilterSongs); err != nil {
		t.Fatal(err)
	}
	got := requests()
	if len(got) != 10 { // Here asks twice, as nothing is found
		t.Fatalf("%d requests, want 10", len(got))
	}
	if h := got[0].header; h.Get("Cookie") == "" || h.Get("Authorization") == "" {
		t.Errorf("before the session, the search went signed out: %v", h)
	}
	for _, r := range got[1:] {
		if h := r.header; h.Get("Cookie") != "" || h.Get("Authorization") != "" || h.Get("X-Goog-Visitor-Id") != "" {
			t.Errorf("during the session, %s went with %q, %q and %q", r.path, h.Get("Cookie"), h.Get("Authorization"), h.Get("X-Goog-Visitor-Id"))
		}
	}
	if !c.SignedIn() {
		t.Fatal("the session signed the client out")
	}
	c.SetPrivate(Private{Plays: true})
	if _, err := c.Suggestions(ctx, "mo"); err != nil {
		t.Fatal(err)
	}
	if h := requests()[10].header; h.Get("Cookie") == "" {
		t.Error("a session of the plays alone asked the suggestions signed out")
	}
}

// TestPrivatePlaysReportNothing reports no play and no watch time while a
// private session keeps the plays, and nothing either for a play whose
// session started while its report waited for YouTube's player: the
// client checks just before it sends.
func TestPrivatePlaysReportNothing(t *testing.T) {
	c, requests := watchYouTube(t, episodeTracking, allowAll)
	c.SetCookies(session)
	ctx := context.Background()
	c.SetPrivate(Private{Plays: true})
	if err := c.ReportPlay(ctx, "ep12"); err != nil {
		t.Fatal(err)
	}
	if w, err := c.StartWatch(ctx, "ep12"); !errors.Is(err, ErrPrivate) || w != nil {
		t.Errorf("StartWatch = %v, %v", w, err)
	}
	if got := requests(); len(got) != 0 {
		t.Fatalf("during the session: %+v", got)
	}

	// A watch that started before the session sends nothing during it.
	c.SetPrivate(Private{})
	w, err := c.StartWatch(ctx, "ep12")
	if err != nil {
		t.Fatal(err)
	}
	before := len(requests())
	c.SetPrivate(Private{Plays: true})
	if err := w.Report(ctx, WatchReport{At: 10 * time.Second, Elapsed: 10 * time.Second}); err != nil {
		t.Fatal(err)
	}
	if got := requests(); len(got) != before {
		t.Errorf("a watch reported during the session: %+v", got[before:])
	}
}

// TestPrivatePlayChecksBeforeSending starts a private session while the
// play's report waits for the player's response: the play isn't reported.
func TestPrivatePlayChecksBeforeSending(t *testing.T) {
	var c *Client
	c, requests, _ := fakeYouTube(t, func(path string) any {
		if path == "/youtubei/v1/player" {
			c.SetPrivate(Private{Plays: true})
			return map[string]any{"playbackTracking": map[string]any{
				"videostatsPlaybackUrl": map[string]any{"baseUrl": "https://s.youtube.com/api/stats/playback?docid=v1"},
			}}
		}
		return map[string]any{}
	})
	c.SetCookies(session)
	if err := c.ReportPlay(context.Background(), "v1"); err != nil {
		t.Fatal(err)
	}
	if got := requests(); len(got) != 1 || got[0].path != "/youtubei/v1/player" {
		t.Errorf("requests = %+v, want the player's alone", got)
	}
}
