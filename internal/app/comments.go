package app

// The comments and the likes of what plays (#585): YouTube's, which its
// website shows on the page of the track's video, or of the YouTube Music
// recording found for a Spotify track. MixMusic reads them as a visitor,
// signed out, only while the comments' panel or Track info shows them, and
// writes none: no comment, reply or vote goes as the user's account.

import (
	"context"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/youtube"
)

// CommentsVideo returns the ID of the video whose comments, likes, credits
// and concerts show for t: its own on YouTube, or that of the YouTube Music recording that
// plays for a Spotify track, once found. It is "" for the others: a file
// on this computer or of the user's music server, an episode of a feed,
// and a Spotify track whose recording isn't found yet.
func (c *Catalog) CommentsVideo(t media.Track) string { return c.videoID(t) }

// VideoPage returns what YouTube's website tells of the video videoID: how
// many like it, who made its song, its artist's concerts, and where its
// comments start.
func (c *Catalog) VideoPage(ctx context.Context, videoID string) (youtube.VideoPage, error) {
	return c.a.youtube.VideoPage(ctx, videoID)
}

// Comments returns the page of comments, or of replies, at token, of the
// video videoID.
func (c *Catalog) Comments(ctx context.Context, videoID, token string) (youtube.CommentsPage, error) {
	return c.a.youtube.Comments(ctx, videoID, token)
}
