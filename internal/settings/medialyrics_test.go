package settings

import "testing"

// TestMediaLyricsDefaults has the lines of lyrics stay out of the media
// controls at first, and take the artist's place once they are let in.
func TestMediaLyricsDefaults(t *testing.T) {
	s := Default().Clean()
	if s.MediaLyrics || s.MediaLyricsIn != MediaLyricsArtist {
		t.Errorf("at first: on %v, in place of %q", s.MediaLyrics, s.MediaLyricsIn)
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
