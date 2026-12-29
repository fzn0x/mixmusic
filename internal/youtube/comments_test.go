package youtube

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// jsonNode decodes a JSON answer written in a test.
func jsonNode(t *testing.T, s string) node {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatal(err)
	}
	return node{v}
}

// TestParseVideoPage reads the likes and the comments' first token of a
// video's page, recorded from YouTube's website signed out, and of one
// whose comments are turned off.
func TestParseVideoPage(t *testing.T) {
	page, err := parseVideoPage(fixture(t, "next-comments"), "dQw4w9WgXcQ")
	if err != nil {
		t.Fatal(err)
	}
	want := VideoPage{VideoID: "dQw4w9WgXcQ", Likes: 19533278,
		Comments: "Eg0SC2RRdzR3OVdnWGNRGAYyJSIRIgtkUXc0dzlXZ1hjUTAAeAJCEGNvbW1lbnRzLXNlY3Rpb24%3D"}
	if !reflect.DeepEqual(page, want) {
		t.Errorf("page = %+v, want %+v", page, want)
	}
	off, err := parseVideoPage(fixture(t, "next-comments-off"), "XqZsoesa55w")
	if err != nil || !off.CommentsOff || off.Comments != "" || off.Likes != 47162195 {
		t.Errorf("a page with its comments off = %+v, %v", off, err)
	}
	// The answer of another video is none of this one's.
	if _, err := parseVideoPage(fixture(t, "next-comments"), "XqZsoesa55w"); !errors.Is(err, ErrNotFound) {
		t.Errorf("another video's page: %v, want ErrNotFound", err)
	}
}

// TestParseVideoPageWithout reads a page whose comments are in the panel
// beside the video alone, one with a live chat and no comments, and one
// whose like button shows no count.
func TestParseVideoPageWithout(t *testing.T) {
	panel := jsonNode(t, `{"currentVideoEndpoint":{"watchEndpoint":{"videoId":"v1"}},
		"engagementPanels":[{"engagementPanelSectionListRenderer":{"panelIdentifier":"engagement-panel-structured-description"}},
		{"engagementPanelSectionListRenderer":{"panelIdentifier":"engagement-panel-comments-section","content":{"sectionListRenderer":{"contents":[
		{"itemSectionRenderer":{"contents":[{"continuationItemRenderer":{"continuationEndpoint":{"continuationCommand":{"token":"panel-token"}}}}],
		"sectionIdentifier":"comment-item-section"}}]}}}}]}`)
	if page, err := parseVideoPage(panel, "v1"); err != nil || page.Comments != "panel-token" || page.CommentsOff || page.Likes != -1 {
		t.Errorf("comments in the panel alone = %+v, %v", page, err)
	}
	live := jsonNode(t, `{"currentVideoEndpoint":{"watchEndpoint":{"videoId":"v2"}},
		"contents":{"twoColumnWatchNextResults":{"results":{"results":{"contents":[{"videoPrimaryInfoRenderer":{}}]}},
		"conversationBar":{"liveChatRenderer":{}}}}}`)
	if page, err := parseVideoPage(live, "v2"); err != nil || !page.CommentsOff {
		t.Errorf("a live stream with its chat = %+v, %v", page, err)
	}
	hidden := jsonNode(t, `{"currentVideoEndpoint":{"watchEndpoint":{"videoId":"v3"}},
		"contents":{"twoColumnWatchNextResults":{"results":{"results":{"contents":[{"videoPrimaryInfoRenderer":{"videoActions":
		{"menuRenderer":{"topLevelButtons":[{"segmentedLikeDislikeButtonViewModel":{"likeCountEntity":
		{"likeCountIfIndifferent":{"content":"Like"},"likeCountLabel":{"content":"Likes"}}}}]}}}}]}}}}}`)
	if page, err := parseVideoPage(hidden, "v3"); err != nil || page.Likes != -1 {
		t.Errorf("a page whose likes are hidden = %+v, %v", page, err)
	}
}

