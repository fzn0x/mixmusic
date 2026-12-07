package player

// Music videos, while the settings hide them (#650): the queue passes over
// their entries as it moves on, as it does over the tracks the user
// disliked, and one the user chose plays all the same. Turning the setting
// on marks the entries queued already (reflag), and the one that plays
// plays to its end. A music video is one of YouTube Music, official or
// uploaded (media.Track.HiddenVideo): songs, podcasts' episodes, Spotify's
// tracks and files stay.

import (
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// undislikedSkip tells why the queue passes over an entry of t, not for a
// dislike: it is a music video the settings hide, or the app knows YouTube
// labels it as made with AI while the settings skip those.
func (p *Player) undislikedSkip(t media.Track) string {
	if p.hideVideos && t.HiddenVideo() {
		return SkipMusicVideo
	}
	return p.labelSkip(t)
}

// videosPassedOver tells why the queue would pass over every entry of
// items, when it passes over some for the settings hiding music videos:
// "" when it passes over none for that.
func videosPassedOver(items []Item) string {
	videos := 0
	for _, it := range items {
		if it.Skip == SkipMusicVideo {
			videos++
		}
	}
	switch {
	case videos == 0:
		return ""
	case videos == len(items):
		return locales.PlayerMusicVideosAll()
	}
	return locales.PlayerMusicVideosOrSkipped()
}
