package lastfm

import (
	"context"
	"errors"
	"net/url"
	"testing"
)

// TestProRequired tells Last.fm's refusal of a love for want of Pro, as
// it answers since 1 December 2026, from its other errors.
func TestProRequired(t *testing.T) {
	c := testServer(t, func(form url.Values) (int, string) {
		if form.Get("method") == "track.love" {
			return 403, `{"message":"Pro Required - The owner of this API key must have an active Pro subscription to call this method","error":33}`
		}
		return 403, `{"message":"Invalid API key - You must be granted a valid key by last.fm","error":10}`
	})
	ctx := context.Background()
	song := Track{Artist: "Ann", Title: "Song"}
	if err := c.Love(ctx, "SK", song, true); !ProRequired(err) {
		t.Errorf("a love refused for want of Pro: %v", err)
	}
	if err := c.Love(ctx, "SK", song, false); err == nil || ProRequired(err) {
		t.Errorf("an unlove of an invalid key: %v", err)
	}
	if ProRequired(nil) || ProRequired(errors.New("error 33")) {
		t.Error("ProRequired of no API error")
	}
}
