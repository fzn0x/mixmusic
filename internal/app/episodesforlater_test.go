package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

// laterPage is YouTube Music's page of the episodes saved for later, of
// the videos ids, each at the place SET and its ID.
func laterPage(ids ...string) map[string]any {
	var rows []any
	for _, id := range ids {
		var row any
		json.Unmarshal([]byte(fmt.Sprintf(`{"musicResponsiveListItemRenderer":{
			"flexColumns":[
				{"musicResponsiveListItemFlexColumnRenderer":{"text":{"runs":[{"text":"Episode %[1]s","navigationEndpoint":{"watchEndpoint":{"videoId":"%[1]s"}}}]}}},
				{"musicResponsiveListItemFlexColumnRenderer":{"text":{"runs":[{"text":"The Lab"}]}}}],
			"overlay":{"musicItemThumbnailOverlayRenderer":{"content":{"musicPlayButtonRenderer":{"playNavigationEndpoint":{"watchEndpoint":{"videoId":"%[1]s",
				"watchEndpointMusicSupportedConfigs":{"watchEndpointMusicConfig":{"musicVideoType":"MUSIC_VIDEO_TYPE_PODCAST_EPISODE"}}}}}}}},
			"playlistItemData":{"videoId":"%[1]s","playlistSetVideoId":"SET%[1]s"}}}`, id)), &row)
		rows = append(rows, row)
	}
	return signedInAnswer(map[string]any{"contents": map[string]any{"twoColumnBrowseResultsRenderer": map[string]any{
		"tabs": []any{map[string]any{"tabRenderer": map[string]any{"content": map[string]any{"sectionListRenderer": map[string]any{"contents": []any{
			map[string]any{"musicResponsiveHeaderRenderer": map[string]any{"title": runs("Episodes for later")}},
		}}}}}},
		"secondaryContents": map[string]any{"sectionListRenderer": map[string]any{"contents": []any{
			map[string]any{"musicPlaylistShelfRenderer": map[string]any{"contents": rows}},
		}}},
	}}})
}

// TestEpisodesForLater reads the episodes saved for later, the playlist
// SE, saves one there, and takes one out by its place in the list
// (#647).
func TestEpisodesForLater(t *testing.T) {
	a, f := signedInYouTube(t, func(endpoint string) (int, any) {
		if endpoint == "browse/edit_playlist" {
			return http.StatusOK, signedInAnswer(map[string]any{"status": "STATUS_SUCCEEDED"})
		}
		return http.StatusOK, laterPage("ep1", "ep2")
	})
	col := &Collection{a: a}
	later, err := col.EpisodesForLater(context.Background())
	if err != nil || len(later) != 2 || later[1].ID != "yt:ep2" || later[1].EntryID != "SETep2" || !later[1].IsEpisode() {
		t.Fatalf("EpisodesForLater = %+v, %v", later, err)
	}
	if ask := f.asks[0]; ask.endpoint != "browse" || ask.body["browseId"] != "VLSE" {
		t.Errorf("asked %s %v", ask.endpoint, ask.body)
	}
	episode := media.Track{ID: "yt:ep3", Source: media.SourceYouTube, Episode: &media.Episode{}}
	if err := col.SetSavedForLater(context.Background(), episode, true); err != nil {
		t.Fatal(err)
	}
	ask := f.asks[len(f.asks)-1]
	action, _ := ask.body["actions"].([]any)
	if ask.endpoint != "browse/edit_playlist" || ask.body["playlistId"] != "SE" || len(action) != 1 ||
		action[0].(map[string]any)["action"] != "ACTION_ADD_VIDEO" || action[0].(map[string]any)["addedVideoId"] != "ep3" {
		t.Errorf("saving asked %s %v", ask.endpoint, ask.body)
	}
	if err := col.SetSavedForLater(context.Background(), later[1], false); err != nil {
		t.Fatal(err)
	}
	ask = f.asks[len(f.asks)-1]
	action, _ = ask.body["actions"].([]any)
	if ask.body["playlistId"] != "SE" || len(action) != 1 || action[0].(map[string]any)["action"] != "ACTION_REMOVE_VIDEO" ||
		action[0].(map[string]any)["setVideoId"] != "SETep2" || action[0].(map[string]any)["removedVideoId"] != "ep2" {
		t.Errorf("taking out asked %s %v", ask.endpoint, ask.body)
	}
	song := media.Track{ID: "yt:song", Source: media.SourceYouTube}
	if err := col.SetSavedForLater(context.Background(), song, true); err == nil {
		t.Error("a song saved for later")
	}
}
