package settings

import "github.com/fzn0x/mixmusic/internal/media"

// Hiding is the filter of what the settings leave out of the lists the
// services make (media.Filter): explicit content while HideExplicit is
// on, music videos while HideMusicVideos is, and the playlists of Shorts
// while HideShortsPlaylists is. The app plugs its own reasons into it.
// The windows ask for it for each row they draw: it is one of hidings,
// made once.
func (p Playback) Hiding() media.Filter {
	i := 0
	for bit, on := range []bool{p.HideExplicit, p.HideMusicVideos, p.HideShortsPlaylists} {
		if on {
			i |= 1 << bit
		}
	}
	return hidings[i]
}

// hidings are the filters of each choice of the three switches, by the
// bits of HideExplicit, HideMusicVideos and HideShortsPlaylists.
var hidings = func() (out [8]media.Filter) {
	reasons := []media.Reason{media.HideExplicit, media.HideMusicVideos, media.HideShortsPlaylists}
	for i := range out {
		for bit, r := range reasons {
			if i&(1<<bit) != 0 {
				out[i] = out[i].With(r)
			}
		}
	}
	return out
}()
