// Package genres names the genres of music the stats count (#544): a list
// of genres MusicBrainz knows by these names, which an artist's genres are
// kept to, as the many others are too fine to rank.
package genres

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// names are the genres the stats count, as MusicBrainz names them in its
// list of genres (https://musicbrainz.org/genres), checked there in
// December 2026.
var names = []string{
	"afrobeat", "afrobeats", "alternative hip hop", "alternative rock", "amapiano", "ambient", "americana", "art pop", "art rock",
	"axé", "bachata", "baroque", "baroque pop", "bebop", "bhangra", "big band", "black metal", "bluegrass", "blues", "blues rock",
	"boom bap", "bossa nova", "breakbeat", "britpop", "c-pop", "cajun", "calypso", "cantopop", "celtic", "chamber pop",
	"chillwave", "city pop", "classical", "cloud rap", "conscious hip hop", "contemporary classical", "contemporary r&b",
	"cool jazz", "corrido", "country", "cumbia", "dance", "dance-pop", "dancehall", "dangdut", "dark wave", "death metal",
	"deep house", "disco", "doom metal", "downtempo", "dream pop", "drill", "drum and bass", "dubstep", "easy listening", "ebm",
	"electro", "electro house", "electronic", "electropop", "emo", "emo rap", "enka", "exotica", "experimental", "fado",
	"filmi", "flamenco", "folk", "folk rock", "footwork", "forró", "free jazz", "funk", "funk carioca", "gangsta rap",
	"garage rock", "glam rock", "gospel", "gothic rock", "grime", "grunge", "hard rock", "hardcore punk", "hardstyle",
	"heavy metal", "highlife", "hip hop", "house", "hyperpop", "idm", "indie folk", "indie pop", "indie rock", "industrial",
	"j-pop", "j-rock", "jazz", "jazz fusion", "jungle", "k-pop", "kizomba", "klezmer", "krautrock", "kuduro", "latin",
	"latin pop", "lo-fi", "lounge", "mambo", "mandopop", "mariachi", "math rock", "merengue", "metal", "metalcore",
	"minimalism", "modern classical", "moombahton", "mpb", "neo soul", "new age", "new jack swing", "new wave", "noise rock",
	"norteño", "nu metal", "opera", "orchestral", "phonk", "polka", "pop", "pop punk", "pop rap", "pop rock", "post-punk",
	"post-rock", "power metal", "progressive house", "progressive metal", "progressive rock", "psychedelic rock", "punk",
	"punk rock", "qawwali", "r&b", "ranchera", "reggae", "reggaeton", "rock", "rock and roll", "rockabilly",
	"romantic classical", "salsa", "samba", "schlager", "sertanejo", "shoegaze", "singer-songwriter", "ska", "ska punk",
	"smooth jazz", "soca", "soft rock", "son cubano", "soul", "stoner rock", "surf rock", "swing", "symphonic metal",
	"synth-pop", "synthwave", "tango", "tech house", "techno", "tejano", "thrash metal", "trance", "trap", "trip hop", "trot",
	"uk drill", "uk garage", "vallenato", "vaporwave", "zouk", "zydeco",
}

// known holds names by their keys.
var known = func() map[string]string {
	m := make(map[string]string, len(names))
	for _, n := range names {
		m[key(n)] = n
	}
	return m
}()

// key is how a genre's name is matched: in lower case, its letters, digits
// and ampersands alone, so that "Synth Pop" is "synth-pop".
func key(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '&' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Names returns the genres the stats count, as MusicBrainz names them.
func Names() []string { return slices.Clone(names) }

// Pick returns the first n of tags, in their order, that are genres the
// stats count, each once, as MusicBrainz names them.
func Pick(tags []string, n int) []string {
	out := []string{}
	for _, t := range tags {
		if g, ok := known[key(t)]; ok && !slices.Contains(out, g) {
			out = append(out, g)
			if len(out) == n {
				break
			}
		}
	}
	return out
}

// upper are the genres whose names are written in capitals, all or in
// part, as their own initials.
var upper = map[string]string{
	"r&b": "R&B", "contemporary r&b": "Contemporary R&B", "idm": "IDM", "ebm": "EBM", "mpb": "MPB", "uk garage": "UK garage",
	"uk drill": "UK drill", "k-pop": "K-pop", "j-pop": "J-pop", "j-rock": "J-rock", "c-pop": "C-pop",
}

// Display writes a genre as the stats show it: its first letter in
// capitals, and the initials some are named by, as "R&B".
func Display(genre string) string {
	if s, ok := upper[genre]; ok {
		return s
	}
	r, size := utf8.DecodeRuneInString(genre)
	if r == utf8.RuneError {
		return genre
	}
	return string(unicode.ToUpper(r)) + genre[size:]
}