// TestParseComments reads the first page of a video's comments, recorded
// signed out: their count and sort menu, three threads of today's shape,
// and the token of the next page.
func TestParseComments(t *testing.T) {
	page := parseComments(fixture(t, "comments-top"), "dQw4w9WgXcQ")
	if page.Count != 2463240 {
		t.Errorf("count = %d, want 2463240", page.Count)
	}
	if len(page.Sorts) != 2 || page.Sorts[0].Title != "Top" || !page.Sorts[0].Selected ||
		page.Sorts[1].Title != "Newest" || page.Sorts[1].Selected || page.Sorts[1].Token == "" {
		t.Errorf("sorts = %+v", page.Sorts)
	}
	if page.Next == "" {
		t.Error("no token of the next page")
	}
	if len(page.Comments) != 3 {
		t.Fatalf("%d comments, want 3: %+v", len(page.Comments), page.Comments)
	}
	first := page.Comments[0]
	want := Comment{ID: "UgyEnXfdC-umwvTt8JF4AaABAg", Author: "@Oatman69",
		Avatar:    "https://yt3.ggpht.com/ghenbV7T5VMOA3iqp3PThC82exqcu7iVng_iWNx1Ujak72Ti4oZZ_XzSVzIrfk9arP1XrFtnZA=s88-c-k-c0x00ffffff-no-rj",
		Published: "7 years ago", Ago: Age{7, AgeYear},
		Text:  "Gonna flag this for nudity so I can rick roll the YouTube staff",
		Parts: []media.TextRun{{Text: "Gonna flag this for nudity so I can rick roll the YouTube staff"}},
		Likes: 572000, Replies: 745, RepliesToken: first.RepliesToken}
	if !reflect.DeepEqual(first, want) || first.RepliesToken == "" {
		t.Errorf("first comment = %+v\nwant %+v", first, want)
	}
	if third := page.Comments[2]; !third.Edited || third.Published != "7 years ago" {
		t.Errorf("an edited comment = %+v", third)
	}
}

// TestParseCommentReplies reads a page of a comment's replies, with the
// token of Show more replies.
func TestParseCommentReplies(t *testing.T) {
	page := parseComments(fixture(t, "comments-replies"), "dQw4w9WgXcQ")
	var authors []string
	for _, c := range page.Comments {
		authors = append(authors, c.Author)
	}
	if strings.Join(authors, " ") != "@OwO-. @VictorGamerLOL @plerberforth" || page.Next == "" || page.Count != -1 {
		t.Errorf("replies by %q, next %q, count %d", authors, page.Next, page.Count)
	}
	if page.Comments[0].Likes != 64000 || page.Comments[0].RepliesToken != "" {
		t.Errorf("first reply = %+v", page.Comments[0])
	}
}

// TestParseCommentLinks reads a comment whose time YouTube links to its
// video, and the creator's pinned comment, which links to another video.
func TestParseCommentLinks(t *testing.T) {
	page := parseComments(fixture(t, "comments-time"), "khnokW3Mw24")
	if len(page.Comments) != 1 {
		t.Fatalf("%d comments, want 1", len(page.Comments))
	}
	want := []media.TextRun{{Text: "4:38", Seek: true, AtMs: 278000}, {Text: " THE BEST BASS LINE IVE HEARD"}}
	if got := page.Comments[0].Parts; !reflect.DeepEqual(got, want) {
		t.Errorf("parts = %+v, want %+v", got, want)
	}
	pinned := parseComments(fixture(t, "comments-pinned"), "jfKfPfyJRdk").Comments
	if len(pinned) != 1 {
		t.Fatalf("%d comments, want 1", len(pinned))
	}
	c := pinned[0]
	if !c.Pinned || !c.Creator || !c.Verified || !c.Artist || c.Hearted || c.Replies != 2 {
		t.Errorf("the creator's pinned comment = %+v", c)
	}
	if len(c.Parts) != 3 || c.Parts[1].Text != "https://youtu.be/EWrX250Zhko" || c.Parts[1].Link != "https://www.youtube.com/watch?v=EWrX250Zhko" ||
		c.Parts[0].Text+c.Parts[1].Text+c.Parts[2].Text != c.Text {
		t.Errorf("parts = %+v", c.Parts)
	}
}

