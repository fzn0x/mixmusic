package settings

import "github.com/fzn0x/mixmusic/internal/media"

// Hiding is the filter of what the settings leave out of the lists the
// services make (media.Filter): explicit content while HideExplicit is
// on, music videos while HideMusicVideos is, and the playlists of Shorts
// while HideShortsPlaylists is. The app plugs its own reasons into it.
func (p Playback) Hiding() media.Filter {
	var f media.Filter
	if p.HideExplicit {
		f = f.With(media.HideExplicit)
	}
	if p.HideMusicVideos {
		f = f.With(media.HideMusicVideos)
	}
	if p.HideShortsPlaylists {
		f = f.With(media.HideShortsPlaylists)
	}
	return f
}
