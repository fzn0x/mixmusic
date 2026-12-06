package settings

// ExportLayout is how an export lays its copies out in the folder the
// user chose (#550).
type ExportLayout string

const (
	// ExportOneFolder writes every copy in the folder chosen.
	ExportOneFolder ExportLayout = "one"
	// ExportByArtist writes each copy in a folder of its first artist's.
	ExportByArtist ExportLayout = "artist"
	// ExportByAlbum writes each copy, named by its number on its album,
	// in a folder of its album in a folder of the album's artist, as
	// Jellyfin reads a library.
	ExportByAlbum ExportLayout = "album"
	// ExportByPlaylist writes the copies of an export started on the page
	// of a playlist or a mix in a folder of its name, and those of
	// another in the folder chosen.
	ExportByPlaylist ExportLayout = "playlist"
)

// ExportLayouts are the layouts, in the order the settings offer them.
var ExportLayouts = []ExportLayout{ExportOneFolder, ExportByArtist, ExportByAlbum, ExportByPlaylist}

// clean is l, or ExportOneFolder in place of a layout it doesn't know.
func (l ExportLayout) clean() ExportLayout {
	for _, known := range ExportLayouts {
		if l == known {
			return l
		}
	}
	return ExportOneFolder
}
