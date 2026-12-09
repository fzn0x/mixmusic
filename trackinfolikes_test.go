package main

import (
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/youtube"
	"github.com/fzn0x/mixmusic/locales"
)

// TestTrackInfoLikes shows in Track info how many like a track's video on
// YouTube, exactly, from the page the comments read too, once a video;
// that its uploader hides them; and nothing of a file on this computer.
func TestTrackInfoLikes(t *testing.T) {
	f := withComments(t, &fakeComments{pages: map[string]youtube.VideoPage{
		"vid1": {VideoID: "vid1", Likes: 19533278, Comments: "top"},
		"hid":  {VideoID: "hid", Likes: -1},
	}})
	withTrackInfo(t, app.TrackInfo{Plays: app.PlaysEngine})
	s := newTestShell(t)
	tt := tester(t, s)
	s.showTrackInfo(commentsTrack)
	until(t, s, tt, "the likes", func() bool { return tt.HasText("19,533,278") })
	if !tt.HasText(locales.TrackInfoLikes()) {
		t.Errorf("no Likes row: %q", tt.Texts())
	}
	click(t, s, tt, "close")
	s.showTrackInfo(commentsTrack)
	until(t, s, tt, "the likes again", func() bool { return tt.HasText("19,533,278") })
	if got := f.asks(); !slices.Equal(got, []string{"page:vid1"}) {
		t.Errorf("asked %q: the likes are kept for their video", got)
	}
	click(t, s, tt, "close")
	s.showTrackInfo(media.Track{ID: "yt:hid", Source: media.SourceYouTube, Title: "Hidden"})
	until(t, s, tt, "hidden likes", func() bool { return tt.HasText(locales.TrackInfoLikesHidden()) })
	click(t, s, tt, "close")
	s.showTrackInfo(media.Track{ID: media.ID(media.SourceFile, "C:/Music/a.flac"), Source: media.SourceFile, Title: "Slow Tide"})
	until(t, s, tt, "a file's Track info", func() bool { return tt.HasText("Slow Tide") })
	if tt.HasText(locales.TrackInfoLikes()) {
		t.Errorf("a file has likes: %q", tt.Texts())
	}
}
