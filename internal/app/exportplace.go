package app

// Where an export puts each copy (#550): Export layout's folders by
// artist, by artist and album, as Jellyfin reads them, or by the playlist
// or the mix whose page the export started on, through export.Place. A
// download's album artist and number come of its album's page, else the
// first artist, without a number; a song on this computer's, of its tags.

import (
	"strings"

	"github.com/fzn0x/mixmusic/internal/export"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/internal/tags"
	"github.com/fzn0x/mixmusic/internal/tagwrite"
)

// exportPlace is how an export lays its copies out: the settings' layout,
// and the playlist's name it started on, if any.
type exportPlace struct {
	layout   export.Layout
	playlist string
}

// placing is what the place of t's copy is made of, of names, its
// artists, and tg, what its tags tell of its album.
func (p exportPlace) placing(t media.Track, names []string, tg tagwrite.Tags) export.Placing {
	pl := export.Placing{Layout: p.layout, Artists: names, Title: t.Title, Album: tg.Album, Number: tg.Track, Playlist: p.playlist}
	if pl.Album == "" && t.Album != nil {
		pl.Album = t.Album.Name
	}
	if pl.Number == 0 && pl.Album != "" {
		pl.Number = t.TrackNumber
	}
	for _, a := range tg.AlbumArtists {
		if a = strings.TrimSpace(a); a != "" {
			pl.AlbumArtist = a
			break
		}
	}
	return pl
}

// ownAlbumTags is what the tags of the file at path, a song on this
// computer, tell of its album: its title, its artists and the song's
// number there.
func ownAlbumTags(path string) tagwrite.Tags {
	f, err := store.OpenShared(path)
	if err != nil {
		return tagwrite.Tags{}
	}
	defer f.Close()
	t, err := tags.Read(f)
	if err != nil {
		return tagwrite.Tags{}
	}
	return tagwrite.Tags{Album: t.Album, AlbumArtists: t.AlbumArtists, Track: t.Track}
}