// TestParseOldComments reads comments of the older shape, which held their
// words, author and counts in a commentRenderer, as YouTube's website had
// them before its view models.
func TestParseOldComments(t *testing.T) {
	n := jsonNode(t, `{"onResponseReceivedEndpoints":[
		{"reloadContinuationItemsCommand":{"continuationItems":[{"commentsHeaderRenderer":{"countText":{"runs":[{"text":"1,204"},{"text":" Comments"}]},
		"sortMenu":{"sortFilterSubMenuRenderer":{"subMenuItems":[{"title":"Top comments","selected":true,"serviceEndpoint":{"continuationCommand":{"token":"top"}}},
		{"title":"Newest first","selected":false,"serviceEndpoint":{"continuationCommand":{"token":"new"}}}]}}}}]}},
		{"reloadContinuationItemsCommand":{"continuationItems":[
		{"commentThreadRenderer":{"comment":{"commentRenderer":{"commentId":"old1","authorText":{"simpleText":"@band"},
		"authorThumbnail":{"thumbnails":[{"url":"https://yt3.ggpht.com/a=s48"},{"url":"https://yt3.ggpht.com/a=s88"}]},
		"contentText":{"runs":[{"text":"the drop at "},{"text":"1:05","navigationEndpoint":{"watchEndpoint":{"videoId":"vid","startTimeSeconds":65}}},
		{"text":" and "},{"text":"our site","navigationEndpoint":{"urlEndpoint":{"url":"https://www.youtube.com/redirect?event=comments&q=https%3A%2F%2Fband.example%2Ftour&redir_token=x"}}}]},
		"publishedTimeText":{"runs":[{"text":"3 weeks ago (edited)"}]},"voteCount":{"simpleText":"1.2K"},"replyCount":12,
		"authorIsChannelOwner":true,"pinnedCommentBadge":{"pinnedCommentBadgeRenderer":{}},
		"actionButtons":{"commentActionButtonsRenderer":{"creatorHeart":{"creatorHeartRenderer":{"isHearted":true}}}},
		"authorCommentBadge":{"authorCommentBadgeRenderer":{"icon":{"iconType":"OFFICIAL_ARTIST_BADGE"}}}}},
		"replies":{"commentRepliesRenderer":{"contents":[{"continuationItemRenderer":{"continuationEndpoint":{"continuationCommand":{"token":"replies-old1"}}}}]}}}},
		{"commentThreadRenderer":{"comment":{"commentRenderer":{"commentId":"old2","authorText":{"simpleText":"@fan"},
		"contentText":{"simpleText":"since 2:15 I cry"},"publishedTimeText":{"runs":[{"text":"1 day ago"}]}}}}},
		{"continuationItemRenderer":{"continuationEndpoint":{"continuationCommand":{"token":"page-2"}}}}]}}]}`)
	page := parseComments(n, "vid")
	if page.Count != 1204 || len(page.Sorts) != 2 || page.Sorts[1].Token != "new" || page.Next != "page-2" || len(page.Comments) != 2 {
		t.Fatalf("page = %+v", page)
	}
	want := Comment{ID: "old1", Author: "@band", Avatar: "https://yt3.ggpht.com/a=s88", Published: "3 weeks ago", Ago: Age{3, AgeWeek}, Edited: true,
		Text: "the drop at 1:05 and our site",
		Parts: []media.TextRun{{Text: "the drop at "}, {Text: "1:05", Seek: true, AtMs: 65000}, {Text: " and "},
			{Text: "our site", Link: "https://band.example/tour"}},
		Likes: 1200, Replies: 12, RepliesToken: "replies-old1", Pinned: true, Hearted: true, Creator: true, Verified: true, Artist: true}
	if !reflect.DeepEqual(page.Comments[0], want) {
		t.Errorf("old comment = %+v\nwant %+v", page.Comments[0], want)
	}
	second := page.Comments[1]
	if second.Ago != (Age{1, AgeDay}) || len(second.Parts) != 3 || !second.Parts[1].Seek || second.Parts[1].AtMs != 135000 {
		t.Errorf("second comment = %+v", second)
	}
}

