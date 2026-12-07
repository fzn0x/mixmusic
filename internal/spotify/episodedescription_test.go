package spotify

import (
	"encoding/json"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

// TestEpisodeDescription keeps an episode's description, which the search
// of its show's page reads (#647).
func TestEpisodeDescription(t *testing.T) {
	var e episodeEntry
	if err := json.Unmarshal([]byte(`{"id": "e1", "name": "Monday", "type": "episode", "description": "News of the week, and the weather."}`), &e); err != nil {
		t.Fatal(err)
	}
	got, ok := toEpisode(&e, media.Ref{ID: "sp:s1", Name: "The Daily Thing"})
	if !ok || got.Episode.Description != "News of the week, and the weather." {
		t.Errorf("episode = %+v, %v", got.Episode, ok)
	}
}
