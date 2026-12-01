package settings

import (
	"encoding/json"
	"testing"
)

// TestServices reads which services show (#951): both, in a file of an
// earlier version, which never asks again; and asks a new install, whose
// settings are Default's.
func TestServices(t *testing.T) {
	for _, c := range []struct {
		file                    string
		spotify, youtube, asked bool
	}{
		{`{}`, true, true, true},
		{`{"spotifyOn":false}`, false, true, true},
		{`{"youtubeMusicOn":false,"servicesOffered":false}`, true, false, false},
		{`{"spotifyOn":false,"youtubeMusicOn":false,"servicesOffered":true}`, false, false, true},
	} {
		s, err := Decode([]byte(c.file))
		if err != nil {
			t.Fatal(err)
		}
		if s.SpotifyOn != c.spotify || s.YouTubeMusicOn != c.youtube || s.ServicesOffered != c.asked {
			t.Errorf("%s: Spotify %v, YouTube Music %v, asked %v; want %v, %v, %v",
				c.file, s.SpotifyOn, s.YouTubeMusicOn, s.ServicesOffered, c.spotify, c.youtube, c.asked)
		}
	}
	d := Default()
	if !d.SpotifyOn || !d.YouTubeMusicOn || d.ServicesOffered {
		t.Errorf("a new install: Spotify %v, YouTube Music %v, asked %v", d.SpotifyOn, d.YouTubeMusicOn, d.ServicesOffered)
	}
	var plain Settings
	if err := json.Unmarshal([]byte(`{"servicesOffered":false}`), &plain); err != nil || plain.ServicesOffered {
		t.Errorf("servicesOffered false reads as %v (%v)", plain.ServicesOffered, err)
	}
}

// TestSpotifyPlays plays Spotify tracks as SpotifyPlayback chooses while
// Spotify is on, and from YouTube Music, without its player or DRM, while
// it's off.
func TestSpotifyPlays(t *testing.T) {
	for _, mode := range []SpotifyPlayback{SpotifyPlaybackHere, SpotifyPlaybackConnect, SpotifyPlaybackMatch} {
		s := Default()
		s.SpotifyPlayback = mode
		if got := s.SpotifyPlays(); got != mode {
			t.Errorf("on, %s plays as %s", mode, got)
		}
		s.SpotifyOn = false
		if got := s.SpotifyPlays(); got != SpotifyPlaybackMatch {
			t.Errorf("off, %s plays as %s", mode, got)
		}
	}
}
