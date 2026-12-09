package main

// How many like a track on YouTube, in Track info (#585): the exact count
// of the page of its video on YouTube's website, or of the YouTube Music
// recording that plays for a Spotify track, the same answer the comments
// read (comments.go), checked to be of that video. It is asked as Track
// info opens, and kept for each video.

import (
	"context"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/youtube"
	"github.com/fzn0x/mixmusic/locales"
)

// likesRows are the row of Track info that tells how many like t on
// YouTube, or none for a track without a video there.
func (s *shell) likesRows(t media.Track) []infoRow {
	video := s.svc.Catalog.CommentsVideo(t)
	if video == "" {
		return nil
	}
	l := fetch(s, videoPageKey(video), func(ctx context.Context) (youtube.VideoPage, error) { return videoPageOf(s, ctx, video) })
	value, problem := "…", false
	switch {
	case !l.done:
	case l.err != nil:
		value, problem = errorText(l.err), true
	case l.value.Likes < 0:
		value = locales.TrackInfoLikesHidden()
	default:
		value = numeral(int(l.value.Likes))
	}
	return []infoRow{{locales.TrackInfoLikes(), value, problem}}
}

// forgetFailedLikes has Track info of t ask again for its likes, which
// failed the last time.
func (s *shell) forgetFailedLikes(t media.Track) {
	video := s.svc.Catalog.CommentsVideo(t)
	if l, ok := s.loads[videoPageKey(video)].(*loaded[youtube.VideoPage]); ok && l.done && l.err != nil {
		s.forget(videoPageKey(video))
	}
}