// TestPartsOfRuns cuts a comment at its runs, which count UTF-16 code
// units, as JavaScript does: an emoji before a link takes two.
func TestPartsOfRuns(t *testing.T) {
	text := "🎶 hear 0:42 or see example.com"
	runs := jsonNode(t, `[{"startIndex":8,"length":4,"onTap":{"innertubeCommand":{"watchEndpoint":{"videoId":"v","startTimeSeconds":42}}}},
		{"startIndex":20,"length":11,"onTap":{"innertubeCommand":{"urlEndpoint":{"url":"https://www.youtube.com/redirect?q=https%3A%2F%2Fexample.com%2F"}}}}]`).list()
	want := []media.TextRun{{Text: "🎶 hear "}, {Text: "0:42", Seek: true, AtMs: 42000}, {Text: " or see "},
		{Text: "example.com", Link: "https://example.com/"}}
	if got := partsOfRuns(text, runs, "v"); !reflect.DeepEqual(got, want) {
		t.Errorf("parts = %+v\nwant %+v", got, want)
	}
	// Runs past the text, or of nowhere to go, leave it as it is.
	bad := jsonNode(t, `[{"startIndex":30,"length":9,"onTap":{"innertubeCommand":{"urlEndpoint":{"url":"https://example.com"}}}},
		{"startIndex":0,"length":2,"onTap":{"innertubeCommand":{"urlEndpoint":{"url":"javascript:alert(1)"}}}}]`).list()
	if got := partsOfRuns(text, bad, "v"); len(got) != 3 || got[1].Text != "0:42" || got[0].Link != "" {
		t.Errorf("bad runs gave %+v", got)
	}
}

// TestPlainParts finds the times a comment names that stand alone.
func TestPlainParts(t *testing.T) {
	for _, tc := range []struct {
		text  string
		times []time.Duration
	}{
		{"2:15 and 1:02:03", []time.Duration{135 * time.Second, time.Hour + 2*time.Minute + 3*time.Second}},
		{"1:00 2:00", []time.Duration{time.Minute, 2 * time.Minute}},
		{"75:10 in", []time.Duration{75*time.Minute + 10*time.Second}},
		{"16:9 is wide, 123:45 and 1:60 and 1:75:00 are none", nil},
		{"no times", nil},
	} {
		var got []time.Duration
		var joined string
		for _, p := range plainParts(tc.text) {
			if p.Seek {
				got = append(got, time.Duration(p.AtMs)*time.Millisecond)
			}
			joined += p.Text
		}
		if !reflect.DeepEqual(got, tc.times) || joined != tc.text {
			t.Errorf("%q: times %v, want %v; text %q", tc.text, got, tc.times, joined)
		}
	}
}

// TestLinkOf opens what a comment links: other videos, channels and
// hashtags on YouTube, and the addresses its redirect leads to; nothing
// that isn't http or https.
func TestLinkOf(t *testing.T) {
	for _, tc := range []struct{ cmd, want string }{
		{`{"watchEndpoint":{"videoId":"other","startTimeSeconds":30}}`, "https://www.youtube.com/watch?v=other&t=30s"},
		{`{"browseEndpoint":{"browseId":"UC1","canonicalBaseUrl":"/@band"}}`, "https://www.youtube.com/@band"},
		{`{"commandMetadata":{"webCommandMetadata":{"url":"/hashtag/rickroll"}},"browseEndpoint":{"browseId":"FE"}}`, "https://www.youtube.com/hashtag/rickroll"},
		{`{"urlEndpoint":{"url":"https://www.youtube.com/redirect?event=comments&q=http%3A%2F%2Fexample.org"}}`, "http://example.org"},
		{`{"urlEndpoint":{"url":"https://open.spotify.com/track/1"}}`, "https://open.spotify.com/track/1"},
		{`{"urlEndpoint":{"url":"file:///etc/passwd"}}`, ""},
		{`{"urlEndpoint":{"url":"javascript:alert(1)"}}`, ""},
		{`{}`, ""},
	} {
		got, ok := linkOf(jsonNode(t, tc.cmd), "this")
		if got.Link != tc.want || ok != (tc.want != "") || got.Seek {
			t.Errorf("%s: %+v, %v; want %q", tc.cmd, got, ok, tc.want)
		}
	}
}

