package youtube

import (
	"encoding/json"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

// TestEpisodeDescription reads the start of an episode's description off
// its row of a show's page, which the page's search reads (#647).
func TestEpisodeDescription(t *testing.T) {
	var v any
	json.Unmarshal([]byte(`{
		"title":{"runs":[{"text":"Why we dream"}]},
		"subtitle":{"runs":[{"text":"Oct 26"}]},
		"description":{"runs":[{"text":"Dreams, memory "},{"text":"and sleep."}]},
		"onTap":{"watchEndpoint":{"videoId":"ep2"}}}`), &v)
	it, ok := parseMultiRowItem(node{v}, media.Ref{ID: "yt:MPSPx", Name: "The Lab"})
	if !ok || it.Track.Episode.Description != "Dreams, memory and sleep." {
		t.Errorf("the row = %+v, %v", it.Track, ok)
	}
}
