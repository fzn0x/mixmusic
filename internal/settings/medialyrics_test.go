package settings

import (
	"encoding/json"
	"testing"
)

// TestMediaLyricsDefaults has the lines of lyrics stay out of a computer's
// media controls at first, and take the artist's place once they are let
// in. A phone's notification shows them at first (#1814), also after an
// update from a version whose settings didn't have it.
func TestMediaLyricsDefaults(t *testing.T) {
	s := Default().Clean()
	if s.MediaLyrics || s.MediaLyricsIn != MediaLyricsArtist {
		t.Errorf("at first: on %v, in place of %q", s.MediaLyrics, s.MediaLyricsIn)
	}
	if !s.NotificationLyrics {
		t.Error("a phone's notification shows no lyrics at first")
	}
	for data, want := range map[string]bool{`{"mediaLyrics":false}`: true, `{"notificationLyrics":false}`: false} {
		s := Default()
		if err := json.Unmarshal([]byte(data), &s); err != nil || s.NotificationLyrics != want {
			t.Errorf("%s: on %v, want %v, %v", data, s.NotificationLyrics, want, err)
		}
	}
}

func TestMediaLyricsInCleans(t *testing.T) {
	for in, want := range map[string]string{
		"": MediaLyricsArtist, MediaLyricsArtist: MediaLyricsArtist, MediaLyricsTitle: MediaLyricsTitle, "album": MediaLyricsArtist,
	} {
		s := Default()
		s.MediaLyricsIn = in
		if got := s.Clean().MediaLyricsIn; got != want {
			t.Errorf("%q cleaned to %q, want %q", in, got, want)
		}
	}
}
