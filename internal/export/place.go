package export

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Layout is how an export lays its copies out in the folder chosen
// (#550), as Settings › Playback › Downloads' Export layout names it.
type Layout string

const (
	// OneFolder puts every copy in the folder chosen.
	OneFolder Layout = "one"
	// ByArtist puts each copy in a folder of its first artist's.
	ByArtist Layout = "artist"
	// ByAlbum puts each copy in a folder of its album, in a folder of the
	// album's artist, named "03 - Title", as Jellyfin reads a library.
	ByAlbum Layout = "album"
	// ByPlaylist puts the copies in a folder of the playlist's name, when
	// the export has one.
	ByPlaylist Layout = "playlist"
)

// maxPath is the longest path Windows takes, in UTF-16 units, as most of
// its programs still ask: MAX_PATH's 260, less the NUL that ends it.
const maxPath = 259

// suffixRoom is what Place keeps of maxPath for the end of a copy's name
// that it doesn't know: a number, as " (12)", and an extension, as
// ".flac".
const suffixRoom = len(" (9999)") + len(".flac")

// minPart is how short Place cuts an album's folder or a copy's name, in
// UTF-16 units, to keep a path within maxPath: no shorter.
const minPart = 8

// Placing is what a copy's place in the folder chosen is made of.
type Placing struct {
	Layout Layout
	// Artists and Title are the track's.
	Artists []string
	Title   string
	// AlbumArtist is the artist of the track's album, as its page tells:
	// "" takes the track's first artist.
	AlbumArtist string
	// Album is the title of the track's album, "" for none, and Number its
	// number there, 0 when unknown, which the name then leaves out.
	Album  string
	Number int
	// Playlist is the name of the playlist or the mix the export started
	// on: "" puts the copies of ByPlaylist in the folder chosen.
	Playlist string
}

// Place returns where in dir a copy goes as p lays it out: the folders it
// goes in, in order, and its name without its extension, each made safe
// for the names of files on every system. A path that would be longer
// than Windows takes is shortened, its album's folder first, then its
// name, down to minPart each.
func Place(dir string, p Placing) (folders []string, name string) {
	artist := ""
	for _, a := range p.Artists {
		if a = strings.TrimSpace(a); a != "" {
			artist = a
			break
		}
	}
	name = Name(p.Artists, p.Title)
	album := -1
	switch p.Layout {
	case ByArtist:
		if artist != "" {
			folders = []string{safe(artist)}
		}
	case ByAlbum:
		if a := strings.TrimSpace(p.AlbumArtist); a != "" {
			artist = a
		}
		if artist != "" {
			folders = append(folders, safe(artist))
		}
		if a := strings.TrimSpace(p.Album); a != "" {
			album = len(folders)
			folders = append(folders, safe(a))
		}
		name = safe(strings.TrimSpace(p.Title))
		if p.Number > 0 {
			name = safe(fmt.Sprintf("%02d - %s", p.Number, strings.TrimSpace(p.Title)))
		}
	case ByPlaylist:
		if pl := strings.TrimSpace(p.Playlist); pl != "" {
			folders = []string{safe(pl)}
		}
	}
	over := units(filepath.Join(append(append([]string{dir}, folders...), name)...)) + suffixRoom - maxPath
	if over > 0 && album >= 0 {
		cut := shorten(folders[album], over)
		over -= units(folders[album]) - units(cut)
		folders[album] = cut
	}
	if over > 0 {
		name = shorten(name, over)
	}
	return folders, name
}

// units is how many UTF-16 units s takes, as Windows counts a path.
func units(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

// shorten cuts by UTF-16 units off the end of name, a safe name, keeping
// minPart of it at least, at a character's end, and safe.
func shorten(name string, by int) string {
	keep := max(units(name)-by, minPart)
	for units(name) > keep {
		_, size := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-size]
	}
	return safe(name)
}
