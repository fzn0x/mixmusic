package app

// The estimate of a YouTube track's dislikes for Track info (#664), which
// Return YouTube Dislike makes. Asked only while Settings › Playback ›
// Track info › Show dislike estimates is on, and only for the video ID of
// the track: the client (internal/dislikes) keeps the counts it found for
// a day and holds to the service's limits.

import (
	"context"
	"errors"

	"github.com/fzn0x/mixmusic/internal/dislikes"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
)

// Dislikes returns the estimate of the dislikes of t, as Return YouTube
// Dislike gives it, and whether there is one: not while the setting is
// off, not for a track with no YouTube video (a file on this computer, a
// track of the user's server, a Spotify track MixMusic found no YouTube
// Music recording of), and not for a video the service has no count of.
// now is how t plays, when it's the track playing, which tells its
// recording. A failure, as the service's limits, is returned for the
// caller to leave the row out.
func (p *Player) Dislikes(ctx context.Context, t media.Track, now *player.Source) (int64, bool, error) {
	a := p.a
	if !a.settings.Get().ShowDislikes || a.dislikes == nil {
		return 0, false, nil
	}
	if t.Source == media.SourceFile || apiSource(t.Source) {
		return 0, false, nil
	}
	_, video := recordingOf(a, t, now)
	if video == "" {
		return 0, false, nil
	}
	n, err := a.dislikes.Dislikes(ctx, video)
	switch {
	case errors.Is(err, dislikes.ErrNotFound):
		return 0, false, nil
	case err != nil:
		return 0, false, err
	}
	return n, true, nil
}
