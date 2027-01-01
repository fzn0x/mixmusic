package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

// TestCommentsVideo shows the comments of a YouTube Music track's own
// video, and of a Spotify track's recording once it's found: none of a
// file on this computer, nor of a Spotify track before.
func TestCommentsVideo(t *testing.T) {
	a := newQuietApp(t, nil)
	c := &Catalog{a}
	spotify := media.Track{ID: "spotify:1", Source: media.SourceSpotify, Title: "Matched"}
	file := media.Track{ID: media.ID(media.SourceFile, "C:/Music/song.flac"), Source: media.SourceFile, Title: "Song"}
	for _, tc := range []struct {
		t    media.Track
		want string
	}{{ytTrack("aaaaaaaaaaa"), "aaaaaaaaaaa"}, {spotify, ""}, {file, ""}} {
		if got := c.CommentsVideo(tc.t); got != tc.want {
			t.Errorf("the video of %s = %q, want %q", tc.t.ID, got, tc.want)
		}
	}
	matched := ytTrack("bbbbbbbbbbb")
	matched.Title = "Matched"
	if err := a.matcher.Known.Set(map[string]media.Track{"spotify:1": matched}); err != nil {
		t.Fatal(err)
	}
	if got := c.CommentsVideo(spotify); got != "bbbbbbbbbbb" {
		t.Errorf("the video of a Spotify track found = %q", got)
	}
}

// TestVideoPageAndComments asks YouTube's website for a video's page and
// a page of its comments, through the app's client.
func TestVideoPageAndComments(t *testing.T) {
	a := newQuietApp(t, nil)
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct{ VideoID, Continuation string }
		_ = json.NewDecoder(r.Body).Decode(&body)
		asked = append(asked, r.URL.Path+" "+body.VideoID+body.Continuation)
		if body.VideoID != "" {
			w.Write([]byte(`{"currentVideoEndpoint":{"watchEndpoint":{"videoId":"vid"}},"contents":{"twoColumnWatchNextResults":{"results":{"results":{"contents":[
				{"videoPrimaryInfoRenderer":{"videoActions":{"menuRenderer":{"topLevelButtons":[{"segmentedLikeDislikeButtonViewModel":{"likeCountEntity":{"likeCountIfIndifferentNumber":"1234"}}}]}}}},
				{"itemSectionRenderer":{"sectionIdentifier":"comment-item-section","contents":[{"continuationItemRenderer":{"continuationEndpoint":{"continuationCommand":{"token":"first"}}}}]}}]}}}}}`))
			return
		}
		w.Write([]byte(`{"onResponseReceivedEndpoints":[{"reloadContinuationItemsCommand":{"continuationItems":[
			{"commentThreadRenderer":{"comment":{"commentRenderer":{"commentId":"c1","authorText":{"simpleText":"@fan"},"contentText":{"simpleText":"hi"}}}}}]}}]}`))
	}))
	defer srv.Close()
	a.youtube.BaseURL = srv.URL
	c := &Catalog{a}
	page, err := c.VideoPage(t.Context(), "vid")
	if err != nil || page.Likes != 1234 || page.Comments != "first" {
		t.Fatalf("page = %+v, %v", page, err)
	}
	comments, err := c.Comments(t.Context(), "vid", page.Comments)
	if err != nil || len(comments.Comments) != 1 || comments.Comments[0].Text != "hi" {
		t.Fatalf("comments = %+v, %v", comments, err)
	}
	if len(asked) != 2 || asked[0] != "/youtubei/v1/next vid" || asked[1] != "/youtubei/v1/next first" {
		t.Errorf("asked %q", asked)
	}
}
