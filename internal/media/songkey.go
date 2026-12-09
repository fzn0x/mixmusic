package media

import (
	"regexp"
	"strings"
	"unicode"
)

// uploadMark matches what marks an upload in a title, in brackets:
// official video, lyrics, audio and the like.
var uploadMark = regexp.MustCompile(`(?i)[(\[][^)\]]*\b(?:official|video|audio|lyrics?|visuali[sz]er|mv|hd|4k)\b[^)\]]*[)\]]`)

// SongKey names a song across its uploads and versions: its title without
// what marks an upload, and its first artist, in letters and digits.
func SongKey(t Track) string {
	artist := ""
	if len(t.Artists) > 0 {
		artist = t.Artists[0].Name
	}
	return Letters(uploadMark.ReplaceAllString(t.Title, "")) + "|" + Letters(artist)
}

// Letters keeps the letters and digits of s, in lower case: a name as
// songs and artists are told apart by it.
func Letters(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return r
		}
		return -1
	}, strings.ToLower(s))
}
