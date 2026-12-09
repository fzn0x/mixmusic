package settings

import (
	"encoding/json"
	"testing"
)

// TestPrivateDefaults checks that a new install's private session is off,
// and covers the plays and the searches once it's on, and that settings
// written before there was one read so (#662).
func TestPrivateDefaults(t *testing.T) {
	d := Default().Private
	if d.On || d.Keep || !d.Plays || !d.Searches {
		t.Fatalf("a new install's private session is %+v", d)
	}
	if d.CoversPlays() || d.CoversSearches() {
		t.Error("a session that's off covers something")
	}
	d.On = true
	if !d.CoversPlays() || !d.CoversSearches() {
		t.Error("a session that's on covers less than both")
	}
	d.Searches = false
	if !d.CoversPlays() || d.CoversSearches() {
		t.Error("a session of the plays alone covers the searches, or not the plays")
	}
	s, err := Decode([]byte(`{"youtubeHistory": true}`))
	if err != nil {
		t.Fatal(err)
	}
	if s.Private != Default().Private {
		t.Errorf("settings without a private session read as %+v", s.Private)
	}
	var half Settings = Default()
	if err := json.Unmarshal([]byte(`{"private": {"on": true}}`), &half); err != nil {
		t.Fatal(err)
	}
	if !half.Private.CoversPlays() || !half.Private.CoversSearches() {
		t.Errorf("a session saved without what it covers reads as %+v", half.Private)
	}
}
