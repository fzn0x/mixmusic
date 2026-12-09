package settings

import (
	"encoding/json"
	"testing"
)

// TestShowDislikes has new installs and the settings of earlier versions
// keep Track info from asking Return YouTube Dislike (#664) until the user
// turns it on.
func TestShowDislikes(t *testing.T) {
	for file, want := range map[string]bool{`{}`: false, `{"showDislikes":true}`: true, `{"showDislikes":false}`: false} {
		s := Default()
		if err := json.Unmarshal([]byte(file), &s); err != nil {
			t.Fatal(err)
		}
		if s = s.Clean(); s.ShowDislikes != want {
			t.Errorf("%s: ShowDislikes %v, not %v", file, s.ShowDislikes, want)
		}
	}
}
