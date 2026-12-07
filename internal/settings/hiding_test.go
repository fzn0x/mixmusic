package settings

import (
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

// TestHiding hides nothing at first, and what each switch hides once on.
func TestHiding(t *testing.T) {
	video := media.Track{Source: media.SourceYouTube, Video: true, VideoType: media.VideoOfficial}
	shorts := media.Playlist{ID: "yt:SSlist", Source: media.SourceYouTube}
	loud := media.Track{Source: media.SourceYouTube, Explicit: true}
	d := Default()
	if d.Hiding().Hides() {
		t.Error("a new install hides something")
	}
	d.HideMusicVideos = true
	if f := d.Hiding(); !f.Track(video) || f.Track(loud) || f.Playlist(shorts) {
		t.Error("Hide music videos hides wrong")
	}
	d.HideMusicVideos, d.HideShortsPlaylists = false, true
	if f := d.Hiding(); f.Track(video) || !f.Playlist(shorts) {
		t.Error("Hide YouTube Shorts playlists hides wrong")
	}
	d.HideExplicit = true
	if f := d.Hiding(); !f.Track(loud) || !f.Playlist(shorts) {
		t.Error("Hide explicit content hides wrong")
	}
}

// TestYouTubeCountry keeps a country's code, in upper case, and drops
// what isn't one.
func TestYouTubeCountry(t *testing.T) {
	for in, want := range map[string]string{"": "", "JP": "JP", " id ": "ID", "USA": "", "1A": "", "日本": ""} {
		var s Settings
		s.YouTubeCountry = in
		if got := s.Clean().YouTubeCountry; got != want {
			t.Errorf("Clean(%q) = %q, want %q", in, got, want)
		}
	}
}