// TestCommentsAsked asks for a video's page and its comments from
// YouTube's website, as a visitor: no cookies, no visitor ID, and the
// website's client.
func TestCommentsAsked(t *testing.T) {
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Context      struct{ Client struct{ ClientName string } }
			VideoID      string
			Continuation string
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if r.URL.Path != "/youtubei/v1/next" || r.Header.Get("Cookie") != "" || r.Header.Get("X-Goog-Visitor-Id") != "" ||
			body.Context.Client.ClientName != "WEB" {
			t.Errorf("asked %s as %q, cookies %q", r.URL.Path, body.Context.Client.ClientName, r.Header.Get("Cookie"))
		}
		name := "comments-top"
		if body.VideoID != "" {
			name = "next-comments"
		}
		asked = append(asked, body.VideoID+body.Continuation)
		data, _ := os.ReadFile("testdata/" + name + ".json")
		w.Write(data)
	}))
	defer srv.Close()
	c := New()
	c.BaseURL = srv.URL
	c.setVisitorID("visitor")
	ctx := context.Background()
	page, err := c.VideoPage(ctx, "dQw4w9WgXcQ")
	if err != nil {
		t.Fatal(err)
	}
	comments, err := c.Comments(ctx, "dQw4w9WgXcQ", page.Comments)
	if err != nil || len(comments.Comments) != 3 {
		t.Fatalf("comments = %+v, %v", comments, err)
	}
	if len(asked) != 2 || asked[0] != "dQw4w9WgXcQ" || asked[1] != page.Comments {
		t.Errorf("asked %q", asked)
	}
	if _, err := c.Comments(ctx, "dQw4w9WgXcQ", ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("no token: %v", err)
	}
}

// TestLiveComments reads a video's likes, its comments, a second page, its
// newest comments and a thread's replies from YouTube itself, signed out:
//
//	MIXMUSIC_LIVE=1 go test ./internal/youtube -run LiveComments -v
func TestLiveComments(t *testing.T) {
	if os.Getenv("MIXMUSIC_LIVE") == "" {
		t.Skip("set MIXMUSIC_LIVE=1 to query YouTube")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	c := New()
	page, err := c.VideoPage(ctx, "dQw4w9WgXcQ")
	if err != nil || page.Likes <= 0 || page.Comments == "" || page.CommentsOff {
		t.Fatalf("video page = %+v, %v", page, err)
	}
	first, err := c.Comments(ctx, page.VideoID, page.Comments)
	if err != nil || first.Count <= 0 || len(first.Comments) == 0 || first.Next == "" || len(first.Sorts) != 2 {
		t.Fatalf("first page: %d comments of %d, next %q, sorts %+v, %v", len(first.Comments), first.Count, first.Next, first.Sorts, err)
	}
	t.Logf("%d likes, %d comments; the first by %s, %s", page.Likes, first.Count, first.Comments[0].Author, first.Comments[0].Published)
	second, err := c.Comments(ctx, page.VideoID, first.Next)
	if err != nil || len(second.Comments) == 0 || second.Comments[0].ID == first.Comments[0].ID {
		t.Errorf("second page: %d comments, %v", len(second.Comments), err)
	}
	newest, err := c.Comments(ctx, page.VideoID, first.Sorts[1].Token)
	if err != nil || len(newest.Comments) == 0 || !newest.Sorts[1].Selected {
		t.Errorf("newest: %d comments, sorts %+v, %v", len(newest.Comments), newest.Sorts, err)
	}
	for _, cm := range first.Comments {
		if cm.RepliesToken == "" {
			continue
		}
		replies, err := c.Comments(ctx, page.VideoID, cm.RepliesToken)
		if err != nil || len(replies.Comments) == 0 {
			t.Errorf("replies of %s: %d, %v", cm.ID, len(replies.Comments), err)
		}
		break
	}
	off, err := c.VideoPage(ctx, "XqZsoesa55w")
	if err != nil || !off.CommentsOff {
		t.Errorf("a video made for children = %+v, %v", off, err)
	}
}
