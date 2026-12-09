package settings

// What the line of the lyrics sung now takes the place of in the system's
// media controls (Desktop.MediaLyricsIn), as a small screen, such as a
// car's or a headset's, may show only one of the two.
const (
	MediaLyricsArtist = "artist"
	MediaLyricsTitle  = "title"
)

// cleanMediaLyricsIn is what the line takes the place of, as s tells it:
// the artist for anything else.
func cleanMediaLyricsIn(s string) string {
	if s == MediaLyricsTitle {
		return s
	}
	return MediaLyricsArtist
}
