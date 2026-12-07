//go:build !packedlocales

package locales

import (
	"embed"
	"io/fs"
)

// more holds the catalogs of more/, as they are. A release builds with
// the tag packedlocales, which embeds them packed (more_packed.go).
//
//go:embed more
var more embed.FS

// moreCatalogs returns the catalogs of more/, at its root.
func moreCatalogs() (fs.FS, error) { return fs.Sub(more, "more") }
